package biz

import (
	"context"
	"regexp"
	"sort"
	"strings"
)

// PublicationTextIssue identifies a section without returning the matched text.
// Blocked issues must be corrected; other issues require explicit review.
type PublicationTextIssue struct {
	Section string
	Blocked bool
}

var publicationCredentials = regexp.MustCompile(`(?i)\b(authorization|proxy-authorization|cookie|set-cookie|token|api[_-]?key|session(?:[_-]?id)?)\s*[:=]\s*\S+|\bbearer\s+\S+`)
var publicationToken = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|sk-[A-Za-z0-9_-]{20,}|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+)\b`)
var publicationURL = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"']+`)
var publicationPhone = regexp.MustCompile(`\b(?:\+?[0-9][0-9 ()-]{6,}[0-9])\b`)
var publicationEmail = regexp.MustCompile(`(?i)\b[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}\b`)

// CheckPublicationText checks only the caller's allowlisted recipient fields.
// URLs are blocked conservatively because their internal status cannot be
// established safely from text alone. Known secrets are checked at any length.
func CheckPublicationText(fields map[string]string, secrets []string) []PublicationTextIssue {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	var issues []PublicationTextIssue
	for _, name := range names {
		value := fields[name]
		blocked := publicationCredentials.MatchString(value) || publicationToken.MatchString(value) || publicationURL.MatchString(value)
		for _, secret := range secrets {
			if secret != "" && strings.Contains(value, secret) {
				blocked = true
				break
			}
		}
		if blocked || publicationEmail.MatchString(value) || publicationPhone.MatchString(value) {
			issues = append(issues, PublicationTextIssue{Section: name, Blocked: blocked})
		}
	}
	return issues
}

// PublicationTextChecker loads current project secrets before checking the
// complete recipient text allowlist. Publication and republication must call
// Check again immediately before committing a snapshot.
type PublicationTextChecker struct {
	Environments TargetEnvironmentRepo
	Secrets      EnvironmentSecretUsecase
}

func (c PublicationTextChecker) Check(ctx context.Context, projectID string, draft PublicationDraft) ([]PublicationTextIssue, error) {
	return c.CheckFields(ctx, projectID, draft.PublicationFields())
}

// CheckFields checks a source-specific allowlist against current project secrets.
func (c PublicationTextChecker) CheckFields(ctx context.Context, projectID string, fields map[string]string) ([]PublicationTextIssue, error) {
	environments, err := c.Environments.TargetEnvironments(ctx, projectID, "")
	if err != nil {
		return nil, err
	}
	var values []string
	for _, environment := range environments {
		secrets, err := c.Secrets.ForPlaywright(ctx, projectID, environment.ID)
		if err != nil {
			return nil, err
		}
		for _, secret := range secrets {
			values = append(values, secret.Reveal())
		}
	}
	return CheckPublicationText(fields, values), nil
}
