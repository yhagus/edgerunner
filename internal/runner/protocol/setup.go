package protocol

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Setup is what the first process of a container, started as root, closes
// before it hands over to the daemon. A Launcher passes it as JSON after
// CommandStart. It is visible to whoever inspects the container, so it holds
// no secrets.
type Setup struct {
	// UserID and GroupID are those of the daemon and all programs. Root is
	// refused.
	UserID  int `json:"userId"`
	GroupID int `json:"groupId"`
	// ReadOnly and Writable are the mount points of the Workspace. All become
	// noexec, and the container ends when one cannot.
	ReadOnly []string `json:"readOnly"`
	Writable []string `json:"writable"`
	// Allow lists what programs may reach besides the public internet, and
	// Deny exceptions to that.
	Allow []Destination `json:"allow"`
	Deny  []Destination `json:"deny"`
}

// ReadyLine comes first on the daemon's standard output, before the
// connection, once the setup is complete. Without it, the container ended and
// its standard error says why.
const ReadyLine = "runner ready\n"

// Destination is a network, on all ports or one.
type Destination struct {
	Network netip.Prefix
	// Port 0 stands for all.
	Port uint16
}

// ParseDestination reads an address or a network in CIDR notation, both with
// an optional port: 10.1.2.3, 10.1.0.0/16, 10.1.2.3:443, 10.1.0.0/16:443 or
// [fd12::/16]:443.
func ParseDestination(text string) (Destination, error) {
	invalid := fmt.Errorf("%q is not an address or CIDR network with an optional port", text)
	network, port := text, ""
	if rest, bracketed := strings.CutPrefix(text, "["); bracketed {
		var closed bool
		if network, port, closed = strings.Cut(rest, "]:"); !closed {
			return Destination{}, invalid
		}
	} else if strings.Count(text, ":") == 1 {
		network, port, _ = strings.Cut(text, ":")
	}
	var d Destination
	var err error
	if strings.Contains(network, "/") {
		d.Network, err = netip.ParsePrefix(network)
	} else {
		var address netip.Addr
		address, err = netip.ParseAddr(network)
		if err == nil && address.Zone() == "" {
			d.Network = netip.PrefixFrom(address, address.BitLen())
		}
	}
	// A network with host bits is a typing error more often than not.
	if err != nil || !d.Network.IsValid() || d.Network != d.Network.Masked() || d.Network.Addr().Is4In6() {
		return Destination{}, invalid
	}
	if network != text {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return Destination{}, invalid
		}
		d.Port = uint16(number)
	}
	return d, nil
}

// String returns what ParseDestination reads.
func (d Destination) String() string {
	switch {
	case d.Port == 0:
		return d.Network.String()
	case d.Network.Addr().Is6():
		return fmt.Sprintf("[%s]:%d", d.Network, d.Port)
	default:
		return fmt.Sprintf("%s:%d", d.Network, d.Port)
	}
}

// MarshalText implements encoding.TextMarshaler.
func (d Destination) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler.
func (d *Destination) UnmarshalText(text []byte) error {
	parsed, err := ParseDestination(string(text))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
