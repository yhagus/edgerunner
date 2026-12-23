package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/go-git/go-git/v5/plumbing/format/pktline"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/skeema/knownhosts"
	"golang.org/x/crypto/ssh"
)

var (
	errHostKeyChanged = errors.New("the SSH host presented another key than before")
	errHostUnknown    = errors.New("the SSH host is not in known_hosts")
)

const defaultSSHPort = 22

// sshTransport fetches over SSH. go-git's own transport reads the user's
// ssh_config and agent and ignores the context until it is connected.
type sshTransport struct {
	dialer remoteDialer
	// knownHosts decides which hosts are trusted. Without it, a host is
	// trusted once and pinned from then on.
	knownHosts *knownhosts.HostKeyDB
}

// sshAuth signs in with a private key.
type sshAuth struct {
	signer ssh.Signer
	// pinned is the only accepted host key in authorized_keys format; empty
	// accepts any.
	pinned string
	// presented is the key of the host once connected.
	presented string
}

func newSSHAuth(privateKey, pinned string) (*sshAuth, error) {
	signer, err := ssh.ParsePrivateKey([]byte(privateKey))
	if err != nil {
		return nil, errors.New("unreadable SSH private key") // The cause may quote the key.
	}
	return &sshAuth{signer: signer, pinned: pinned}, nil
}

func (*sshAuth) Name() string     { return "ssh-key" }
func (a *sshAuth) String() string { return a.Name() }

func (t sshTransport) NewUploadPackSession(ep *transport.Endpoint, auth transport.AuthMethod) (transport.UploadPackSession, error) {
	key, ok := auth.(*sshAuth)
	if !ok {
		return nil, transport.ErrInvalidAuthMethod
	}
	return &sshSession{transport: t, endpoint: ep, auth: key}, nil
}

// NewReceivePackSession always fails: Tracked Repositories are read-only.
func (sshTransport) NewReceivePackSession(*transport.Endpoint, transport.AuthMethod) (transport.ReceivePackSession, error) {
	return nil, errors.New("pushing is not supported")
}

// clientConfig returns how to connect to the host at addr.
func (t sshTransport) clientConfig(addr string, ep *transport.Endpoint, auth *sshAuth) *ssh.ClientConfig {
	cfg := &ssh.ClientConfig{User: ep.User, Auth: []ssh.AuthMethod{ssh.PublicKeys(auth.signer)}, Timeout: connectTimeout}
	check := func(string, net.Addr, ssh.PublicKey) error { return nil }
	switch {
	case t.knownHosts != nil:
		cfg.HostKeyAlgorithms = t.knownHosts.HostKeyAlgorithms(addr)
		check = func(host string, remote net.Addr, key ssh.PublicKey) error {
			err := t.knownHosts.HostKeyCallback()(host, remote, key)
			switch {
			case knownhosts.IsHostKeyChanged(err):
				return errHostKeyChanged
			case knownhosts.IsHostUnknown(err):
				return errHostUnknown
			default:
				return err
			}
		}
	case auth.pinned != "":
		// Ask for the pinned type of key, because a host may have several.
		algorithm, _, _ := strings.Cut(auth.pinned, " ")
		cfg.HostKeyAlgorithms = []string{algorithm}
		if algorithm == ssh.KeyAlgoRSA {
			cfg.HostKeyAlgorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
		}
		check = func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if marshalHostKey(key) != auth.pinned {
				return errHostKeyChanged
			}
			return nil
		}
	}
	cfg.HostKeyCallback = func(host string, remote net.Addr, key ssh.PublicKey) error {
		if err := check(host, remote, key); err != nil {
			return err
		}
		auth.presented = marshalHostKey(key)
		return nil
	}
	return cfg
}

// marshalHostKey returns key in authorized_keys format without a newline.
func marshalHostKey(key ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

// sshSession runs git-upload-pack on the host. It connects on first use, so
// that the context of that call bounds the connection as well.
type sshSession struct {
	transport sshTransport
	endpoint  *transport.Endpoint
	auth      *sshAuth

	client     *ssh.Client
	command    *ssh.Session
	stdin      io.WriteCloser
	stdout     io.Reader
	stderr     *headBuffer
	advertised *packp.AdvRefs
	// release stops closing the connection when the context ends.
	release func() bool
}

func (s *sshSession) connect(ctx context.Context) error {
	port := s.endpoint.Port
	if port == 0 {
		port = defaultSSHPort
	}
	addr := net.JoinHostPort(strings.Trim(s.endpoint.Host, "[]"), strconv.Itoa(port))
	conn, err := s.transport.dialer.dial(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	s.release = context.AfterFunc(ctx, func() { conn.Close() })
	c, channels, requests, err := ssh.NewClientConn(conn, addr, s.transport.clientConfig(addr, s.endpoint, s.auth))
	if err != nil {
		conn.Close()
		// The package has no error value for a rejected key.
		if strings.Contains(err.Error(), "unable to authenticate") {
			return fmt.Errorf("%w: %w", transport.ErrAuthenticationRequired, err)
		}
		return err
	}
	s.client = ssh.NewClient(c, channels, requests)
	if s.command, err = s.client.NewSession(); err != nil {
		return err
	}
	s.stderr = &headBuffer{}
	s.command.Stderr = s.stderr
	if s.stdin, err = s.command.StdinPipe(); err != nil {
		return err
	}
	if s.stdout, err = s.command.StdoutPipe(); err != nil {
		return err
	}
	return s.command.Start(transport.UploadPackServiceName + " " + shellQuote(s.endpoint.Path))
}

func (s *sshSession) AdvertisedReferences() (*packp.AdvRefs, error) {
	return s.AdvertisedReferencesContext(context.Background())
}

func (s *sshSession) AdvertisedReferencesContext(ctx context.Context) (*packp.AdvRefs, error) {
	if s.advertised != nil {
		return s.advertised, nil
	}
	if err := s.connect(ctx); err != nil {
		return nil, err
	}
	refs := packp.NewAdvRefs()
	err := refs.Decode(s.stdout)
	if errors.Is(err, packp.ErrEmptyAdvRefs) || err == nil && refs.IsEmpty() {
		return nil, transport.ErrEmptyRemoteRepository
	}
	if err != nil {
		return nil, s.refusal(err)
	}
	transport.FilterUnsupportedCapabilities(refs.Capabilities)
	s.advertised = refs
	return refs, nil
}

// refusal explains why the host sent something other than references. Hosts
// report a missing repository only in words.
func (s *sshSession) refusal(err error) error {
	s.stdin.Close()
	_ = s.command.Wait() // Collects the rest of stderr; err already says it failed.
	said := s.stderr.String()
	if line, ok := errors.AsType[*pktline.ErrorLine](err); ok {
		said += line.Text
	}
	said = strings.ToLower(said)
	for _, phrase := range []string{"not found", "not be found", "does not exist", "not appear to be a git repository", "access denied"} {
		if strings.Contains(said, phrase) {
			return transport.ErrRepositoryNotFound
		}
	}
	return err
}

func (s *sshSession) UploadPack(ctx context.Context, req *packp.UploadPackRequest) (*packp.UploadPackResponse, error) {
	if req.IsEmpty() {
		return nil, transport.ErrEmptyUploadPackRequest
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if _, err := s.AdvertisedReferencesContext(ctx); err != nil {
		return nil, err
	}
	if err := req.UploadRequest.Encode(s.stdin); err != nil {
		return nil, err
	}
	if err := req.UploadHaves.Encode(s.stdin, true); err != nil {
		return nil, err
	}
	if err := pktline.NewEncoder(s.stdin).EncodeString("done\n"); err != nil {
		return nil, err
	}
	if err := s.stdin.Close(); err != nil {
		return nil, err
	}
	res := packp.NewUploadPackResponse(req)
	if err := res.Decode(io.NopCloser(s.stdout)); err != nil {
		return nil, err
	}
	return res, nil
}

// Close ends the connection.
func (s *sshSession) Close() error {
	if s.release != nil {
		s.release()
	}
	if s.client == nil {
		return nil
	}
	// The host may have closed the connection first.
	if err := s.client.Close(); err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// shellQuote quotes path for the shell the host starts, as Git does.
func shellQuote(path string) string {
	return "'" + strings.NewReplacer("'", `'\''`, "!", `'\!'`).Replace(path) + "'"
}

// headBuffer keeps the beginning of what is written to it. It is safe for
// concurrent use.
type headBuffer struct {
	mu   sync.Mutex
	head bytes.Buffer
}

const headBufferSize = 4 << 10

func (b *headBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.head.Write(p[:min(len(p), headBufferSize-b.head.Len())])
	return len(p), nil
}

func (b *headBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.head.String()
}
