package main

import "github.com/northlighthq/windgate/internal/mobile"

func subcommand(args []string) (int, bool) {
	return 0, false
}

func prepare() bool {
	return true
}

func handoff(args []string) bool {
	return false
}

func run(args []string) error {
	return mobile.Run()
}
