package sshx

import (
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func quoteArg(value string) (string, bool) {
	for _, letter := range value {
		safe := letter >= 'a' && letter <= 'z' || letter >= 'A' && letter <= 'Z' || letter >= '0' && letter <= '9' || strings.ContainsRune("._-:@[] ", letter)

		if !safe {
			return "", false
		}
	}

	if strings.Contains(value, " ") {
		return `"` + value + `"`, true
	}

	return value, true
}

func shellCommand(line string) *exec.Cmd {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd.exe /d /s /c "` + line + `"`,
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}

	return cmd
}
