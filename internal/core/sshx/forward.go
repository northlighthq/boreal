package sshx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	socksVersion  = 5
	socksConnect  = 1
	socksIPv4     = 1
	socksDomain   = 3
	socksIPv6     = 4
	socksNoAuth   = 0
	defaultBindIP = "127.0.0.1"
)

type Tunnel struct {
	Rule     vault.Forward
	listener net.Listener
	wg       sync.WaitGroup
	closed   chan struct{}
	once     sync.Once
	mu       sync.Mutex
	active   map[net.Conn]struct{}
	conns    atomic.Int64
	up       atomic.Int64
	down     atomic.Int64
}

type Traffic struct {
	Conns int
	Up    int64
	Down  int64
}

func (traffic *Traffic) Add(other Traffic) {
	traffic.Conns += other.Conns
	traffic.Up += other.Up
	traffic.Down += other.Down
}

func (tunnel *Tunnel) Traffic() Traffic {
	return Traffic{Conns: int(tunnel.conns.Load()), Up: tunnel.up.Load(), Down: tunnel.down.Load()}
}

func (tunnel *Tunnel) markClosed() {
	tunnel.once.Do(func() { close(tunnel.closed) })
}

func (tunnel *Tunnel) track(conn net.Conn) bool {
	tunnel.mu.Lock()
	defer tunnel.mu.Unlock()

	select {
	case <-tunnel.closed:
		return false
	default:
	}

	if tunnel.active == nil {
		tunnel.active = map[net.Conn]struct{}{}
	}

	tunnel.active[conn] = struct{}{}
	return true
}

func (tunnel *Tunnel) untrack(conn net.Conn) {
	tunnel.mu.Lock()
	delete(tunnel.active, conn)
	tunnel.mu.Unlock()
}

func (tunnel *Tunnel) Close() error {
	tunnel.markClosed()
	err := tunnel.listener.Close()

	tunnel.mu.Lock()

	for conn := range tunnel.active {
		conn.Close()
	}

	tunnel.mu.Unlock()
	tunnel.wg.Wait()
	return err
}

func (tunnel *Tunnel) Done() <-chan struct{} {
	return tunnel.closed
}

func StartForward(client *Client, forward vault.Forward) (*Tunnel, error) {
	bind := forward.BindAddr

	if bind == "" {
		bind = defaultBindIP
	}

	bindAddr := net.JoinHostPort(bind, strconv.Itoa(forward.BindPort))
	dest := net.JoinHostPort(forward.DestHost, strconv.Itoa(forward.DestPort))

	var listener net.Listener
	var err error
	var dial func() (net.Conn, error)

	switch forward.Kind {
	case vault.ForwardLocal:
		listener, err = net.Listen("tcp", bindAddr)
		dial = func() (net.Conn, error) { return client.Dial("tcp", dest) }
	case vault.ForwardRemote:
		listener, err = client.Listen("tcp", bindAddr)
		dial = func() (net.Conn, error) { return net.Dial("tcp", dest) }
	case vault.ForwardDynamic:
		listener, err = net.Listen("tcp", bindAddr)
	default:
		return nil, fmt.Errorf("unknown forwarding type: %q", forward.Kind)
	}

	if err != nil {
		return nil, err
	}

	tunnel := &Tunnel{Rule: forward, listener: listener, closed: make(chan struct{})}
	go tunnel.accept(client, dial)
	return tunnel, nil
}

func (tunnel *Tunnel) accept(client *Client, dial func() (net.Conn, error)) {
	for {
		in, err := tunnel.listener.Accept()

		if err != nil {
			tunnel.markClosed()
			return
		}

		if !tunnel.track(in) {
			in.Close()
			return
		}

		tunnel.wg.Add(1)
		go func() {
			defer tunnel.wg.Done()
			defer tunnel.untrack(in)
			defer in.Close()

			var out net.Conn
			var err error

			if tunnel.Rule.Kind == vault.ForwardDynamic {
				out, err = socks5(in, client)
			} else {
				out, err = dial()
			}

			if err != nil {
				return
			}

			defer out.Close()

			if !tunnel.track(out) {
				return
			}

			defer tunnel.untrack(out)
			tunnel.conns.Add(1)
			defer tunnel.conns.Add(-1)

			sent, received := &tunnel.up, &tunnel.down

			if tunnel.Rule.Kind == vault.ForwardRemote {
				sent, received = received, sent
			}

			pipe(in, out, sent, received)
		}()
	}
}

func pipe(in, out net.Conn, sent, received *atomic.Int64) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn, count *atomic.Int64) {
		io.Copy(dst, &counter{reader: src, count: count})
		done <- struct{}{}
	}
	go cp(out, in, sent)
	go cp(in, out, received)
	<-done
}

type counter struct {
	reader io.Reader
	count  *atomic.Int64
}

func (counter *counter) Read(data []byte) (int, error) {
	count, err := counter.reader.Read(data)
	counter.count.Add(int64(count))
	return count, err
}

func socks5(conn net.Conn, client *Client) (net.Conn, error) {
	hdr := make([]byte, 2)

	if _, err := io.ReadFull(conn, hdr); err != nil {
		return nil, err
	}

	if hdr[0] != socksVersion {
		return nil, errors.New("socks: unsupported version")
	}

	methods := make([]byte, hdr[1])

	if _, err := io.ReadFull(conn, methods); err != nil {
		return nil, err
	}

	conn.Write([]byte{socksVersion, socksNoAuth})

	req := make([]byte, 4)

	if _, err := io.ReadFull(conn, req); err != nil {
		return nil, err
	}

	if req[1] != socksConnect {
		conn.Write([]byte{socksVersion, 7, 0, socksIPv4, 0, 0, 0, 0, 0, 0})
		return nil, errors.New("socks: unsupported command")
	}

	var host string

	switch req[3] {
	case socksIPv4:
		ip := make([]byte, 4)

		if _, err := io.ReadFull(conn, ip); err != nil {
			return nil, err
		}

		host = net.IP(ip).String()
	case socksIPv6:
		ip := make([]byte, 16)

		if _, err := io.ReadFull(conn, ip); err != nil {
			return nil, err
		}

		host = net.IP(ip).String()
	case socksDomain:
		nonce := make([]byte, 1)

		if _, err := io.ReadFull(conn, nonce); err != nil {
			return nil, err
		}

		name := make([]byte, nonce[0])

		if _, err := io.ReadFull(conn, name); err != nil {
			return nil, err
		}

		host = string(name)
	default:
		return nil, errors.New("socks: unsupported address type")
	}

	pb := make([]byte, 2)

	if _, err := io.ReadFull(conn, pb); err != nil {
		return nil, err
	}

	addr := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(pb))))
	out, err := client.Dial("tcp", addr)

	if err != nil {
		conn.Write([]byte{socksVersion, 5, 0, socksIPv4, 0, 0, 0, 0, 0, 0})
		return nil, err
	}

	conn.Write([]byte{socksVersion, 0, 0, socksIPv4, 0, 0, 0, 0, 0, 0})
	return out, nil
}

func Describe(forward vault.Forward) string {
	bind := forward.BindAddr

	if bind == "" {
		bind = defaultBindIP
	}

	switch forward.Kind {
	case vault.ForwardLocal:
		return fmt.Sprintf("%s:%d → %s:%d", bind, forward.BindPort, forward.DestHost, forward.DestPort)
	case vault.ForwardRemote:
		return fmt.Sprintf("remote %s:%d → %s:%d", bind, forward.BindPort, forward.DestHost, forward.DestPort)
	default:
		return fmt.Sprintf("SOCKS5 on %s:%d", bind, forward.BindPort)
	}
}

func Loopback(addr string) bool {
	if addr == "" || addr == "localhost" {
		return true
	}

	ip := net.ParseIP(addr)
	return ip != nil && ip.IsLoopback()
}
