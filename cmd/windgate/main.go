package main

import (
	"log"
	"os"
	"runtime/debug"
	"time"

	"gioui.org/app"

	"github.com/northlighthq/windgate/internal/core/launch"
	windgate "github.com/northlighthq/windgate/internal/desktop"
	windgatemcp "github.com/northlighthq/windgate/internal/mcp"
	"github.com/northlighthq/windgate/internal/platform/instance"
)

func main() {
	args := os.Args[1:]

	if len(args) == 1 && args[0] == windgatemcp.Command {
		os.Exit(windgatemcp.Main())
	}

	if _, ok := launch.Parse(args); ok && instance.Send(args) {
		return
	}

	debug.SetGCPercent(50)
	go func() {
		time.Sleep(4 * time.Second)
		debug.FreeOSMemory()
	}()
	go func() {
		if err := windgate.Run(args); err != nil {
			log.Fatal(err)
		}

		os.Exit(0)
	}()
	for event := range app.Events {
		if opened, ok := event.(app.URLEvent); ok && opened.URL != nil {
			instance.Deliver([]string{opened.URL.String()})
		}
	}
}
