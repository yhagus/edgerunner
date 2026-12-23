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

// EndpointRules tells users which URLs parseEndpoint accepts.
const EndpointRules = "Must be an https URL, or an http URL to a private address or internal name, without credentials, query or fragment. Loopback and link-local addresses are not reachable"

// normalizeEndpoint validates the base URL of an LLM gateway and returns it
// in the one spelling that is stored: lower-case scheme and host, no trailing
// slash. It returns InvalidEndpoint for anything a runner must not call.
func normalizeEndpoint(raw string) (string, error) {
	u, ok := parseEndpoint(raw)
	if !ok {
		return "", InvalidEndpoint
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// TestTargetRules tells users which URLs normalizeTestTarget accepts.
const TestTargetRules = "Must be an http or https URL without credentials, query or fragment. Loopback and link-local addresses are not reachable"

// normalizeTestTarget validates a base URL that tests run against, given in
// the named request field, and returns it with a lower-case scheme and host.
// Deployed sites may be public and still use http, so unlike an endpoint one
// is accepted anywhere. The path stays as given, because Playwright resolves
// relative paths differently with a final slash.
func normalizeTestTarget(field, raw string) (string, error) {
	u, ok := parseRunnerURL(raw)
	if !ok {
		return "", &InvalidField{Code: InvalidTestTarget, Field: field, Reason: TestTargetRules}
	}
	return u.String(), nil
}

// parseEndpoint is parseRunnerURL for a server that runners send credentials
// to. They cross the network in clear text over http, so http must stay
// inside it.
func parseEndpoint(raw string) (*url.URL, bool) {
	u, ok := parseRunnerURL(raw)
	if !ok || u.Scheme == "http" && !internalHost(u.Hostname()) {
		return nil, false
	}
	return u, true
}

// parseRunnerURL parses the http or https URL of a server that runners call
// and lower-cases its scheme and host. It reports false for anything a runner
// must not call and for URLs with credentials, a query or a fragment.
//
// Private addresses are allowed because teams run servers inside their
// network. Loopback is not: a runner is a container, so it would reach
// itself. Neither are link-local, multicast and metadata addresses, which no
// such server uses. A name may still resolve to any of these, so this check
// does not replace limits on the runner's network.
func parseRunnerURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, false
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") || !validPort(u) || !callable(host) {
		return nil, false
	}
	u.Host = strings.ToLower(u.Host)
	return u, true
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
