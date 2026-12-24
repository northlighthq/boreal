//go:build linux || darwin

package pty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

type unixPTY struct {
	master *os.File
	cmd    *exec.Cmd

	done chan struct{}
	code int
	err  error

	closeOnce sync.Once
}

func Start(opts Options) (PTY, error) {
	cols, rows := max(opts.Cols, 1), max(opts.Rows, 1)

	command := opts.Command

	if len(command) == 0 {
		command = []string{defaultShell()}
	}

	exe, err := exec.LookPath(command[0])

	if err != nil {
		return nil, fmt.Errorf("pty: %w", err)
	}

	master, slave, err := open()

	if err != nil {
		return nil, err
	}

	defer slave.Close()

	if err := setSize(master, cols, rows); err != nil {
		master.Close()
		return nil, err
	}

	cmd := &exec.Cmd{
		Path:   exe,
		Args:   command,
		Dir:    opts.Dir,
		Env:    append(os.Environ(), opts.Env...),
		Stdin:  slave,
		Stdout: slave,
		Stderr: slave,
		SysProcAttr: &syscall.SysProcAttr{
			Setsid:  true,
			Setctty: true,
		},
	}

	if err := cmd.Start(); err != nil {
		master.Close()
		return nil, fmt.Errorf("pty: start %q: %w", exe, err)
	}

	pty := &unixPTY{master: master, cmd: cmd, done: make(chan struct{})}

	go pty.reap()

	return pty, nil
}

func (pty *unixPTY) reap() {
	err := pty.cmd.Wait()
	pty.code = pty.cmd.ProcessState.ExitCode()

	var exit *exec.ExitError

	if err != nil && !errors.As(err, &exit) {
		pty.err = err
	}

	close(pty.done)
}

func (pty *unixPTY) Read(data []byte) (int, error) {
	count, err := pty.master.Read(data)

	if errors.Is(err, syscall.EIO) {
		err = io.EOF
	}

	return count, err
}

func (pty *unixPTY) Write(data []byte) (int, error) {
	return pty.master.Write(data)
}

func (pty *unixPTY) Resize(cols, rows int) error {
	return setSize(pty.master, max(cols, 1), max(rows, 1))
}

func (pty *unixPTY) Wait() (int, error) {
	<-pty.done
	return pty.code, pty.err
}

func (pty *unixPTY) Close() error {
	pty.closeOnce.Do(func() {
		pty.master.Close()

		select {
		case <-pty.done:
		default:
			syscall.Kill(-pty.cmd.Process.Pid, syscall.SIGHUP)
		}
	})
	return nil
}

func setSize(file *os.File, cols, rows int) error {
	ws := &unix.Winsize{Col: uint16(cols), Row: uint16(rows)}

	if err := unix.IoctlSetWinsize(int(file.Fd()), unix.TIOCSWINSZ, ws); err != nil {
		return fmt.Errorf("pty: resize: %w", err)
	}

	return nil
}

func defaultShell() string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}

	return "/bin/sh"
}
