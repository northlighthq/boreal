package sshx

import (
	"strconv"
	"strings"

	"github.com/northlighthq/windgate/internal/core/vault"
)

func ParseQuickConnect(text string) (vault.Host, bool) {
	fields := strings.Fields(strings.TrimSpace(text))

	if len(fields) > 0 && fields[0] == "ssh" {
		fields = fields[1:]
	}

	candidate := vault.Host{Port: 22, Auth: vault.AuthAgent}

	for index := 0; index < len(fields); index++ {
		field := fields[index]

		switch {
		case field == "-p" && index+1 < len(fields):
			candidate.Port, _ = strconv.Atoi(fields[index+1])
			index++
		case field == "-l" && index+1 < len(fields):
			candidate.Username = fields[index+1]
			index++
		case strings.HasPrefix(field, "-"):
		default:
			target := field

			if address, rest, ok := strings.Cut(target, "@"); ok {
				candidate.Username, target = address, rest
			}

			if host, port, ok := strings.Cut(target, ":"); ok && !strings.Contains(port, ":") {
				target = host
				candidate.Port, _ = strconv.Atoi(port)
			}

			candidate.Address = target
		}
	}

	if candidate.Port == 0 {
		candidate.Port = 22
	}

	return candidate, candidate.Address != ""
}
