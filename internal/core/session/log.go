package session

import (
	"bufio"
	"io"

	"github.com/northlighthq/vt/parser"
)

type textLog struct {
	out    io.WriteCloser
	buf    *bufio.Writer
	parser *parser.Parser
}

func newTextLog(writer io.WriteCloser) *textLog {
	log := &textLog{out: writer, buf: bufio.NewWriter(writer)}
	log.parser = parser.New(log)
	return log
}

func (log *textLog) Print(letter rune) {
	log.buf.WriteRune(letter)
}

func (log *textLog) Execute(value byte) {
	switch value {
	case '\n':
		log.buf.WriteString("\r\n")
	case '\t':
		log.buf.WriteByte('\t')
	}
}

func (log *textLog) CSI(*parser.Params, []byte, byte) {}

func (log *textLog) ESC([]byte, byte) {}

func (log *textLog) OSC([]byte) {}

func (log *textLog) close() error {
	log.buf.Flush()
	return log.out.Close()
}

func (session *Session) StartLog(writer io.WriteCloser) {
	session.logMu.Lock()
	defer session.logMu.Unlock()

	if session.log != nil {
		session.log.close()
	}

	session.log = newTextLog(writer)
}

func (session *Session) StopLog() error {
	session.logMu.Lock()
	defer session.logMu.Unlock()

	if session.log == nil {
		return nil
	}

	err := session.log.close()
	session.log = nil
	return err
}

func (session *Session) Logging() bool {
	session.logMu.Lock()
	defer session.logMu.Unlock()

	return session.log != nil
}

func (session *Session) writeLog(data []byte) {
	session.logMu.Lock()
	defer session.logMu.Unlock()

	if session.log != nil {
		session.log.parser.Feed(data)
		session.log.buf.Flush()
	}
}

func (session *Session) SetMirror(fn func(data []byte)) {
	session.logMu.Lock()
	defer session.logMu.Unlock()

	session.mirror = fn
}

func (session *Session) mirrorFunc() func(data []byte) {
	session.logMu.Lock()
	defer session.logMu.Unlock()

	return session.mirror
}
