// Package outbound connects to servers that users name, without letting them
// reach the platform's own host or the credentials of its cloud instance.
package outbound

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"syscall"
	"time"
)

// ErrAddressForbidden reports a host with an address that is not allowed.
var ErrAddressForbidden = errors.New("the address is not allowed")

// metadataAddresses serve cloud instance credentials outside the link-local
// range.
var metadataAddresses = []netip.Addr{netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("100.100.100.200")}

// Dialer connects to any host but those with a loopback, link-local, multicast
// or cloud metadata address. Private networks are allowed, because teams run
// servers there.
type Dialer struct {
	Timeout time.Duration
	// AllowLocal turns the check off, for tests and development.
	AllowLocal bool
}

// DialContext connects like net.Dialer. It checks the address a name resolved
// to, so DNS cannot get around the check, and returns ErrAddressForbidden.
func (d Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: d.Timeout, Control: func(_, resolved string, _ syscall.RawConn) error {
		target, err := netip.ParseAddrPort(resolved)
		if err != nil {
			return err
		}
		ip := target.Addr().Unmap()
		if !d.AllowLocal && (!ip.IsGlobalUnicast() || slices.Contains(metadataAddresses, ip)) {
			return ErrAddressForbidden
		}
		return nil
	}}
	return dialer.DialContext(ctx, network, addr)
}
