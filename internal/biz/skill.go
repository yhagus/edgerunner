package biz

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// maxSkills is how many Skills one user can have. The agent reads the
// description of each in every turn.
const maxSkills = 50

// Skill is a user's own instruction set for one kind of task.
type Skill struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	// Name is a safe folder name: lower-case letters, digits and hyphens.
	Name string
	// Content is the text of SKILL.md. Its frontmatter holds only
	// skillFields.
	Content string
	Enabled bool
}

// SkillPatch lists the changes to a Skill; nil keeps a value.
type SkillPatch struct {
	Name, Content *string
	Enabled       *bool
}

// Skill returns the user's Skill with the given ID, or NotFound.
func (uc AgentProfileUsecase) Skill(ctx context.Context, userID, id string) (Skill, error) {
	profile, err := uc.Repo.AgentProfile(ctx, userID)
	if err != nil {
		return Skill{}, err
	}
	return profile.skill(id)
}

// CreateSkill adds s, whose ID and times it sets, to the user's profile. It
// returns SkillNameTaken, AgentProfileLimitReached or an InvalidField.
func (uc AgentProfileUsecase) CreateSkill(ctx context.Context, userID string, s Skill) (saved Skill, err error) {
	event := AuditEvent{Action: AuditSkillCreate, TargetType: TargetSkill, Details: map[string]any{"name": s.Name}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	id, err := uuid.NewV7()
	if err != nil {
		return Skill{}, err
	}
	s.ID, event.TargetID = id.String(), id.String()
	err = uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		if len(p.Skills) >= maxSkills {
			return AgentProfileLimitReached
		}
		saved, err = p.saveSkill(w, s)
		return err
	})
	return saved, err
}

// UpdateSkill applies patch to the user's Skill. Besides the failures of
// CreateSkill it returns NotFound.
func (uc AgentProfileUsecase) UpdateSkill(ctx context.Context, userID, id string, patch SkillPatch) (saved Skill, err error) {
	event := AuditEvent{Action: AuditSkillUpdate, TargetType: TargetSkill, TargetID: id, Details: map[string]any{
		"changed": setFields(patchField{"name", patch.Name != nil}, patchField{"content", patch.Content != nil}, patchField{"enabled", patch.Enabled != nil})}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	err = uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		s, err := p.skill(id)
		if err != nil {
			return err
		}
		if patch.Name != nil {
			s.Name = *patch.Name
		}
		if patch.Content != nil {
			s.Content = *patch.Content
		}
		if patch.Enabled != nil {
			s.Enabled = *patch.Enabled
		}
		saved, err = p.saveSkill(w, s)
		return err
	})
	return saved, err
}

// DeleteSkill removes the user's Skill, or returns NotFound.
func (uc AgentProfileUsecase) DeleteSkill(ctx context.Context, userID, id string) (err error) {
	defer func() {
		uc.Audit.Result(ctx, AuditEvent{Action: AuditSkillDelete, TargetType: TargetSkill, TargetID: id}, err)
	}()
	return uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		if _, err := p.skill(id); err != nil {
			return err
		}
		return w.DeleteSkill(id)
	})
}

func (p AgentProfile) skill(id string) (Skill, error) {
	i := slices.IndexFunc(p.Skills, func(s Skill) bool { return s.ID == id })
	if i < 0 {
		return Skill{}, NotFound
	}
	return p.Skills[i], nil
}

// saveSkill validates s against the rest of the profile and saves it.
func (p AgentProfile) saveSkill(w AgentProfileWriter, s Skill) (Skill, error) {
	if slices.ContainsFunc(p.Skills, func(other Skill) bool { return other.Name == s.Name && other.ID != s.ID }) {
		return Skill{}, SkillNameTaken
	}
	s.Content = normalizeText(s.Content)
	if err := checkSkillContent(s.Name, s.Content); err != nil {
		return Skill{}, err
	}
	return w.SaveSkill(s)
}

// skillFields are the frontmatter fields a user may set. They describe the
// Skill or narrow what it does. Every other field is refused rather than
// removed, so that a Skill never silently does something else than its author
// wrote. The known ones are refused because they give the agent more than the
// platform allows: hooks and shell run commands, allowed-tools lifts limits
// on tools, model leaves the models of the Auth Profile, and context, agent
// and background start subagents.
var skillFields = []string{
	"name", "description", "when_to_use", "argument-hint", "arguments",
	"disable-model-invocation", "user-invocable", "disallowed-tools", "effort", "paths",
	"metadata", "license", "compatibility",
}

const frontmatterMarker = "---"

// checkSkillContent validates the frontmatter of a SKILL.md. Claude Code
// reads it with another parser, so anything two parsers may split or read
// differently is refused.
func checkSkillContent(name, content string) error {
	invalid := func(reason string) error {
		return &InvalidField{Code: InvalidSkillContent, Field: "content", Reason: reason}
	}
	if !strings.HasPrefix(strings.TrimSpace(content), frontmatterMarker) {
		return nil // No frontmatter.
	}
	frontmatter, ok := cutFrontmatter(content)
	if !ok {
		return invalid("The frontmatter must start on the first line with ---, end with a line of its own --- and not contain --- in between")
	}
	fields, err := parseFields(frontmatter)
	if err != nil {
		return invalid("The frontmatter must be a list of YAML fields")
	}
	var refused []string
	for field, value := range fields {
		if !slices.Contains(skillFields, field) {
			refused = append(refused, field)
		}
		if field == "name" && value != name {
			return invalid("The name in the frontmatter must be the name of the Skill")
		}
	}
	if len(refused) > 0 {
		slices.Sort(refused)
		return invalid("These frontmatter fields are not allowed: " + strings.Join(refused, ", "))
	}
	return nil
}

// HardenedContent returns the Skill's text for SKILL.md with nothing but
// skillFields in its frontmatter. Saving a Skill already refuses other
// fields; this also covers one that was saved under older rules or changed in
// the database.
func (s ResolvedSkill) HardenedContent() string {
	content := normalizeText(s.Content)
	if checkSkillContent(s.Name, content) == nil {
		return content
	}
	// An empty frontmatter of our own turns the refused one into text.
	return frontmatterMarker + "\n" + frontmatterMarker + "\n\n" + content
}

// cutFrontmatter returns the lines between the frontmatter markers of
// content, which must be normalized text.
func cutFrontmatter(content string) (string, bool) {
	first, rest, _ := strings.Cut(content, "\n")
	if strings.TrimRight(first, " \t") != frontmatterMarker {
		return "", false
	}
	var frontmatter strings.Builder
	for line := range strings.Lines(rest) {
		if strings.TrimRight(line, " \t\n") == frontmatterMarker {
			return frontmatter.String(), true
		}
		// YAML 1.1 and 1.2 disagree on whether the Unicode characters end a
		// line.
		if strings.Contains(line, frontmatterMarker) || strings.ContainsAny(line, "\u0085\u2028\u2029") {
			return "", false
		}
		frontmatter.WriteString(line)
	}
	return "", false
}

// parseFields returns the top-level fields of the YAML document text, with
// an empty value for those that are not scalars.
func parseFields(text string) (map[string]string, error) {
	decoder := yaml.NewDecoder(strings.NewReader(text))
	var document, second yaml.Node
	switch err := decoder.Decode(&document); {
	case errors.Is(err, io.EOF):
		return nil, nil // Nothing but blank lines and comments.
	case err != nil:
		return nil, err
	}
	if !errors.Is(decoder.Decode(&second), io.EOF) {
		return nil, errors.New("more than one YAML document")
	}
	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("not a YAML mapping")
	}
	fields := map[string]string{}
	for i := 0; i < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Kind != yaml.ScalarNode {
			return nil, errors.New("a field name is not a scalar")
		}
		if _, repeated := fields[key.Value]; repeated {
			return nil, errors.New("a field is repeated")
		}
		fields[key.Value] = root.Content[i+1].Value
	}
	return fields, nil
}

// normalizeText gives text plain line feeds and removes a byte order mark.
func normalizeText(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
}
