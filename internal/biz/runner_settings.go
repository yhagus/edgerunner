package biz

import (
	"context"
	"time"
)

// The highest values of RunnerSettings. The configuration, the API and the
// database refuse more.
const (
	MaxRunners = 100
	// MaxRunnerTimeout bounds each timeout. A Workspace counts as abandoned
	// only after the longest run that this allows, so raising it keeps what a
	// crash left for longer.
	MaxRunnerTimeout   = 8 * time.Hour
	MaxPromptTurns     = 1000
	MaxPromptBudgetUSD = 10_000
)

// RunnerSettings are the guardrails of all runners together and of each run.
type RunnerSettings struct {
	// MaxConcurrent is the ceiling of LimitedRunners.
	MaxConcurrent int
	// TurnTimeout is the longest that Claude Code may work on a turn, and
	// RunTimeout the longest that Playwright may work on a Test Run.
	TurnTimeout, RunTimeout time.Duration
	// IdleTimeout closes the browser of an exploratory run that nobody has used
	// for this long. Other runners are never idle.
	IdleTimeout time.Duration
	// MaxPromptTurns bounds the calls to the model for one prompt, and
	// MaxPromptBudgetUSD their estimated cost; 0 sets no budget.
	MaxPromptTurns     int
	MaxPromptBudgetUSD float64
	// UpdatedAt is nil while the values are those of the configuration.
	UpdatedAt *time.Time
}

// RunnerSettingsPatch lists the changes to RunnerSettings; nil fields stay as
// they are.
type RunnerSettingsPatch struct {
	MaxConcurrent, MaxPromptTurns        *int
	TurnTimeout, RunTimeout, IdleTimeout *time.Duration
	MaxPromptBudgetUSD                   *float64
}

// RunnerSettingsRepo stores the settings that an administrator chose.
type RunnerSettingsRepo interface {
	// RunnerSettings returns the stored settings, or defaults before the first
	// update.
	RunnerSettings(ctx context.Context, defaults RunnerSettings) (RunnerSettings, error)
	// UpdateRunnerSettings applies patch to what RunnerSettings returns and
	// stores all of it.
	UpdateRunnerSettings(ctx context.Context, defaults RunnerSettings, patch RunnerSettingsPatch, now time.Time) (RunnerSettings, error)
}

// RunnerSettingsUsecase reads and changes the RunnerSettings. Every process
// reads them for each run, so a change needs no restart.
type RunnerSettingsUsecase struct {
	Repo RunnerSettingsRepo
	// Defaults are the settings of the configuration. They apply until an
	// administrator changes one, which stores them all.
	Defaults RunnerSettings
	Audit    *Auditor
}

// Current returns the settings for a run that starts now.
func (uc RunnerSettingsUsecase) Current(ctx context.Context) (RunnerSettings, error) {
	return uc.Repo.RunnerSettings(ctx, uc.Defaults)
}

// Update applies patch. Runs that have a runner go on with the settings they
// started with.
func (uc RunnerSettingsUsecase) Update(ctx context.Context, patch RunnerSettingsPatch) (_ RunnerSettings, err error) {
	event := AuditEvent{Action: AuditRunnerSettingsUpdate, TargetType: TargetRunnerSettings, Details: patch.details()}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.UpdateRunnerSettings(ctx, uc.Defaults, patch, time.Now().UTC())
}

// details names the new values for the audit log.
func (p RunnerSettingsPatch) details() map[string]any {
	details := map[string]any{}
	if p.MaxConcurrent != nil {
		details["max_concurrent"] = *p.MaxConcurrent
	}
	if p.MaxPromptTurns != nil {
		details["max_prompt_turns"] = *p.MaxPromptTurns
	}
	if p.MaxPromptBudgetUSD != nil {
		details["max_prompt_budget_usd"] = *p.MaxPromptBudgetUSD
	}
	for name, timeout := range map[string]*time.Duration{"turn_timeout": p.TurnTimeout, "run_timeout": p.RunTimeout, "idle_timeout": p.IdleTimeout} {
		if timeout != nil {
			details[name] = timeout.String()
		}
	}
	return details
}
