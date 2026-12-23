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
	remoteHost = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*|[0-9A-Fa-f:.]+)$`)
	remoteUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	// shortSSH is the user@host:path form that Git hosts display.
	shortSSH = regexp.MustCompile(`^([^@:/]+)@([^@:/]+):([^-:].*)$`)
)

// remoteScheme checks the URL of a remote and returns its scheme. It accepts
// https:// and ssh:// URLs and user@host:path, plus file:// with allowFile.
// A URL never carries a password, because it is stored and shown in clear.
func remoteScheme(remote string, allowFile bool) (string, error) {
	if strings.ContainsFunc(remote, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\\' }) {
		return "", InvalidRemoteURL
	}
	if m := shortSSH.FindStringSubmatch(remote); m != nil && !strings.Contains(remote, "://") {
		if !remoteUser.MatchString(m[1]) || !remoteHost.MatchString(m[2]) {
			return "", InvalidRemoteURL
		}
		return schemeSSH, nil
	}
	u, err := url.Parse(remote)
	if err != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || path.Clean("/"+u.Path) == "/" {
		return "", InvalidRemoteURL
	}
	if u.Scheme == schemeFile && allowFile && u.Host == "" && u.User == nil {
		return schemeFile, nil
	}
	if !remoteHost.MatchString(u.Hostname()) {
		return "", InvalidRemoteURL
	}
	switch u.Scheme {
	case schemeHTTPS:
		if u.User != nil {
			return "", InvalidRemoteURL
		}
	case schemeSSH:
		if _, hasPassword := u.User.Password(); hasPassword || !remoteUser.MatchString(u.User.Username()) {
			return "", InvalidRemoteURL
		}
	default:
		return "", InvalidRemoteURL
	}
	return u.Scheme, nil
}

// checkCredentialKind requires a credential the scheme can use. Only https
// and file remotes may go without one.
func checkCredentialKind(scheme string, credential *GitCredential) error {
	switch {
	case credential == nil && scheme == schemeSSH:
		return GitCredentialMismatch
	case credential == nil,
		scheme == schemeHTTPS && credential.Kind == HTTPSToken,
		scheme == schemeSSH && credential.Kind == SSHKey:
		return nil
	default:
		return GitCredentialMismatch
	}
}
