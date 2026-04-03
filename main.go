package main

import (
	"os"

	"github.com/bmaltais/tko/cmd"
)

// tkoSubcommands are tko's own commands — everything else is proxied.
var tkoSubcommands = map[string]bool{
	"analyze":    true,
	"review":     true,
	"gain":       true,
	"init":       true,
	"help":       true,
	"completion": true,
	"--help":     true,
	"-h":         true,
	"version":    true,
}

func main() {
	args := os.Args[1:]

	// If no args, or first arg is a tko subcommand, hand off to cobra.
	if len(args) == 0 || tkoSubcommands[args[0]] {
		cmd.Execute()
		return
	}

	// Everything else: proxy mode.
	cmd.Proxy(args)
}
