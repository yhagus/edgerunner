//go:build linux

package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"

	"golang.org/x/sys/unix"

	"edgerunner/internal/runner/protocol"
)

// neverAllowed are the addresses at which clouds hand out credentials, and
// the link-local networks most of them are in. Allow does not open them.
var neverAllowed = []string{
	"169.254.0.0/16", "fe80::/10",
	"fd00:ec2::254/128",  // AWS
	"100.100.100.200/32", // Alibaba Cloud
	"168.63.129.16/32",   // Azure
	"192.0.0.192/32",     // Oracle Cloud
}

// notPublic are the networks that are not the public internet, by RFC 6890
// and its successors. Runners reach only what Allow lists of them.
var notPublic = []string{
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24",
	"192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3",
	// Inside 2000::/3, outside of which nothing is public. The first two embed
	// IPv4 addresses.
	"2001::/32", "2002::/16", "2001:db8::/32",
}

// deniedProbe is an address that no rule allows, to test the rules with.
var deniedProbe = netip.MustParseAddrPort("169.254.169.254:9")

// closeNetwork limits what programs can reach. The rules apply to the network
// namespace of this container, so they hold whatever the engine's network
// allows, and only root in here could change them.
func closeNetwork(setup protocol.Setup) error {
	nameservers, err := nameservers()
	if err != nil {
		return err
	}
	nft := exec.Command("/usr/sbin/nft", "-f", "-")
	nft.Stdin = strings.NewReader(rules(setup, nameservers))
	if output, err := nft.CombinedOutput(); err != nil {
		return fmt.Errorf("nft: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return checkNetwork()
}

// checkNetwork verifies that the rules work: the kernel refuses to send a
// packet that they reject.
func checkNetwork() error {
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(deniedProbe))
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.Write([]byte{0}); !errors.Is(err, unix.EPERM) {
		return fmt.Errorf("the rules have no effect: a packet to %s got %v", deniedProbe, err)
	}
	return nil
}

// nameservers returns the DNS servers outside the container. Docker's own is
// on the loopback interface.
func nameservers() ([]netip.Addr, error) {
	config, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return nil, err
	}
	var servers []netip.Addr
	for line := range strings.Lines(string(config)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		server, err := netip.ParseAddr(fields[1])
		if err == nil && !server.IsLoopback() {
			servers = append(servers, server.WithZone(""))
		}
	}
	return servers, nil
}

// rules returns the rule set for nft. What it does not accept is dropped.
func rules(setup protocol.Setup, nameservers []netip.Addr) string {
	var out strings.Builder
	for _, server := range nameservers {
		fmt.Fprintf(&out, "    %s daddr %s meta l4proto { tcp, udp } th dport 53 accept\n", family(server), server)
	}
	for _, network := range neverAllowed {
		out.WriteString(rule(protocol.Destination{Network: netip.MustParsePrefix(network)}, "goto refuse"))
	}
	for _, denied := range setup.Deny {
		out.WriteString(rule(denied, "goto refuse"))
	}
	for _, allowed := range setup.Allow {
		out.WriteString(rule(allowed, "accept"))
	}
	for _, network := range notPublic {
		out.WriteString(rule(protocol.Destination{Network: netip.MustParsePrefix(network)}, "goto refuse"))
	}
	// Docker's DNS server asks the servers it knows from in here, as root,
	// which no program is.
	return `table inet runner {
  chain refuse {
    reject with icmpx admin-prohibited
  }
  chain output {
    type filter hook output priority filter; policy drop;
    oifname "lo" accept
    ct state established,related accept
    icmpv6 type { nd-neighbor-solicit, nd-neighbor-advert, nd-router-solicit } accept
    meta skuid 0 meta l4proto { tcp, udp } th dport 53 accept
` + out.String() + `    meta nfproto ipv4 accept
    ip6 daddr 2000::/3 accept
    goto refuse
  }
  chain input {
    type filter hook input priority filter; policy drop;
    iifname "lo" accept
    ct state established,related accept
    icmpv6 type { nd-neighbor-solicit, nd-neighbor-advert, nd-router-advert } accept
  }
  chain forward {
    type filter hook forward priority filter; policy drop;
  }
}
`
}

func rule(d protocol.Destination, verdict string) string {
	port := ""
	if d.Port != 0 {
		port = fmt.Sprintf(" meta l4proto { tcp, udp } th dport %d", d.Port)
	}
	return fmt.Sprintf("    %s daddr %s%s %s\n", family(d.Network.Addr()), d.Network, port, verdict)
}

func family(address netip.Addr) string {
	if address.Is4() {
		return "ip"
	}
	return "ip6"
}
