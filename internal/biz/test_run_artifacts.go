package biz

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"

	"edgerunner/internal/redact"
)

// What Playwright leaves in the artifacts directory of a Workspace. The
// configuration of Playwright in the runner image writes to these paths.
const (
	// reportDir is the output folder of the HTML reporter.
	reportDir = "report"
	// reportViewer is the trace viewer that comes with a report. It cannot
	// work in the sandbox that reports are shown in.
	reportViewer = reportDir + "/trace/"
	// lastRun is what Playwright notes for its option --last-failed.
	lastRun = "test-results/.last-run.json"
	// jsonReport is the output file of the JSON reporter.
	jsonReport = "report.json"
	// runLog is the name under which the output of the run is stored.
	runLog = "run.log"
)

const (
	// maxOutputEntries is how many files and folders of a run are looked at.
	maxOutputEntries = 100_000
	// maxOmittedNamed is how many omitted files are listed by name.
	maxOmittedNamed = 50
	// maxStorageFailures is after how many failures in a row the storage
	// counts as down.
	maxStorageFailures = 3
)

// ArtifactLimits bounds what one Test Run stores, beside its log.
type ArtifactLimits struct {
	Files int
	Bytes int64
}

// OmittedArtifacts are the files of a run that were not stored.
type OmittedArtifacts struct {
	Count int
	// Named are the first of them.
	Named []OmittedArtifact
}

// OmittedArtifact is one of them.
type OmittedArtifact struct {
	Name   string         `json:"name"`
	Size   int64          `json:"size"`
	Reason OmissionReason `json:"reason"`
}

// OmissionReason says why a file was not stored.
type OmissionReason string

// The reasons.
const (
	OmittedOverLimit OmissionReason = "limit_reached"
	// OmittedNotRedactable means that secrets could not be removed from it.
	OmittedNotRedactable OmissionReason = "not_redactable"
	// OmittedSessionUnknown means that it may have the session of a person who
	// had control of the browser, which could not be read to hide it.
	OmittedSessionUnknown OmissionReason = "session_unknown"
	// OmittedUnsupported is a link, a device or a name that no URL can carry.
	OmittedUnsupported    OmissionReason = "unsupported"
	OmittedStorageFailed  OmissionReason = "storage_failed"
	OmittedWorkerStopping OmissionReason = "interrupted"
)

// testRunOwner names a run as the owner of artifacts.
func testRunOwner(id string) ArtifactOwner { return ArtifactOwner{Type: TestRunArtifacts, ID: id} }

// TestRunArtifacts is the owner type of the artifacts of a Test Run.
const TestRunArtifacts = "test_run"

// outputFile is a file that a run left.
type outputFile struct {
	name string
	size int64
	kind ArtifactKind
}

// artifactOrder is the order in which kinds are stored: what explains a
// failure best comes first when a limit is near.
var artifactOrder = []ArtifactKind{ArtifactReport, ArtifactLog, ArtifactScreenshot, ArtifactTrace, ArtifactVideo, ArtifactAttachment}

func outputKind(name string) ArtifactKind {
	switch strings.ToLower(path.Ext(name)) {
	case ".zip":
		if strings.HasPrefix(path.Base(name), "trace") {
			return ArtifactTrace
		}
	case ".webm", ".mp4":
		return ArtifactVideo
	case ".png", ".jpg", ".jpeg", ".webp":
		return ArtifactScreenshot
	case ".log", ".txt", ".md":
		return ArtifactLog
	}
	if name == jsonReport {
		return ArtifactReport
	}
	return ArtifactAttachment
}

// artifactSaver moves the files of one run into the ArtifactStore.
type artifactSaver struct {
	store  *ArtifactStore
	owner  ArtifactOwner
	hide   *redact.Redactor
	logger *slog.Logger
	// root is the directory that tests wrote to. Its content is untrusted.
	root *os.Root

	left ArtifactLimits
	// picturesOnly is set when the other files may have an unknown session.
	picturesOnly bool

	failures int
	omitted  OmittedArtifacts
}

// saveArtifacts stores the files that a run left, its log and what an agent did
// in it, without secrets. It returns what it had to leave out. When the session
// of a person is unknown, that is all but screenshots and videos.
func (w TestRunWorker) saveArtifacts(ctx context.Context, lease Lease, run TestRun, workspace Workspace, hide *redact.Redactor, progress *testRunProgress, how execution) OmittedArtifacts {
	saveCtx, cancel := context.WithTimeout(lease.Held(), saveTimeout)
	defer cancel()
	defer context.AfterFunc(ctx, cancel)()
	if err := w.Events.Publish(saveCtx, testRunKey(run.ID), eventArtifactsSaving, struct{}{}); err != nil {
		progress.logger.WarnContext(ctx, "progress of a test run not published", "error", err)
	}
	s := artifactSaver{store: w.Artifacts, owner: testRunOwner(run.ID), hide: hide, logger: progress.logger, left: w.Limits, picturesOnly: how.control.forgot()}
	s.text(saveCtx, ArtifactLog, runLog, progress.log.String()) // It has no secrets any more.
	s.text(saveCtx, ArtifactAgentLog, agentLogName, how.agentLog.text(hide))
	root, err := os.OpenRoot(workspace.ArtifactsDir)
	if err != nil {
		progress.logger.ErrorContext(ctx, "output of a test run not readable", "error", err)
		return s.omitted
	}
	defer root.Close()
	s.root = root
	files, err := s.list(saveCtx)
	if err != nil {
		progress.logger.ErrorContext(ctx, "output of a test run not listed", "error", err)
	}
	s.save(saveCtx, files)
	return s.omitted
}

// text stores a text that the platform wrote, unless it is empty.
func (s *artifactSaver) text(ctx context.Context, kind ArtifactKind, name, content string) {
	file := outputFile{name: name, size: int64(len(content)), kind: kind}
	switch {
	case content == "":
	case s.picturesOnly:
		s.omit(OmittedSessionUnknown, file)
	default:
		_, err := s.store.Put(ctx, NewArtifact{Kind: kind, Name: name, Owner: s.owner}, strings.NewReader(content))
		s.result(ctx, err, file)
	}
}

// list returns the files to store, and notes the other ones as omitted.
func (s *artifactSaver) list(ctx context.Context) ([]outputFile, error) {
	var files []outputFile
	entries := 0
	err := fs.WalkDir(s.root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if entries++; entries > maxOutputEntries {
			s.omit(OmittedOverLimit, outputFile{name: name})
			return fs.SkipAll
		}
		if err != nil {
			s.omit(OmittedUnsupported, outputFile{name: name}) // For example a folder without permission to list it.
			return nil
		}
		if entry.IsDir() || strings.HasPrefix(name, reportViewer) || name == lastRun {
			return nil
		}
		file := outputFile{name: name, kind: outputKind(name)}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || !validArtifactName(s.hide.String(name)) {
			s.omit(OmittedUnsupported, file)
			return nil
		}
		file.size = info.Size()
		picture := (file.kind == ArtifactScreenshot || file.kind == ArtifactVideo) && !strings.HasPrefix(name, reportDir+"/")
		if s.picturesOnly && !picture {
			s.omit(OmittedSessionUnknown, file)
			return nil
		}
		files = append(files, file)
		return nil
	})
	return files, err
}

func (s *artifactSaver) save(ctx context.Context, files []outputFile) {
	var report, others []outputFile
	page := slices.ContainsFunc(files, func(f outputFile) bool { return f.name == reportDir+"/"+reportPage })
	for _, file := range files {
		if page && strings.HasPrefix(file.name, reportDir+"/") {
			report = append(report, file)
		} else {
			others = append(others, file)
		}
	}
	slices.SortStableFunc(others, func(a, b outputFile) int {
		return cmp.Or(cmp.Compare(slices.Index(artifactOrder, a.kind), slices.Index(artifactOrder, b.kind)), cmp.Compare(a.name, b.name))
	})
	// The JSON report sorts first; the HTML report follows it.
	for len(others) > 0 && others[0].kind == ArtifactReport {
		s.file(ctx, others[0])
		others = others[1:]
	}
	if page {
		s.report(ctx, report)
	}
	for _, file := range others {
		s.file(ctx, file)
	}
}

// file stores one file.
func (s *artifactSaver) file(ctx context.Context, file outputFile) {
	if !s.admit(ctx, file) {
		return
	}
	content, err := s.open(file)
	if err == nil {
		_, err = s.store.Put(ctx, NewArtifact{Kind: file.kind, Name: s.hide.String(file.name), Owner: s.owner}, content)
		err = errors.Join(err, content.Close())
	}
	s.result(ctx, err, file)
}

// report stores the HTML report as one artifact. When it is too large, its
// largest attachments are left out: the page has the results.
func (s *artifactSaver) report(ctx context.Context, files []outputFile) {
	slices.SortStableFunc(files, func(a, b outputFile) int {
		isPage := func(f outputFile) int {
			if f.name == reportDir+"/"+reportPage {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(isPage(a), isPage(b)), cmp.Compare(a.size, b.size), cmp.Compare(a.name, b.name))
	})
	var stored []ReportFile
	var admitted []outputFile
	names := map[string]bool{}
	for i, file := range files {
		if !s.admit(ctx, file) {
			if i == 0 {
				s.omit(OmittedOverLimit, files[1:]...)
				return
			}
			continue
		}
		name := s.hide.String(strings.TrimPrefix(file.name, reportDir+"/"))
		// One file that cannot be redacted must not cost the whole report.
		if err := s.check(ctx, file); err != nil || names[name] {
			s.result(ctx, cmp.Or(err, redact.ErrUnreadable), file)
			if i == 0 {
				s.omit(OmittedNotRedactable, files[1:]...)
				return
			}
			continue
		}
		names[name] = true
		admitted = append(admitted, file)
		stored = append(stored, ReportFile{Name: name, Open: func() (io.ReadCloser, error) { return s.open(file) }})
	}
	_, err := s.store.PutReportFiles(ctx, NewArtifact{Kind: ArtifactReport, Owner: s.owner}, stored)
	s.result(ctx, err, admitted...)
}

// admit counts file towards the limits. It returns false, and notes the file
// as omitted, when there is no room or nothing can be stored any more.
func (s *artifactSaver) admit(ctx context.Context, file outputFile) bool {
	switch {
	case ctx.Err() != nil:
		s.omit(OmittedWorkerStopping, file)
	case s.failures >= maxStorageFailures:
		s.omit(OmittedStorageFailed, file)
	case s.left.Files < 1 || s.left.Bytes < file.size:
		s.omit(OmittedOverLimit, file)
	default:
		s.left.Files--
		s.left.Bytes -= file.size
		return true
	}
	return false
}

// result notes the outcome of storing files together.
func (s *artifactSaver) result(ctx context.Context, err error, files ...outputFile) {
	switch {
	case err == nil:
		s.failures = 0
	case errors.Is(err, redact.ErrTooLarge), errors.Is(err, redact.ErrUnreadable):
		s.omit(OmittedNotRedactable, files...)
	case ctx.Err() != nil:
		s.omit(OmittedWorkerStopping, files...)
	default:
		s.failures++
		s.logger.ErrorContext(ctx, "test artifact not stored", "error", s.hide.String(err.Error()))
		s.omit(OmittedStorageFailed, files...)
	}
}

func (s *artifactSaver) omit(reason OmissionReason, files ...outputFile) {
	s.omitted.Count += len(files)
	for _, file := range files {
		if len(s.omitted.Named) == maxOmittedNamed {
			return
		}
		name := strings.ToValidUTF8(strings.ReplaceAll(s.hide.String(file.name), "\x00", ""), "\uFFFD")
		s.omitted.Named = append(s.omitted.Named, OmittedArtifact{Name: shorten(name, maxArtifactName), Size: file.size, Reason: reason})
	}
}

// open returns the content of file without secrets. No more of it is read
// than was counted, even if something still writes to it.
func (s *artifactSaver) open(file outputFile) (io.ReadCloser, error) {
	source, err := s.root.Open(file.name)
	if err != nil {
		return nil, err
	}
	return &redactedFile{ReadCloser: s.hide.File(source, file.size), source: source}, nil
}

// check reads file to its end to learn whether it can be redacted.
func (s *artifactSaver) check(ctx context.Context, file outputFile) error {
	content, err := s.open(file)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, readerFunc(func(p []byte) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		return content.Read(p)
	}))
	return errors.Join(err, content.Close())
}

type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// redactedFile closes the file behind it as well.
type redactedFile struct {
	io.ReadCloser
	source *os.File
}

func (f *redactedFile) Close() error {
	return errors.Join(f.ReadCloser.Close(), f.source.Close())
}
