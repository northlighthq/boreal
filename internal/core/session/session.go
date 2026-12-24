package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/windgatesh/pty"
	"github.com/windgatesh/vt"

	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	readBufferSize  = 64 * 1024
	writeQueueSize  = 256
	initialSizeWait = 500 * time.Millisecond
)

type Kind uint8

const (
	Local Kind = iota
	SSH
)

type State uint8

const (
	Connecting State = iota
	Connected
	Closed
	Failed
)

const (
	styleInfo    = "\x1b[2m"
	styleError   = "\x1b[31m"
	styleSuccess = "\x1b[1m"
	styleReset   = "\x1b[0m"
)

type Transport interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
}

type Options struct {
	Kind      Kind
	Command   []string
	Target    sshx.Target
	Vault     *vault.Vault
	Hooks     sshx.Hooks
	Redact    func(string) string
	KeepAlive time.Duration

	Cols, Rows int
	Scrollback int
	Title      string
	Quiet      bool
	OnChange   func()
	OnOutput   func()

	OnClipboard func(text string)
	OnConnect   func(client *sshx.Client)
	Refresh     func() (sshx.Target, string, bool)
	Dir         string
}

type Session struct {
	ID     string
	Kind   Kind
	HostID string

	opts Options
	term *vt.Terminal

	mu        sync.Mutex
	state     State
	err       error
	title     string
	transport Transport
	client    *sshx.Client
	gen       int
	started   time.Time

	writes    chan []byte
	done      chan struct{}
	sized     chan struct{}
	sizedOnce sync.Once

	steps []Step

	activity activity
	matcher  lineMatcher

	logMu  sync.Mutex
	log    *textLog
	mirror func(data []byte)
}

type Step struct {
	At    time.Time
	Text  string
	Error bool
}

func (session *Session) Steps() []Step {
	session.mu.Lock()
	defer session.mu.Unlock()
	return append([]Step(nil), session.steps...)
}

func (session *Session) step(text string, isErr bool) {
	session.mu.Lock()
	session.steps = append(session.steps, Step{At: time.Now(), Text: text, Error: isErr})
	session.mu.Unlock()
}

func New(options Options) *Session {
	if options.OnChange == nil {
		options.OnChange = func() {}
	}

	if options.OnOutput == nil {
		options.OnOutput = options.OnChange
	}

	session := &Session{
		ID:     vault.NewID(),
		Kind:   options.Kind,
		HostID: options.Target.Host.ID,
		opts:   options,
		title:  options.Title,
		writes: make(chan []byte, writeQueueSize),
		done:   make(chan struct{}),
		sized:  make(chan struct{}),
	}

	session.term = vt.New(max(options.Cols, 1), max(options.Rows, 1),
		vt.WithReply(session.write),
		vt.WithClipboard(func(text string) {
			if options.OnClipboard != nil {
				options.OnClipboard(text)
			}
		}),
		vt.WithScrollback(options.Scrollback),
	)

	go session.writeLoop()
	go func() {
		select {
		case <-session.sized:
		case <-time.After(initialSizeWait):
		case <-session.done:
			return
		}

		session.connect()
	}()
	return session
}

func (session *Session) Terminal() *vt.Terminal {
	return session.term
}

func (session *Session) State() (State, error) {
	session.mu.Lock()
	defer session.mu.Unlock()

	return session.state, session.err
}

func (session *Session) Title() string {
	title := session.term.Title()

	if lt := strings.ToLower(title); title == "" || strings.HasSuffix(lt, ".exe") || strings.Contains(lt, ".exe - ") {
		return session.title
	}

	return title
}

func (session *Session) Client() *sshx.Client {
	session.mu.Lock()
	defer session.mu.Unlock()

	if session.state != Connected {
		return nil
	}

	return session.client
}

func (session *Session) Target() sshx.Target {
	session.mu.Lock()
	defer session.mu.Unlock()

	return session.opts.Target
}

func (session *Session) Uptime() time.Duration {
	session.mu.Lock()
	defer session.mu.Unlock()

	if session.state != Connected {
		return 0
	}

	return time.Since(session.started)
}

func (session *Session) Send(data []byte) {
	if len(data) == 0 {
		return
	}

	if mirror := session.mirrorFunc(); mirror != nil {
		mirror(data)
	}

	session.SendOnly(data)
}

func (session *Session) SendOnly(data []byte) {
	if len(data) == 0 {
		return
	}

	session.activity.hush(time.Now(), echoQuiet)
	session.matcher.typed()
	session.write(data)
}

func (session *Session) write(data []byte) {
	if len(data) == 0 {
		return
	}

	st, _ := session.State()

	if st == Closed || st == Failed {
		if session.Kind == SSH && (data[0] == '\r' || data[0] == '\n') {
			session.Reconnect()
		}

		return
	}

	buf := make([]byte, len(data))
	copy(buf, data)

	select {
	case session.writes <- buf:
	case <-session.done:
	}
}

func (session *Session) Resize(cols, rows int) {
	session.activity.hush(time.Now(), echoQuiet)
	session.term.Resize(cols, rows)

	session.mu.Lock()
	transport := session.transport
	session.opts.Cols, session.opts.Rows = cols, rows
	session.mu.Unlock()

	if transport != nil {
		transport.Resize(cols, rows)
	}

	session.sizedOnce.Do(func() { close(session.sized) })
	session.opts.OnChange()
}

func (session *Session) Reconnect() {
	var target sshx.Target
	var title string
	fresh := false

	if session.opts.Refresh != nil {
		target, title, fresh = session.opts.Refresh()
	}

	session.mu.Lock()

	if session.state == Connecting || session.state == Connected {
		session.mu.Unlock()
		return
	}

	if fresh {
		session.opts.Target = target
		session.title = title
	}

	session.state = Connecting
	session.err = nil
	session.mu.Unlock()

	session.print("\r\n")
	go session.connect()
}

func (session *Session) Close() {
	session.StopLog()

	session.mu.Lock()
	transport, client := session.transport, session.client

	select {
	case <-session.done:
	default:
		close(session.done)
	}

	session.mu.Unlock()
	go release(transport, client)
}

func release(transport Transport, client *sshx.Client) {
	if transport != nil {
		transport.Close()
	}

	if client != nil {
		client.Close()
	}
}

func (session *Session) Done() <-chan struct{} {
	return session.done
}

func (session *Session) connect() {
	session.mu.Lock()
	session.gen++
	gen := session.gen
	cols, rows := session.opts.Cols, session.opts.Rows
	dir := session.opts.Dir
	session.mu.Unlock()

	if cwd := session.Dir(); cwd != "" {
		dir = cwd
	}

	var transport Transport
	var client *sshx.Client
	var err error

	switch session.Kind {
	case Local:
		transport, err = pty.Start(pty.Options{
			Command: session.opts.Command,
			Dir:     localDir(dir),
			Cols:    cols,
			Rows:    rows,
			Env:     []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=Windgate"},
		})
	case SSH:
		client, transport, err = session.dialSSH(cols, rows)
	}

	if err != nil {
		session.fail(gen, err)
		return
	}

	session.mu.Lock()

	select {
	case <-session.done:
		session.mu.Unlock()
		transport.Close()

		if client != nil {
			client.Close()
		}

		return
	default:
	}

	session.transport, session.client = transport, client
	session.state = Connected
	session.started = time.Now()
	session.mu.Unlock()
	session.activity.hush(time.Now(), startupQuiet)

	if session.Kind == SSH {
		transport.Resize(session.term.Size())

		if cmd := strings.TrimSpace(session.opts.Target.Host.StartupCommand); cmd != "" && session.opts.Target.Host.Tmux == "" {
			session.SendOnly([]byte(cmd + "\r"))
		}
	}

	if session.Kind == SSH && dir != "" && session.opts.Target.Host.Tmux == "" {
		session.SendOnly([]byte(cdCommand(dir)))
	}

	if client != nil && session.opts.OnConnect != nil {
		session.opts.OnConnect(client)
	}

	session.opts.OnChange()
	session.readLoop(gen, transport)
}

func (session *Session) dialSSH(cols, rows int) (*sshx.Client, Transport, error) {
	session.mu.Lock()
	session.steps = nil
	session.mu.Unlock()
	session.step("Starting connection to "+sshx.User(session.opts.Target.Host)+"@"+session.opts.Target.Host.Address, false)

	hooks := session.opts.Hooks
	hooks.Progress = func(msg string) {
		session.step(msg, false)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-session.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	defer cancel()

	client, err := sshx.Dial(ctx, session.opts.Target, session.opts.Vault, hooks, session.opts.KeepAlive)

	if err != nil {
		return nil, nil, err
	}

	session.step("Opening shell…", false)
	shell, err := sshx.OpenShell(client, cols, rows, session.opts.Target.Host)

	if err != nil {
		client.Close()
		return nil, nil, err
	}

	session.step("Connected", false)
	return client, shell, nil
}

func (session *Session) readLoop(gen int, transport Transport) {
	buf := make([]byte, readBufferSize)

	for {
		count, err := transport.Read(buf)

		if count > 0 {
			if _, werr := session.term.Write(buf[:count]); werr != nil {
				session.print("\r\n" + styleError + "Windgate reset this terminal after an internal error." + styleReset + "\r\n")
			}

			session.writeLog(buf[:count])
			session.activity.note(time.Now())
			session.matcher.feed(buf[:count])
			session.opts.OnOutput()
		}

		if err != nil {
			session.closed(gen, err)
			return
		}
	}
}

func (session *Session) writeLoop() {
	for {
		select {
		case writes := <-session.writes:
			session.mu.Lock()
			transport := session.transport
			ok := session.state == Connected
			session.mu.Unlock()

			if ok && transport != nil {
				if _, err := transport.Write(writes); err != nil {
					transport.Close()
				}
			}
		case <-session.done:
			return
		}
	}
}

func (session *Session) closed(gen int, err error) {
	session.mu.Lock()

	if gen != session.gen || session.state != Connected {
		session.mu.Unlock()
		return
	}

	session.state = Closed

	if !errors.Is(err, io.EOF) {
		session.err = err
	}

	transport, client := session.transport, session.client
	session.transport, session.client = nil, nil
	session.mu.Unlock()
	release(transport, client)

	if session.Kind == SSH && !session.opts.Quiet {
		session.print("\r\n" + styleInfo + "Connection closed. Press Enter to reconnect." + styleReset + "\r\n")
	}

	session.opts.OnChange()
}

func (session *Session) fail(gen int, err error) {
	session.mu.Lock()

	if gen != session.gen {
		session.mu.Unlock()
		return
	}

	session.state = Failed
	session.err = err
	session.mu.Unlock()

	msg := err.Error()

	if errors.Is(err, sshx.ErrHostKeyRejected) {
		msg = "Server key rejected."
	}

	if session.Kind == SSH {
		session.step(msg, true)
	}

	if session.opts.Quiet {
		session.opts.OnChange()
		return
	}

	hint := ""

	if session.Kind == SSH {
		hint = " Press Enter to retry."
	}

	session.print(styleError + "✗ " + msg + styleReset + styleInfo + hint + styleReset + "\r\n")
	session.opts.OnChange()
}

func (session *Session) print(msg string) {
	if session.opts.Redact != nil {
		msg = session.opts.Redact(msg)
	}

	session.term.Write([]byte(msg))
	session.opts.OnChange()
}

func (session *Session) Dir() string {
	_, dir := session.term.Cwd()
	return dir
}

func cdCommand(dir string) string {
	return " cd -- '" + strings.ReplaceAll(dir, "'", `'"'"'`) + "'\r"
}

func localDir(dir string) string {
	if dir == "" {
		return ""
	}

	if len(dir) > 2 && dir[0] == '/' && dir[2] == ':' {
		dir = dir[1:]
	}

	dir = filepath.FromSlash(dir)

	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return ""
	}

	return dir
}

func (session *Session) Describe() string {
	if session.Kind == Local {
		return "Local terminal"
	}

	return session.opts.Target.Host.Target()
}

func (session *Session) String() string {
	return fmt.Sprintf("session(%s)", session.Describe())
}
