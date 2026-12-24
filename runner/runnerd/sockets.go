//go:build linux

package main

import (
	"bufio"
	"errors"
	"io"
	"net"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"edgerunner/internal/runner/protocol"
)

const (
	// socketDir holds the sockets of the daemon.
	socketDir = "/run/runnerd"
	// toolSocket is where the daemon listens for platform-mcp.
	toolSocket = socketDir + "/tools.sock"
	// writeTimeout is how long a client may leave its socket unread.
	writeTimeout = 5 * time.Second
	// maxSocketLine is the longest line that fits into a message.
	maxSocketLine = protocol.MaxMessage - 1024
)

// lineSocket exchanges lines with one client at a time.
type lineSocket struct {
	listener net.Listener
	mu       sync.Mutex
	client   net.Conn
	closed   bool
}

func listen(address string) (*lineSocket, error) {
	listener, err := net.Listen("unix", address)
	if err != nil {
		return nil, err
	}
	return &lineSocket{listener: listener}, nil
}

// serve calls received for each line of the clients until close. It must not
// keep the slice.
func (s *lineSocket) serve(received func(line []byte)) {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		if !s.adopt(conn) {
			conn.Close()
			return
		}
		readLines(conn, received)
		conn.Close()
	}
}

// adopt makes conn the client, unless the socket is closed.
func (s *lineSocket) adopt(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client = conn
	return !s.closed
}

// write sends a line to the client. Without one, the line is lost.
func (s *lineSocket) write(line []byte) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return
	}
	_ = s.client.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := s.client.Write(append(line, '\n')); err != nil {
		s.client.Close() // Half a line would garble the next one.
		s.client = nil
	}
}

// close ends serve after the lines that already arrived. The clients must be
// gone, or it cuts them off.
func (s *lineSocket) close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.listener.Close()
	if s.client != nil {
		_ = s.client.SetReadDeadline(time.Now().Add(writeTimeout))
	}
}

// readLines calls received for each line without its line feed, and drops
// those over maxSocketLine.
func readLines(r io.Reader, received func([]byte)) {
	reader := bufio.NewReaderSize(r, 64<<10)
	var line []byte
	tooLong := false
	for {
		part, err := reader.ReadSlice('\n')
		if tooLong = tooLong || len(line)+len(part) > maxSocketLine; tooLong {
			line = line[:0]
		} else {
			line = append(line, part...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if text := trimLine(line); len(text) > 0 {
			received(text)
		}
		line, tooLong = line[:0], false
		if err != nil {
			return
		}
	}
}

func trimLine(line []byte) []byte {
	for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
		line = line[:len(line)-1]
	}
	return line
}

// relayPlatformMCP connects its standard streams with the daemon until either
// side ends.
func relayPlatformMCP() error {
	conn, err := net.Dial("unix", toolSocket)
	if err != nil {
		return err
	}
	defer conn.Close()
	ended := make(chan error, 2)
	go func() {
		_, err := io.Copy(conn, os.Stdin)
		ended <- err
	}()
	go func() {
		_, err := io.Copy(os.Stdout, conn)
		ended <- err
	}()
	return <-ended
}

// catalogCommand matches the names of catalog commands, which are files.
var catalogCommand = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// execCatalogServer becomes a server of the MCP Catalog, without the rest of
// the CLI's environment.
func execCatalogServer(command string) error {
	if !catalogCommand.MatchString(command) {
		return errors.New("invalid catalog command")
	}
	var env []string
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		switch name {
		case "PATH", "HOME", "TMPDIR", "LANG":
			env = append(env, variable)
		default:
			if strings.HasPrefix(name, "MCP_PARAM_") {
				env = append(env, variable)
			}
		}
	}
	return syscall.Exec(path.Join(protocol.CatalogDir, command), []string{command}, env)
}
