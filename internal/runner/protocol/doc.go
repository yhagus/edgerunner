// Package protocol is the contract between the control plane and the daemon
// inside a runner container. Both sides import it.
//
// # Start
//
// The container's main process is `runnerd start <Setup>`. As root it makes the
// mounts and the network safe, checks that, gives up all privileges and
// becomes the daemon, which writes ReadyLine. If anything fails, the
// container ends instead.
//
// # Connection
//
// The connection is the attached standard input and output of the container's
// main process, which works wherever the control plane reaches the Docker
// Engine: no port is published, and the container needs no route to the
// control plane. The daemon owns both streams, so nothing else in the
// container may write to its standard output. Its standard error is its log.
//
// Over them runs gRPC: the daemon serves RunnerService with Serve, and the
// control plane calls it through Dial. gRPC gives every call its own flow
// control and cancellation, so the viewers of a live preview do not hold up
// the run. A closed connection ends the runner: the daemon kills what it runs
// and exits.
//
// # Screens
//
// A live run has a virtual screen with a VNC server on the loopback interface
// of the container. Display tunnels to it, so the container publishes no port
// for it either. Whoever is connected can use the keyboard and the pointer: the
// control plane decides whose input it passes on (package rfb).
//
// # Interactive Takeover
//
// While a call of Pause lasts, Playwright stops before its next action, so that
// a person can use the browser. runner/playwright/takeover.cjs does that in
// every process with a browser, and captures the state of a login. The daemon
// talks to these over TakeoverSocket, one JSON object per line: see
// TakeoverOrder and TakeoverReport.
//
// # Trust
//
// The control plane trusts nothing it receives. The daemon trusts the control
// plane, and must keep the processes it starts away from the connection, for
// example by running them as another user or by making itself undumpable:
// otherwise they reach it through /proc.
//
// # Container
//
//	/repos/<name>   snapshot of a Tracked Repository, read-only and noexec
//	/qa             QA Assets, writable, noexec
//	/artifacts      output of Playwright, writable, noexec
//	/run/runner     RunDir: a tmpfs, emptied before and after each run
//
// /tmp and /dev/shm are such tmpfs too. All else is read-only.
//
// # Platform tools
//
// The agent's Platform MCP server is `runnerd platform-mcp`, started by the
// CLI. It hands each line of its standard input to the daemon over a local
// socket, the daemon passes it on as a tool message, and tool messages from
// the control plane take the way back, one line each. Neither side of that
// relay looks into a message: the MCP server is in the control plane, so a new
// tool does not change the runner image. Messages over MaxMessage are dropped.
//
// Servers of the MCP Catalog start as `runnerd catalog-mcp <command>`, which
// executes CatalogDir/<command> without arguments, after it reduced its
// environment to PATH, HOME, TMPDIR, LANG and the MCP_PARAM_ variables. The
// environment it inherits holds the token of the Auth Profile.
package protocol

// Version is the version of the protocol. Raise it with every change that an
// older daemon or control plane misunderstands.
const Version = 3

const (
	// MaxChunk is the most bytes of output or file content in one message.
	MaxChunk = 64 << 10
	// MaxMessage is the largest message, encoded.
	MaxMessage = 4 << 20
)

// Paths in the container.
const (
	RepositoriesDir = "/repos"
	AssetsDir       = "/qa"
	ArtifactsDir    = "/artifacts"
	RunDir          = "/run/runner"
	// DaemonPath is the daemon's executable, whose first argument selects one
	// of the commands below.
	DaemonPath = "/opt/runner/bin/runnerd"
	CatalogDir = "/opt/runner/mcp"
	// SearchPath is the PATH of every program.
	SearchPath = "/usr/local/bin:/usr/bin:/bin"
)

// Commands of the daemon's executable.
const (
	// CommandStart is the main process. A Setup in JSON follows.
	CommandStart       = "start"
	CommandPlatformMCP = "platform-mcp"
	CommandCatalogMCP  = "catalog-mcp"
)
