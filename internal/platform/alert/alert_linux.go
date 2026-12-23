package alert

import (
	"fmt"
	"os"
	"os/exec"
)

func Show(title, message string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)

	if exec.Command("zenity", "--error", "--title", title, "--text", message).Run() == nil {
		return
	}

	exec.Command("kdialog", "--title", title, "--error", message).Run()
}
