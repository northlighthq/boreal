package alert

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

func Show(title, message string) {
	script := fmt.Sprintf("display alert %s message %s as critical", strconv.Quote(title), strconv.Quote(message))

	if exec.Command("osascript", "-e", script).Run() != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
	}
}
