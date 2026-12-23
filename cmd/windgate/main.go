package main

import (
	"errors"
	"log"
	"os"
	"runtime/debug"
	"time"

	"gioui.org/app"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/launch"
	windgate "github.com/northlighthq/windgate/internal/desktop"
	windgatemcp "github.com/northlighthq/windgate/internal/mcp"
	"github.com/northlighthq/windgate/internal/platform/alert"
	"github.com/northlighthq/windgate/internal/platform/instance"
)

func main() {
	args := os.Args[1:]

	if len(args) == 1 && args[0] == windgatemcp.Command {
		os.Exit(windgatemcp.Main())
	}

	if err := config.Migrate(); err != nil {
		alert.Show(migrateTitle, migrateMessage(err))
		os.Exit(1)
	}

	startDiagnostics()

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

const migrateTitle = "Windgate couldn't move your Boreal data"

func migrateMessage(err error) string {
	var moved *config.MigrateError

	if !errors.As(err, &moved) {
		return err.Error() + "\n\nNothing was changed."
	}

	reason := moved.Err
	var link *os.LinkError

	if errors.As(reason, &link) {
		reason = link.Err
	}

	return "Windgate needs to move " + moved.From + " to " + moved.To + ", but it couldn't: " + reason.Error() + ".\n\nClose Boreal and any program using that folder, then open Windgate again. Nothing was changed."
}
