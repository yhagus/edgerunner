//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/runner/protocol"
)

// Files of the image.
const (
	claudePath     = "/usr/local/bin/claude"
	nodePath       = "/usr/local/bin/node"
	playwrightPath = "/opt/runner/node_modules/@playwright/test/cli.js"
	// configPath wraps the configuration in the QA Assets.
	configPath   = "/opt/runner/playwright/playwright.config.ts"
	browsersPath = "/ms-playwright"
	// noBrowsersPath does not exist. Playwright names it when a test of an
	// API-only run asks for a browser.
	noBrowsersPath = "/no-browser-in-api-only-runs"
)

// program says how to run what a Start asks for.
type program struct {
	path string
	args []string
	env  []string
	// socket is where a helper of the program sends lines, and received turns
	// one into a message for the control plane.
	socket   string
	received func(line []byte) *protocol.RunResponse
	// display starts the virtual screen first.
	display bool
}

func newProgram(start *protocol.Start) (program, error) {
	var env []string
	for name, value := range start.GetEnv() {
		env = append(env, name+"="+value)
	}
	switch start.GetProgram() {
	case protocol.Program_PROGRAM_CLAUDE:
		return program{path: claudePath, args: append([]string{"claude"}, start.GetArgs()...), env: env, socket: toolSocket,
			received: func(line []byte) *protocol.RunResponse {
				return &protocol.RunResponse{Message: &protocol.RunResponse_Tool{Tool: line}}
			}}, nil
	case protocol.Program_PROGRAM_PLAYWRIGHT:
		if len(start.GetArgs()) == 0 || start.GetArgs()[0] != "test" {
			return program{}, status.Error(codes.InvalidArgument, "Playwright only runs tests")
		}
		mode := start.GetEnv()[protocol.VariableMode]
		browsers := browsersPath
		if mode == protocol.ModeAPI {
			browsers = noBrowsersPath
		}
		env = append(env, "PLAYWRIGHT_BROWSERS_PATH="+browsers)
		live := mode == protocol.ModeLive
		if live {
			env = append(env, "DISPLAY="+displayName)
		}
		// Options go before the list of files.
		args := []string{"node", playwrightPath, "test", "--config=" + configPath}
		return program{path: nodePath, args: append(args, start.GetArgs()[1:]...), env: env, socket: protocol.ProgressSocket, display: live,
			received: func(line []byte) *protocol.RunResponse {
				return &protocol.RunResponse{Message: &protocol.RunResponse_Progress{Progress: line}}
			}}, nil
	default:
		return program{}, status.Error(codes.InvalidArgument, "unknown program")
	}
}

// The virtual screen of a live run. Its VNC server listens on the loopback
// interface of the container, where the live preview picks it up.
const (
	displayName   = ":99"
	displaySocket = "/tmp/.X11-unix/X99"
	vncPort       = "5900"
	screenSize    = "1280x720x24"
	// displayTimeout is how long the X server may take to start.
	displayTimeout = 15 * time.Second
)

// startDisplay starts an X server and a VNC server for it. They end with the
// run.
func (r *execution) startDisplay() error {
	quiet, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer quiet.Close()
	env := []string{"PATH=" + protocol.SearchPath, "HOME=" + protocol.RunDir, "TMPDIR=" + temporaryDir, "LANG=C.UTF-8", "DISPLAY=" + displayName}
	helper := func(path string, args ...string) error {
		_, _, err := r.processes.start(child{path: path, args: slices.Concat([]string{path}, args), env: env, files: [3]*os.File{quiet, quiet, quiet}})
		if err != nil {
			return fmt.Errorf("start %s: %w", path, err)
		}
		return nil
	}
	if err := helper("/usr/bin/Xvfb", displayName, "-screen", "0", screenSize, "-nolisten", "tcp"); err != nil {
		return err
	}
	deadline := time.Now().Add(displayTimeout)
	for {
		if _, err := os.Stat(displaySocket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("the X server does not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return helper("/usr/bin/x11vnc", "-display", displayName, "-forever", "-shared", "-nopw", "-localhost", "-noipv6",
		"-cursor", "most", "-nosel", "-noremote", "-rfbport", vncPort)
}
