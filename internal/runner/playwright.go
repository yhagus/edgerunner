package runner

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"strconv"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

// Playwright implements biz.Runner.
func (r *runner) Playwright(ctx context.Context, run biz.PlaywrightRun, event func(biz.PlaywrightEvent)) (biz.PlaywrightResult, error) {
	if run.Timeout <= 0 {
		return biz.PlaywrightResult{}, errors.New("a Playwright run needs a timeout")
	}
	progress := &playwrightProgress{event: event}
	var messenger messenger
	if run.Mode == biz.PlaywrightExploratory {
		messenger = newExplorer(run.Explorations)
	}
	stdout, stderr := &lines{line: progress.log(false)}, &lines{line: progress.log(true)}
	var files []file
	if state := run.AuthState.Reveal(); state != "" {
		files = []file{{path: protocol.AuthStateFile, data: []byte(state)}}
	}
	end, err := r.run(ctx, program{
		files:     files,
		start:     &protocol.Start{Program: protocol.Program_PROGRAM_PLAYWRIGHT, Args: playwrightArgs(run), Env: playwrightEnvironment(run)},
		timeout:   run.Timeout,
		progress:  progress.line,
		messenger: messenger,
		output: func(data []byte, isStderr bool) {
			if isStderr {
				stderr.write(data)
				return
			}
			stdout.write(data)
		},
	})
	stdout.end()
	stderr.end()
	return progress.finish(end), err
}

func playwrightArgs(run biz.PlaywrightRun) []string {
	args := []string{"test", "--retries=" + strconv.Itoa(max(run.Retries, 0))}
	if run.Grep != "" {
		args = append(args, "--grep="+run.Grep) // One argument, so that it cannot be an option.
	}
	for _, name := range run.Files {
		// Playwright takes a regular expression to find in the absolute path.
		// The path starts with a slash, so it cannot be an option. After "--",
		// Playwright would ignore it and run every test.
		args = append(args, regexp.QuoteMeta(protocol.AssetsDir+"/"+name)+"$")
	}
	return args
}

// playwrightEnvironment returns the whole environment of Playwright. The
// Environment Secrets are in here and nowhere else.
func playwrightEnvironment(run biz.PlaywrightRun) map[string]string {
	env := reveal(run.Secrets)
	maps.Copy(env, map[string]string{
		"PATH": protocol.SearchPath, "HOME": protocol.RunDir, "TMPDIR": "/tmp", "LANG": "C.UTF-8", "CI": "1",
		protocol.VariableMode:       string(run.Mode),
		protocol.VariableWebBaseURL: run.WebBaseURL, protocol.VariableAPIBaseURL: run.APIBaseURL,
	})
	if run.Mode.HasScreen() {
		env[protocol.VariableSlowMotion] = strconv.FormatInt(run.SlowMotion.Milliseconds(), 10)
	}
	if run.AuthState.Reveal() != "" {
		env[protocol.VariableAuthState] = protocol.RunDir + "/" + protocol.AuthStateFile
	}
	setCapture(env, protocol.VariableTrace, run.Capture.Trace, "retain-on-failure")
	setCapture(env, protocol.VariableVideo, run.Capture.Video, "retain-on-failure")
	setCapture(env, protocol.VariableScreenshot, run.Capture.Screenshots, "only-on-failure")
	return env
}

// setCapture sets variable to what Playwright calls mode. onFailure is its name
// for biz.CaptureOnFailure.
func setCapture(env map[string]string, variable string, mode biz.CaptureMode, onFailure string) {
	switch mode {
	case biz.CaptureOn:
		env[variable] = "on"
	case biz.CaptureOff:
		env[variable] = "off"
	case biz.CaptureOnFailure:
		env[variable] = onFailure
	}
}

// playwrightProgress turns what the reporter sends into events and a result.
// Test code runs next to the reporter, so both are untrusted.
type playwrightProgress struct {
	event  func(biz.PlaywrightEvent)
	result biz.PlaywrightResult
}

// log returns a function that reports lines of one output stream.
func (p *playwrightProgress) log(stderr bool) func([]byte) {
	return func(line []byte) {
		text, _ := clean(string(line), maxEventText)
		p.event(biz.RunLog{Text: text, Stderr: stderr})
	}
}

func (p *playwrightProgress) line(data []byte) {
	var progress protocol.Progress
	if json.Unmarshal(data, &progress) != nil {
		p.result.Unreadable++
		return
	}
	test := biz.PlaywrightTest{ID: name(progress.ID), Line: max(progress.Line, 0), Attempt: max(progress.Attempt, 0)}
	test.Title, _ = clean(progress.Title, maxEventInput)
	test.File, _ = clean(progress.File, maxEventInput)
	switch progress.Kind {
	case protocol.ProgressBegin:
		p.event(biz.TestsFound{Total: max(progress.Total, 0)})
	case protocol.ProgressTest:
		p.event(biz.TestStarted{Test: test})
	case protocol.ProgressTestEnd:
		status := biz.TestStatus(progress.Status)
		counter := map[biz.TestStatus]*int{biz.TestPassed: &p.result.Passed, biz.TestFailed: &p.result.Failed,
			biz.TestSkipped: &p.result.Skipped, biz.TestFlaky: &p.result.Flaky}[status]
		if counter == nil {
			p.result.Unreadable++
			return
		}
		if progress.Final {
			*counter++
		}
		message, _ := clean(progress.Error, maxEventText)
		p.event(biz.TestFinished{Test: test, Status: status, Error: message, Final: progress.Final,
			Duration: time.Duration(count(progress.DurationMS)) * time.Millisecond})
	}
}

func (p *playwrightProgress) finish(end ending) biz.PlaywrightResult {
	result := p.result
	result.ExitCode, result.Duration = end.exitCode, end.took
	switch {
	case end.exitCode == 0:
		result.Outcome = biz.RunCompleted
	case end.interrupted != "":
		result.Outcome = end.interrupted
	default:
		result.Outcome = biz.RunFailed
	}
	return result
}
