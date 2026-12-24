//go:build !windows

package sshx

import (
	"os/exec"
	"strings"
)

func quoteArg(value string) (string, bool) {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'", true
}

func shellCommand(line string) *exec.Cmd {
	return exec.Command("/bin/sh", "-c", "exec "+line)
}
