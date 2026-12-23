package biz

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxAssetPathBytes = 512
	maxAssetNameBytes = 255
)

// assetOutputFolders are the folders at the top of the QA Assets that
// Playwright writes results to.
var assetOutputFolders = []string{"test-results", "playwright-report", "blob-report"}

// CheckAssetPath returns an *InvalidField when path cannot name a QA Asset
// file. A valid path is relative, uses slashes and stays below the root of
// the QA Assets. It is safe to join to a directory on any system.
func CheckAssetPath(path string) error {
	reject := func(reason string) error {
		return &InvalidField{Code: InvalidAssetPath, Field: "path", Reason: reason}
	}
	if path == "" || len(path) > maxAssetPathBytes {
		return reject(fmt.Sprintf("Must have between 1 and %d bytes", maxAssetPathBytes))
	}
	if !utf8.ValidString(path) || strings.ContainsFunc(path, func(r rune) bool { return r == '\\' || !unicode.IsPrint(r) }) {
		return reject("Must not contain backslashes or invisible characters")
	}
	for name := range strings.SplitSeq(path, "/") {
		switch {
		case name == "" || name == "." || name == "..":
			return reject("Must be a relative path without empty, . or .. parts")
		case len(name) > maxAssetNameBytes:
			return reject(fmt.Sprintf("Each part must have at most %d bytes", maxAssetNameBytes))
		}
	}
	if AssetPathIgnored(path) {
		return reject("Must not be in .git, node_modules or a folder for test results")
	}
	return nil
}

// AssetPathIgnored reports whether path is in a folder that is never part of
// the QA Assets: Git's own, installed packages and test results.
func AssetPathIgnored(path string) bool {
	names := strings.Split(path, "/")
	return slices.Contains(assetOutputFolders, names[0]) || slices.ContainsFunc(names, func(name string) bool {
		// Some file systems ignore case and trailing dots and spaces, and
		// Windows has the short name git~1.
		name = strings.ToLower(strings.TrimRight(name, ". "))
		return name == ".git" || name == "git~1" || name == "node_modules"
	})
}
