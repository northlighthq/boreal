package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"strings"

	"golang.org/x/crypto/ssh"
)

func main() {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	config := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if string(password) == "demo" {
			return nil, nil
		}
		return nil, fmt.Errorf("no")
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:2222")

	if err != nil {
		panic(err)
	}
	for {
		conn, err := listener.Accept()

		if err != nil {
			return
		}
		go func() {
			_, chans, reqs, err := ssh.NewServerConn(conn, config)

			if err != nil {
				return
			}
			go ssh.DiscardRequests(reqs)
			for next := range chans {
				if next.ChannelType() != "session" {
					next.Reject(ssh.UnknownChannelType, "no")
					continue
				}
				ch, reqs, _ := next.Accept()
				go serve(ch, reqs)
			}
		}()
	}
}

func serve(ch ssh.Channel, reqs <-chan *ssh.Request) {
	for req := range reqs {
		switch req.Type {
		case "pty-req", "env", "window-change":
			req.Reply(true, nil)
		case "shell":
			req.Reply(true, nil)
			go shell(ch)
		default:
			req.Reply(false, nil)
		}
	}
}

func shell(ch ssh.Channel) {
	prompt := "\x1b[34mdeploy@web-01\x1b[0m:\x1b[32m~/app\x1b[0m$ "
	fmt.Fprint(ch, "Welcome to Ubuntu 26.04 LTS\r\n\r\n", prompt)
	line := ""
	buf := make([]byte, 256)
	for {
		count, err := ch.Read(buf)

		if err != nil {
			return
		}
		for _, letter := range string(buf[:count]) {
			switch letter {
			case '\r':
				fmt.Fprint(ch, "\r\n")
				switch {
				case line == "ls":
					fmt.Fprint(ch, "\x1b[1;34mapp\x1b[0m  \x1b[1;34mlogs\x1b[0m  \x1b[1;32mdeploy.sh\x1b[0m  README.md  compose.yaml\r\n")
				case line == "seq":
					for number := 1; number <= 80; number++ {
						fmt.Fprintf(ch, "line %d \x1b[3%dmcolour\x1b[0m\r\n", number, number%7+1)
					}
				case line == "emoji":
					fmt.Fprint(ch, "🚀 ✅ 🔥 ┌──┐ │ok│ └──┘  \r\n")
				case line == "exit":
					ch.Close()
					return
				case strings.HasPrefix(line, "echo "):
					fmt.Fprint(ch, line[5:], "\r\n")
				case line != "":
					fmt.Fprint(ch, "\x1b[31m", line, ": command not found\x1b[0m\r\n")
				}
				line = ""
				fmt.Fprint(ch, prompt)
			case 127:
				if line != "" {
					line = line[:len(line)-1]
					fmt.Fprint(ch, "\b \b")
				}
			case 3:
				line = ""
				fmt.Fprint(ch, "^C\r\n", prompt)
			default:
				line += string(letter)
				fmt.Fprint(ch, string(letter))
			}
		}
	}
}
