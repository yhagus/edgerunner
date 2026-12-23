package biz

import (
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// hostName matches lower-case ASCII host names. It allows underscores, which
// container networks use, and leaves internationalized names to Punycode.
var hostName = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*$`)

// numericLabel matches a last label that makes clients read the whole host as
// an IPv4 address, as in 127.1, 2130706433 or 0x7f000001.
var numericLabel = regexp.MustCompile(`^([0-9]+|0x[0-9a-f]*)$`)

// metadataHosts serve cloud instance credentials outside the link-local range.
var metadataHosts = []string{"metadata", "metadata.google.internal", "fd00:ec2::254", "100.100.100.200"}

// normalizeEndpoint validates the base URL of an LLM gateway and returns it
// in the one spelling that is stored: lower-case scheme and host, no trailing
// slash. It returns InvalidEndpoint for anything a runner must not call.
//
// Private addresses are allowed because teams run gateways inside their
// network. Loopback is not: a runner is a container, so it would reach
// itself. Neither are link-local, multicast and metadata addresses, which no
// gateway uses. A name may still resolve to any of these, so this check does
// not replace limits on the runner's network.
func normalizeEndpoint(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", InvalidEndpoint // err repeats the URL, which may hold a password.
	}
	host := strings.ToLower(u.Hostname())
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") || !validPort(u) || !callable(host) {
		return "", InvalidEndpoint
	}
	// The token crosses the network in clear text over http, so http must
	// stay inside it.
	if u.Scheme != "https" && (u.Scheme != "http" || !internalHost(host)) {
		return "", InvalidEndpoint
	}
	u.Host = strings.ToLower(u.Host)
	return strings.TrimRight(u.String(), "/"), nil
}

// validPort reports whether u has no port or a usable one.
func validPort(u *url.URL) bool {
	if u.Port() == "" {
		return !strings.HasSuffix(u.Host, ":")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port != 0
}

// callable reports whether a runner may send requests to host.
func callable(host string) bool {
	if slices.Contains(metadataHosts, host) {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.Zone() == "" && ip.IsGlobalUnicast() && !slices.Contains(metadataHosts, ip.String())
	}
	return hostName.MatchString(host) && !numericLabel.MatchString(lastLabel(host)) && lastLabel(host) != "localhost"
}

// internalHost reports whether host cannot be on the public internet: a
// private address, a name without a domain such as a container's, or one
// under a suffix that public DNS does not delegate.
func internalHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().IsPrivate()
	}
	return !strings.Contains(host, ".") || slices.Contains([]string{"internal", "local"}, lastLabel(host))
}

func lastLabel(host string) string { return host[strings.LastIndexByte(host, '.')+1:] }
