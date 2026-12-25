package bridge

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/windgatesh/windgate/internal/platform/keyring"
)

const (
	testPassword = "correct horse battery"
	testTimeout  = 10 * time.Second
)

type harness struct {
	*Bridge
	t      *testing.T
	mu     sync.Mutex
	events []Event
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()

	for _, name := range []string{"APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(name, dir)
	}

	keyring.UseMemory()
	test := &harness{t: t}
	test.Bridge = New(func(event Event) {
		test.mu.Lock()
		test.events = append(test.events, event)
		test.mu.Unlock()
	})

	return test
}

func (test *harness) run(name string, params any) map[string]any {
	test.t.Helper()
	reply := test.try(name, params)

	if problem, failed := reply["error"]; failed {
		test.t.Fatalf("%s: %v", name, problem)
	}

	result, _ := reply["result"].(map[string]any)
	return result
}

func (test *harness) try(name string, params any) map[string]any {
	test.t.Helper()
	input, err := json.Marshal(params)

	if err != nil {
		test.t.Fatal(err)
	}

	var reply map[string]any

	if err := json.Unmarshal(test.Call(name, input), &reply); err != nil {
		test.t.Fatal(err)
	}

	return reply
}

func (test *harness) prompt() *Prompt {
	test.mu.Lock()
	defer test.mu.Unlock()

	for index, event := range test.events {
		if event.Prompt != nil {
			test.events = append(test.events[:index:index], test.events[index+1:]...)
			return event.Prompt
		}
	}

	return nil
}

func (test *harness) sessionState() string {
	sessions, _ := test.run("state", nil)["sessions"].([]any)

	if len(sessions) == 0 {
		return ""
	}

	return sessions[0].(map[string]any)["state"].(string)
}

func eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)

	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

type server struct {
	port  int
	mu    sync.Mutex
	conns []net.Conn
}

func newServer(t *testing.T) *server {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)

	if err != nil {
		t.Fatal(err)
	}

	signer, err := ssh.NewSignerFromKey(private)

	if err != nil {
		t.Fatal(err)
	}

	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { listener.Close() })
	target := &server{port: listener.Addr().(*net.TCPAddr).Port}

	go func() {
		for {
			conn, err := listener.Accept()

			if err != nil {
				return
			}

			target.mu.Lock()
			target.conns = append(target.conns, conn)
			target.mu.Unlock()
			go serve(conn, config)
		}
	}()

	return target
}

func (target *server) drop() {
	target.mu.Lock()
	defer target.mu.Unlock()

	for _, conn := range target.conns {
		conn.Close()
	}

	target.conns = nil
}

func serve(conn net.Conn, config *ssh.ServerConfig) {
	_, channels, requests, err := ssh.NewServerConn(conn, config)

	if err != nil {
		return
	}

	go ssh.DiscardRequests(requests)

	for next := range channels {
		channel, requests, err := next.Accept()

		if err != nil {
			return
		}

		go func() {
			for request := range requests {
				request.Reply(request.Type != "exec", nil)

				if request.Type == "shell" {
					go echo(channel)
				}
			}
		}()
	}
}

func echo(channel ssh.Channel) {
	channel.Write([]byte("\x1b[31mready\x1b[0m\r\n"))
	buffer := make([]byte, 256)

	for {
		count, err := channel.Read(buffer)

		if err != nil {
			return
		}

		channel.Write(buffer[:count])
	}
}

func (test *harness) connect(target *server) string {
	test.t.Helper()
	host := test.run("host.save", map[string]any{"address": "127.0.0.1", "port": target.port, "username": "deploy", "auth": "password"})
	id := test.run("session.open", map[string]any{"hostId": host["id"], "cols": 40, "rows": 6})["id"].(string)

	var prompt *Prompt
	eventually(test.t, "the host key prompt", func() bool {
		prompt = test.prompt()
		return prompt != nil
	})

	if prompt.Kind != promptHostKey {
		test.t.Fatalf("got prompt %q, want %q", prompt.Kind, promptHostKey)
	}

	test.run("prompt.answer", map[string]any{"id": prompt.ID, "ok": true})
	eventually(test.t, "the connection", func() bool { return test.sessionState() == "connected" })
	return id
}

func screen(data []byte) string {
	var text strings.Builder

	for at := headerWords * 4; at+cellBytes <= len(data); at += cellBytes {
		if letter := rune(binary.LittleEndian.Uint32(data[at:])); letter != 0 {
			text.WriteRune(letter)
		}
	}

	return text.String()
}

func TestSessionDrawsWhatTheServerSends(t *testing.T) {
	test := newHarness(t)
	id := test.connect(newServer(t))
	eventually(t, "the greeting", func() bool { return strings.Contains(screen(test.Frame(id, 0)), "ready") })

	data := test.Frame(id, 0)
	cols, rows := binary.LittleEndian.Uint32(data), binary.LittleEndian.Uint32(data[4:])

	if cols != 40 || rows != 6 {
		t.Fatalf("got %dx%d, want 40x6", cols, rows)
	}

	if want := headerWords*4 + 40*6*cellBytes; len(data) != want {
		t.Fatalf("got %d bytes, want %d", len(data), want)
	}

	if ink := binary.LittleEndian.Uint32(data[headerWords*4+4:]); ink != pack(test.colors.ANSI[1]) {
		t.Fatalf("got ink %08x, want the red of the theme", ink)
	}

	test.run("session.text", map[string]any{"id": id, "text": "hello"})
	eventually(t, "the echo", func() bool { return strings.Contains(screen(test.Frame(id, 0)), "hello") })

	top := int(int32(binary.LittleEndian.Uint32(data[8*4:])))
	copied := test.run("session.copy", map[string]any{"id": id, "fromLine": top, "fromCol": 0, "toLine": top, "toCol": 39})

	if copied["text"] != "ready" {
		t.Fatalf("got %q, want the first line", copied["text"])
	}
}

func TestPreviewStaysDarkUnderALightTheme(t *testing.T) {
	test := newHarness(t)
	id := test.connect(newServer(t))
	eventually(t, "the greeting", func() bool { return strings.Contains(screen(test.Preview(id)), "ready") })
	test.run("theme.use", map[string]any{"name": "paper"})

	background := func(data []byte) uint32 { return binary.LittleEndian.Uint32(data[10*4:]) }

	if got, want := background(test.Preview(id)), pack(test.night.Background); got != want {
		t.Fatalf("got background %08x, want %08x", got, want)
	}

	if background(test.Frame(id, 0)) == background(test.Preview(id)) {
		t.Fatal("the terminal must keep the light theme")
	}
}

func TestSecretsStayInTheVault(t *testing.T) {
	test := newHarness(t)
	host := test.run("host.save", map[string]any{"address": "example.com", "auth": "password", "password": "s3cret-value"})
	test.run("key.generate", map[string]any{"label": "Phone", "passphrase": "phrase-value"})
	state := test.Call("state", nil)

	for _, secret := range []string{"s3cret-value", "phrase-value", "PRIVATE KEY"} {
		if bytes.Contains(state, []byte(secret)) {
			t.Fatalf("the state includes %q", secret)
		}
	}

	test.run("host.save", map[string]any{"id": host["id"], "address": "example.org", "auth": "password"})
	saved, _ := test.vault.Host(host["id"].(string))

	if saved.Password != "s3cret-value" || saved.Address != "example.org" {
		t.Fatal("editing a host without touching its password must keep it")
	}

	test.run("host.save", map[string]any{"id": host["id"], "address": "example.org", "auth": "password", "password": ""})

	if saved, _ := test.vault.Host(host["id"].(string)); saved.Password != "" {
		t.Fatal("an empty password must clear the saved one")
	}
}

func TestLocksAfterBeingAway(t *testing.T) {
	test := newHarness(t)
	now := time.Unix(10_000, 0)
	test.now = func() time.Time { return now }
	test.run("vault.password", map[string]any{"next": testPassword, "repeat": testPassword})
	test.settings.LockAfter = 5

	test.run("app.background", nil)
	now = now.Add(time.Minute)
	test.run("app.foreground", nil)

	if test.vault.Locked() {
		t.Fatal("a short trip to the background must not lock")
	}

	test.run("app.background", nil)
	now = now.Add(5 * time.Minute)
	test.run("app.foreground", nil)

	if got := test.run("state", nil)["status"]; got != statusLocked {
		t.Fatalf("got status %q, want %q", got, statusLocked)
	}

	if reply := test.try("vault.unlock", map[string]any{"password": "wrong password"}); reply["error"] != "That password isn't right." {
		t.Fatalf("got %v", reply)
	}

	test.run("vault.unlock", map[string]any{"password": testPassword})
}

func TestReconnectsAfterComingBack(t *testing.T) {
	test := newHarness(t)
	target := newServer(t)
	test.connect(target)

	test.run("app.background", nil)
	target.drop()
	eventually(t, "the drop", func() bool { return test.sessionState() == "closed" })
	test.run("app.foreground", nil)
	eventually(t, "the reconnection", func() bool { return test.sessionState() == "connected" })
}

func TestReconnectsWhenTheDropIsNoticedLate(t *testing.T) {
	test := newHarness(t)
	target := newServer(t)
	test.connect(target)

	test.run("app.background", nil)
	test.run("app.foreground", nil)
	target.drop()
	eventually(t, "the reconnection", func() bool {
		target.mu.Lock()
		again := len(target.conns) > 0
		target.mu.Unlock()
		return again && test.sessionState() == "connected"
	})
}

func TestStaysClosedAfterTyping(t *testing.T) {
	test := newHarness(t)
	target := newServer(t)
	id := test.connect(target)

	test.run("app.background", nil)
	test.run("app.foreground", nil)
	test.run("session.text", map[string]any{"id": id, "text": "exit"})
	target.drop()
	eventually(t, "the drop", func() bool { return test.sessionState() == "closed" })
	time.Sleep(50 * time.Millisecond)

	if got := test.sessionState(); got != "closed" {
		t.Fatalf("got %q, want closed", got)
	}
}

func TestPasteAsksBeforeRunningSeveralLines(t *testing.T) {
	test := newHarness(t)
	id := test.connect(newServer(t))
	asked := test.run("session.paste", map[string]any{"id": id, "text": "one\ntwo\n"})

	if asked["lines"] != float64(2) {
		t.Fatalf("got %v, want a question about 2 lines", asked)
	}

	if strings.Contains(screen(test.Frame(id, 0)), "one") {
		t.Fatal("the text was sent before the answer")
	}

	test.run("session.paste", map[string]any{"id": id, "text": "one\ntwo\n", "force": true})
	eventually(t, "the pasted text", func() bool { return strings.Contains(screen(test.Frame(id, 0)), "two") })
}

func TestClosingASessionEndsItsPrompt(t *testing.T) {
	test := newHarness(t)
	host := test.run("host.save", map[string]any{"address": "127.0.0.1", "port": newServer(t).port, "auth": "password"})
	id := test.run("session.open", map[string]any{"hostId": host["id"]})["id"]
	eventually(t, "the prompt", func() bool { return test.prompt() != nil })
	test.run("session.close", map[string]any{"id": id})
	eventually(t, "the prompt to end", func() bool {
		test.Bridge.mu.Lock()
		defer test.Bridge.mu.Unlock()
		return len(test.prompts) == 0
	})
}

func TestAFailedConnectionLeavesTheScreenToTheApp(t *testing.T) {
	test := newHarness(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	host := test.run("host.save", map[string]any{"address": "127.0.0.1", "port": port, "username": "demo", "auth": "password", "password": "demo"})
	id := test.run("session.open", map[string]any{"hostId": host["id"], "cols": 40, "rows": 6})["id"].(string)
	eventually(t, "the connection to fail", func() bool { return test.sessionState() == "failed" })

	if text := strings.TrimSpace(screen(test.Frame(id, 0))); text != "" {
		t.Fatalf("got %q, want an empty screen", text)
	}
}
