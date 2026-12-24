package docker

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strconv"

	"edgerunner/internal/runner/protocol"
)

// Services returns an Options.Deny for the services at addresses, which have
// the form host:port as this process dials or listens on them. A name is
// looked up every time. A loopback address or none stands for all addresses
// of this host, because that is where a container would find the service.
func Services(addresses ...string) func(context.Context) ([]protocol.Destination, error) {
	return func(ctx context.Context) ([]protocol.Destination, error) {
		own, err := ownAddresses()
		if err != nil {
			return nil, err
		}
		var denied []protocol.Destination
		for _, address := range addresses {
			host, text, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			port, err := strconv.ParseUint(text, 10, 16)
			if err != nil {
				return nil, fmt.Errorf("address %s: invalid port", address)
			}
			found := []netip.Addr{netip.IPv4Unspecified()}
			if host != "" {
				if found, err = net.DefaultResolver.LookupNetIP(ctx, "ip", host); err != nil {
					return nil, err
				}
			}
			for _, ip := range found {
				ip = ip.Unmap().WithZone("")
				ips := []netip.Addr{ip}
				if ip.IsLoopback() || ip.IsUnspecified() {
					ips = own
				}
				for _, ip := range ips {
					denied = append(denied, protocol.Destination{Network: netip.PrefixFrom(ip, ip.BitLen()), Port: uint16(port)})
				}
			}
		}
		return denied, nil
	}
}

// ownAddresses returns the addresses of this host that others can reach.
func ownAddresses() ([]netip.Addr, error) {
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var own []netip.Addr
	for _, address := range interfaces {
		if network, ok := address.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(network.IP); ok && !ip.Unmap().IsLoopback() && !ip.IsLinkLocalUnicast() {
				own = append(own, ip.Unmap())
			}
		}
	}
	return own, nil
}
