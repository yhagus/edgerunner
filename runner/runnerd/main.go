//go:build linux

// Command runnerd is the main process of a runner container and everything
// else of the platform that runs in there. It exists in the runner image only
// and is no part of the control plane. The package
// edgerunner/internal/runner/protocol documents what it does for the control
// plane.
//
//	runnerd start <setup>          closes the container, then becomes the daemon
//	runnerd serve                  the daemon, without any privileges
//	runnerd platform-mcp           relays the Platform MCP server to the CLI
//	runnerd catalog-mcp <command>  starts a server of the MCP Catalog
package main

import (
	"errors"
	"fmt"
	"os"

	"edgerunner/internal/runner/protocol"
)

// commandServe is started by CommandStart alone.
const commandServe = "serve"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "runnerd:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == protocol.CommandStart:
		return start(args[1])
	case len(args) == 1 && args[0] == commandServe:
		return serve()
	case len(args) == 1 && args[0] == protocol.CommandPlatformMCP:
		return relayPlatformMCP()
	case len(args) == 2 && args[0] == protocol.CommandCatalogMCP:
		return execCatalogServer(args[1])
	default:
		return errors.New("usage: runnerd start <setup> | platform-mcp | catalog-mcp <command>")
	}
}
