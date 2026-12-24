package launch

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	KindSSH  = "ssh"
	KindSFTP = "sftp"

	KindTerminal = "terminal"
	KindNewHost  = "new-host"
	KindSearch   = "search"
	KindLock     = "lock"
)

const (
	FlagHost     = "--host"
	FlagSFTP     = "--sftp"
	FlagTerminal = "--terminal"
	FlagNewHost  = "--new-host"
	FlagSearch   = "--search"
	FlagLock     = "--lock"
)

var hostFlags = map[string]string{FlagHost: KindSSH, FlagSFTP: KindSFTP}

var actionFlags = map[string]string{
	FlagTerminal: KindTerminal,
	FlagNewHost:  KindNewHost,
	FlagSearch:   KindSearch,
	FlagLock:     KindLock,
}

type Request struct {
	Kind   string     `json:"kind"`
	HostID string     `json:"hostId,omitempty"`
	Host   vault.Host `json:"host"`
	Dir    string     `json:"dir,omitempty"`
}

func Parse(args []string) (Request, bool) {
	if len(args) == 0 {
		return Request{}, false
	}

	first := strings.TrimSpace(args[0])

	if kind, ok := actionFlags[first]; ok {
		return Request{Kind: kind}, true
	}

	if kind, ok := hostFlags[first]; ok {
		if len(args) < 2 || args[1] == "" {
			return Request{}, false
		}

		return Request{Kind: kind, HostID: args[1]}, true
	}

	if link, err := url.Parse(first); err == nil && (link.Scheme == KindSSH || link.Scheme == KindSFTP) && link.Host != "" {
		return fromURL(link)
	}

	switch strings.ToLower(first) {
	case KindSSH:
		host, ok := sshx.ParseQuickConnect(strings.Join(args[1:], " "))
		return Request{Kind: KindSSH, Host: host}, ok
	case KindSFTP:
		return sftpArgs(args[1:])
	}

	return Request{}, false
}

func fromURL(link *url.URL) (Request, bool) {
	request := Request{Kind: link.Scheme, Host: vault.Host{Address: link.Hostname(), Port: 22, Auth: vault.AuthAgent}}

	if link.User != nil {
		request.Host.Username, _, _ = strings.Cut(link.User.Username(), ";")
	}

	if port := link.Port(); port != "" {
		number, err := strconv.Atoi(port)

		if err != nil || number <= 0 || number > 65535 {
			return Request{}, false
		}

		request.Host.Port = number
	}

	if request.Kind == KindSFTP {
		request.Dir = cleanDir(link.Path)
	}

	return request, request.Host.Address != ""
}

func sftpArgs(args []string) (Request, bool) {
	request := Request{Kind: KindSFTP, Host: vault.Host{Port: 22, Auth: vault.AuthAgent}}

	for index := 0; index < len(args); index++ {
		arg := args[index]

		switch {
		case (arg == "-P" || arg == "-p") && index+1 < len(args):
			request.Host.Port, _ = strconv.Atoi(args[index+1])
			index++
		case strings.HasPrefix(arg, "-"):
		default:
			target := arg

			if user, rest, ok := strings.Cut(target, "@"); ok {
				request.Host.Username, target = user, rest
			}

			host, dir := splitRemote(target)
			request.Host.Address, request.Dir = host, dir
		}
	}

	if request.Host.Port <= 0 || request.Host.Port > 65535 {
		request.Host.Port = 22
	}

	return request, request.Host.Address != ""
}

func splitRemote(text string) (host, dir string) {
	if strings.HasPrefix(text, "[") {
		end := strings.Index(text, "]")

		if end < 0 {
			return text, ""
		}

		host, rest := text[1:end], text[end+1:]
		_, dir, _ = strings.Cut(rest, ":")
		return host, cleanDir(dir)
	}

	if net.ParseIP(text) != nil {
		return text, ""
	}

	host, dir, _ = strings.Cut(text, ":")
	return host, cleanDir(dir)
}

func cleanDir(path string) string {
	if path == "" || path == "/" {
		return ""
	}

	return path
}
