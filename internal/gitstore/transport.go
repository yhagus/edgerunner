package gitstore

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/server"
	"github.com/skeema/knownhosts"

	"edgerunner/internal/biz"
)

const (
	// connectTimeout bounds opening a connection, including its handshake.
	connectTimeout = 15 * time.Second
	// stallTimeout ends a connection whose peer sends nothing. Git servers
	// send keep-alives while they prepare a pack.
	stallTimeout = time.Minute
)

// Options configures how mirrors reach their remotes.
type Options struct {
	// CAFile names a PEM file of certificate authorities to trust for https
	// remotes besides the system's. Empty adds none.
	CAFile string
	// KnownHostsFile lists the trusted SSH hosts. Empty trusts the key a
	// host presents at the first sync of a Tracked Repository.
	KnownHostsFile string
	// AllowLocalRemotes accepts file:// remotes and hosts with a loopback,
	// link-local or cloud metadata address.
	AllowLocalRemotes bool
}

// NewMirrors returns the mirrors stored under root. It fails when a file
// that opts names cannot be read. It also restricts go-git to the allowed
// transports, for the whole process.
func NewMirrors(root string, opts Options) (*Mirrors, error) {
	roots, err := certificateAuthorities(opts.CAFile)
	if err != nil {
		return nil, fmt.Errorf("GIT_CA_FILE: %w", err)
	}
	dialer := remoteDialer{allowLocal: opts.AllowLocalRemotes}
	ssh := sshTransport{dialer: dialer}
	if opts.KnownHostsFile != "" {
		if ssh.knownHosts, err = knownhosts.NewDB(opts.KnownHostsFile); err != nil {
			return nil, fmt.Errorf("GIT_SSH_KNOWN_HOSTS: %w", err)
		}
	}
	client.Protocols = map[string]transport.Transport{
		"https": githttp.NewClient(&http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           dialer.dial,
			TLSClientConfig:       &tls.Config{RootCAs: roots},
			TLSHandshakeTimeout:   connectTimeout,
			ResponseHeaderTimeout: stallTimeout,
			IdleConnTimeout:       stallTimeout,
			ForceAttemptHTTP2:     true,
		}}),
		"ssh": ssh,
	}
	if opts.AllowLocalRemotes {
		client.Protocols["file"] = server.NewClient(server.DefaultLoader)
	}
	return &Mirrors{root: root}, nil
}

// certificateAuthorities returns the system's authorities and those in file,
// or nil, which means the system's, when file is empty.
func certificateAuthorities(file string) (*x509.CertPool, error) {
	if file == "" {
		return nil, nil
	}
	pem, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, err
	}
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("no PEM certificate found")
	}
	return roots, nil
}

// metadataAddresses serve cloud instance credentials outside the link-local
// range.
var metadataAddresses = []netip.Addr{netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("100.100.100.200")}

var errAddressForbidden = errors.New("the remote's address is not allowed")

// remoteDialer connects to the hosts users name. Private networks are
// allowed, because teams run Git servers there.
type remoteDialer struct{ allowLocal bool }

// dial connects to a remote that has to keep sending. It checks the address
// a name resolved to, so DNS cannot get around the check.
func (d remoteDialer) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: connectTimeout, Control: func(_, resolved string, _ syscall.RawConn) error {
		target, err := netip.ParseAddrPort(resolved)
		if err != nil {
			return err
		}
		ip := target.Addr().Unmap()
		if !d.allowLocal && (!ip.IsGlobalUnicast() || slices.Contains(metadataAddresses, ip)) {
			return errAddressForbidden
		}
		return nil
	}}
	conn, err := dialer.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	return stallingConn{conn}, nil
}

// stallingConn fails a read or write that makes no progress for
// stallTimeout.
type stallingConn struct{ net.Conn }

func (c stallingConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(stallTimeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

func (c stallingConn) Write(p []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(stallTimeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

func basicAuth(login *biz.GitLogin) transport.AuthMethod {
	return &githttp.BasicAuth{Username: login.Username, Password: login.Secret.Reveal()}
}

// syncError classifies a failed exchange with a remote. Errors of the local
// file system stay as they are.
func syncError(err error) error {
	code := biz.SyncRemoteFailed
	switch {
	case errors.Is(err, errAddressForbidden):
		code = biz.SyncRemoteForbidden
	case errors.Is(err, errHostKeyChanged):
		code = biz.SyncHostKeyChanged
	case errors.Is(err, errHostUnknown):
		code = biz.SyncHostUnknown
	case errors.Is(err, transport.ErrAuthenticationRequired), errors.Is(err, transport.ErrAuthorizationFailed), errors.Is(err, transport.ErrInvalidAuthMethod):
		code = biz.SyncAuthenticationFailed
	case errors.Is(err, transport.ErrRepositoryNotFound):
		code = biz.SyncRepositoryNotFound
	case errors.Is(err, transport.ErrEmptyRemoteRepository):
		code = biz.SyncRepositoryEmpty
	default:
		if _, ok := errors.AsType[*fs.PathError](err); ok {
			return err
		}
		if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
			code = biz.SyncCertificateUntrusted
		} else if _, ok := errors.AsType[net.Error](err); ok {
			code = biz.SyncRemoteUnreachable
		}
	}
	return &biz.SyncError{Code: code, Err: err}
}
