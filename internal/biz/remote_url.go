package biz

import (
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// Schemes of the remotes a Tracked Repository may have.
const (
	schemeHTTPS = "https"
	schemeSSH   = "ssh"
	schemeFile  = "file"
)

var (
	errInvalidRemoteURL = &InvalidField{Code: InvalidRemoteURL, Field: "remoteUrl",
		Reason: "Expected https://host/path, ssh://user@host/path or user@host:path without a password"}
	errGitCredentialMismatch = &InvalidField{Code: GitCredentialMismatch, Field: "gitCredentialId",
		Reason: "An https remote takes an https_token for its host, and an SSH remote needs an ssh_key"}
	errUnknownGitCredential = &InvalidField{Code: UnknownGitCredential, Field: "gitCredentialId", Reason: "Unknown Git Credential"}

	remoteHost = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*|[0-9A-Fa-f:.]+)$`)
	remoteUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	// shortSSH is the user@host:path form that Git hosts display.
	shortSSH = regexp.MustCompile(`^([^@:/]+)@([^@:/]+):([^-:].*)$`)
)

// remoteURL is a checked remote.
type remoteURL struct {
	scheme string
	// host is the host[:port] of an https remote.
	host string
}

// parseRemote checks the URL of a remote. It accepts https:// and ssh://
// URLs and user@host:path, plus file:// with allowFile. A URL never carries a
// password, because it is stored and shown in clear.
func parseRemote(remote string, allowFile bool) (remoteURL, error) {
	if strings.ContainsFunc(remote, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\\' }) {
		return remoteURL{}, errInvalidRemoteURL
	}
	if m := shortSSH.FindStringSubmatch(remote); m != nil && !strings.Contains(remote, "://") {
		if !remoteUser.MatchString(m[1]) || !remoteHost.MatchString(m[2]) {
			return remoteURL{}, errInvalidRemoteURL
		}
		return remoteURL{scheme: schemeSSH}, nil
	}
	u, err := url.Parse(remote)
	if err != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || path.Clean("/"+u.Path) == "/" {
		return remoteURL{}, errInvalidRemoteURL
	}
	if u.Scheme == schemeFile && allowFile && u.Host == "" && u.User == nil {
		return remoteURL{scheme: schemeFile}, nil
	}
	if !remoteHost.MatchString(u.Hostname()) || !validPort(u) {
		return remoteURL{}, errInvalidRemoteURL
	}
	_, hasPassword := u.User.Password()
	switch {
	case u.Scheme == schemeHTTPS && u.User == nil:
		return remoteURL{scheme: schemeHTTPS, host: remoteHostPort(u)}, nil
	case u.Scheme == schemeSSH && !hasPassword && remoteUser.MatchString(u.User.Username()):
		return remoteURL{scheme: schemeSSH}, nil
	default:
		return remoteURL{}, errInvalidRemoteURL
	}
}

// remoteHostPort returns the host of an https URL in the one spelling used
// for comparing: lower case and without the default port.
func remoteHostPort(u *url.URL) string {
	return strings.ToLower(strings.TrimSuffix(u.Host, ":443"))
}

// checkCredential requires a credential that may be used for the remote. Only
// https and file remotes may go without one.
func checkCredential(remote remoteURL, credential *GitCredential) error {
	switch {
	case credential == nil && remote.scheme == schemeSSH:
		return errGitCredentialMismatch
	case credential == nil,
		remote.scheme == schemeHTTPS && credential.Kind == HTTPSToken && credential.Host == remote.host,
		remote.scheme == schemeSSH && credential.Kind == SSHKey:
		return nil
	default:
		return errGitCredentialMismatch
	}
}
