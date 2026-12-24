package sshx

import (
	"errors"
	"io"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/northlighthq/windgate/internal/core/vault"
)

type pipeAddr string

func (addr pipeAddr) Network() string { return "pipe" }
func (addr pipeAddr) String() string  { return string(addr) }

type cmdConn struct {
	io.Reader
	io.WriteCloser
	cmd *exec.Cmd
}

func (conn *cmdConn) Close() error {
	conn.WriteCloser.Close()

	if conn.cmd.Process != nil {
		conn.cmd.Process.Kill()
	}

	conn.cmd.Wait()
	return nil
}

func (conn *cmdConn) LocalAddr() net.Addr              { return pipeAddr("proxy") }
func (conn *cmdConn) RemoteAddr() net.Addr             { return pipeAddr(conn.cmd.Path) }
func (conn *cmdConn) SetDeadline(time.Time) error      { return nil }
func (conn *cmdConn) SetReadDeadline(time.Time) error  { return nil }
func (conn *cmdConn) SetWriteDeadline(time.Time) error { return nil }
func (conn *cmdConn) Write(data []byte) (int, error)   { return conn.WriteCloser.Write(data) }
func (conn *cmdConn) Read(data []byte) (int, error)    { return conn.Reader.Read(data) }

var (
	errEmptyProxy  = errors.New("the proxy command is empty")
	errUnsafeProxy = errors.New("the host's name, address or user has characters that aren't safe in a proxy command")
)

func proxyConn(host vault.Host) (net.Conn, error) {
	line, err := ProxyCommandLine(host)

	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(line) == "" {
		return nil, errEmptyProxy
	}

	cmd := shellCommand(line)
	stdin, err := cmd.StdinPipe()

	if err != nil {
		return nil, err
	}

	stdout, err := cmd.StdoutPipe()

	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	return &cmdConn{Reader: stdout, WriteCloser: stdin, cmd: cmd}, nil
}

func ProxyCommandLine(host vault.Host) (string, error) {
	vars := map[byte]string{
		'h': host.Address,
		'p': strconv.Itoa(port(host)),
		'r': username(host),
		'n': host.Title(),
	}

	var text strings.Builder
	proxyCommand := host.ProxyCommand

	for index := 0; index < len(proxyCommand); index++ {
		if proxyCommand[index] != '%' || index+1 >= len(proxyCommand) {
			text.WriteByte(proxyCommand[index])
			continue
		}

		index++

		if proxyCommand[index] == '%' {
			text.WriteByte('%')
			continue
		}

		if value, ok := vars[proxyCommand[index]]; ok {
			query, ok := quoteArg(value)

			if !ok {
				return "", errUnsafeProxy
			}

			text.WriteString(query)
			continue
		}

		text.WriteByte('%')
		text.WriteByte(proxyCommand[index])
	}

	return text.String(), nil
}
