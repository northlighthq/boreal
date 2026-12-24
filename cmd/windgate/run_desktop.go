//go:build !android

package main

import (
	"errors"
	"os"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/launch"
	windgate "github.com/northlighthq/windgate/internal/desktop"
	windgatemcp "github.com/northlighthq/windgate/internal/mcp"
	"github.com/northlighthq/windgate/internal/mobile"
	"github.com/northlighthq/windgate/internal/platform/alert"
	"github.com/northlighthq/windgate/internal/platform/instance"
)

const mobilePreview = "WINDGATE_MOBILE"

func subcommand(args []string) (int, bool) {
	if len(args) == 1 && args[0] == windgatemcp.Command {
		return windgatemcp.Main(), true
	}

	return 0, false
}

func prepare() bool {
	if previewing() {
		config.UsePreview()
		return true
	}

	if err := config.Migrate(); err != nil {
		alert.Show(migrateTitle, migrateMessage(err))
		return false
	}

	startDiagnostics()
	return true
}

func handoff(args []string) bool {
	_, ok := launch.Parse(args)
	return ok && !previewing() && instance.Send(args)
}

func run(args []string) error {
	if previewing() {
		return mobile.Run()
	}

	return windgate.Run(args)
}

func previewing() bool {
	return os.Getenv(mobilePreview) != ""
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
