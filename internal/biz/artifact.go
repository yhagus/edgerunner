package biz

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ArtifactKind says what a stored file is.
type ArtifactKind string

const (
	ArtifactReport     ArtifactKind = "report" // HTML or JSON
	ArtifactTrace      ArtifactKind = "trace"
	ArtifactVideo      ArtifactKind = "video"
	ArtifactScreenshot ArtifactKind = "screenshot"
	ArtifactLog        ArtifactKind = "log"
	// ArtifactAgentLog is the readable transcript of the agent in an exploratory
	// run. It belongs to the Chat Thread of the run: see CheckReader.
	ArtifactAgentLog ArtifactKind = "agent_log"
	// ArtifactAttachment is any other file that a test left.
	ArtifactAttachment ArtifactKind = "attachment"
	// ArtifactThreadTranscript is the raw transcript a Chat Thread resumes
	// from. It is platform state, not a Test Artifact.
	ArtifactThreadTranscript ArtifactKind = "thread_transcript"
)

// testArtifactKinds are what a Test Run stores. test_runs:read lets a user view
// and download it, except for the private kinds.
var testArtifactKinds = map[ArtifactKind]bool{
	ArtifactReport: true, ArtifactTrace: true, ArtifactVideo: true,
	ArtifactScreenshot: true, ArtifactLog: true, ArtifactAgentLog: true, ArtifactAttachment: true,
}

// PrivateArtifactKinds returns the kinds of Test Artifacts that belong to the
// private conversation of a Chat Thread rather than to the Project: see
// ArtifactStore.CheckReader.
func PrivateArtifactKinds() []ArtifactKind { return []ArtifactKind{ArtifactAgentLog} }

// Private reports whether k is one of PrivateArtifactKinds.
func (k ArtifactKind) Private() bool { return slices.Contains(PrivateArtifactKinds(), k) }

// TestArtifact reports whether k is a Test Artifact.
func (k ArtifactKind) TestArtifact() bool { return testArtifactKinds[k] }

const (
	// uploadGrace is how long an unfinished upload may take before retention
	// treats it as abandoned.
	uploadGrace = 24 * time.Hour
	// artifactQueryTimeout bounds the metadata queries of one operation that
	// has no deadline of its own, such as a download.
	artifactQueryTimeout = 10 * time.Second
	// discardTimeout bounds the cleanup after a failed upload.
	discardTimeout = 30 * time.Second

	retentionBatch  = 100
	maxArtifactName = 512
	// reportPage is the file of a report that shows it.
	reportPage = "index.html"
)

// ErrBlobMissing reports that a BlobStore holds nothing under a key.
var ErrBlobMissing = errors.New("blob missing")

// ArtifactOwner names the record an artifact belongs to, such as a Test Run.
// The zero value means no owner.
type ArtifactOwner struct {
	Type string // for example test_run or chat_thread
	ID   string // UUID
}

// Artifact describes one stored, immutable file.
type Artifact struct {
	ID          string
	Kind        ArtifactKind
	Name        string // file name; a slash-separated path inside a report
	ContentType string
	Size        int64
	Driver      string
	StorageKey  string
	Owner       ArtifactOwner
	// ReportID is set on the additional files of a report.
	ReportID  string
	CreatedAt time.Time
	// ExpiresAt is when retention deletes the artifact, nil for never.
	ExpiresAt *time.Time
}

// NewArtifact describes a file to store.
type NewArtifact struct {
	Kind ArtifactKind
	// Name is the file name offered on download.
	Name string
	// ContentType defaults to the usual type of Name's extension.
	ContentType string
	Owner       ArtifactOwner
	// Keep stores the artifact until Delete instead of the configured
	// retention, as a Chat Thread transcript needs.
	Keep bool
}

// BlobStore keeps bytes under keys. Implementations are safe for concurrent
// use, also by several processes.
type BlobStore interface {
	// Put stores content under key and returns its size. Until it succeeds,
	// Open finds nothing under a new key.
	Put(ctx context.Context, key string, content io.Reader) (int64, error)
	// Open returns the content under key, or ErrBlobMissing. Seeking reads a
	// byte range without transferring what precedes it. Reads end with ctx.
	Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
	// Delete removes key and whatever a failed Put left of it. Deleting a
	// missing key succeeds.
	Delete(ctx context.Context, key string) error
}

// ArtifactRepo keeps artifact metadata. The queries that take now see only
// published artifacts that have not expired by then.
type ArtifactRepo interface {
	// InsertArtifact records an unpublished artifact.
	InsertArtifact(ctx context.Context, a Artifact) error
	SetArtifactSize(ctx context.Context, id string, size int64) error
	// PublishArtifact publishes the artifact and the other files of its
	// report until expiresAt and returns how many rows that were.
	PublishArtifact(ctx context.Context, id string, at time.Time, expiresAt *time.Time) (int, error)
	// Artifact returns NotFound for an unknown id.
	Artifact(ctx context.Context, id string, now time.Time) (Artifact, error)
	// ArtifactProject returns the ID of the Project whose Test Run has the
	// artifact, or NotFound when there is none.
	ArtifactProject(ctx context.Context, id string) (projectID string, err error)
	// ArtifactChatThread returns the ID of the Chat Thread whose agent launched
	// the Test Run that has the artifact. It is empty when there is none.
	ArtifactChatThread(ctx context.Context, id string) (threadID string, err error)
	ChatThreadOwners
	// ArtifactFile returns the artifact called name or, when it is a report,
	// its additional file of that name. It returns NotFound for neither.
	ArtifactFile(ctx context.Context, id, name string, now time.Time) (Artifact, error)
	// ExpireArtifact hides the artifact and the other files of its report
	// from now on and returns them.
	ExpireArtifact(ctx context.Context, id string, now time.Time) ([]Artifact, error)
	// ExpiredArtifacts lists up to limit artifacts of driver that expired by
	// now, published or not, in order of expiry after the artifact after.
	ExpiredArtifacts(ctx context.Context, driver string, now time.Time, after Artifact, limit int) ([]Artifact, error)
	// OwnedArtifacts lists the artifacts of owner, a report without its
	// additional files, in the order in which they were stored.
	OwnedArtifacts(ctx context.Context, owner ArtifactOwner, now time.Time) ([]Artifact, error)
	// ExpireOwnedArtifacts hides every artifact of owner from now on,
	// published or not.
	ExpireOwnedArtifacts(ctx context.Context, owner ArtifactOwner, now time.Time) error
	// DeleteArtifact forgets one artifact.
	DeleteArtifact(ctx context.Context, id string) error
}

// ArtifactStore stores Test Artifacts and transcripts: the bytes in Blobs,
// what they are in Repo.
//
// A metadata record exists from before the first byte is written until after
// the last one is deleted, so a failure at any step leaves a record that
// DeleteExpired finishes later, never bytes that nothing refers to.
type ArtifactStore struct {
	Repo  ArtifactRepo
	Blobs BlobStore
	// Driver names Blobs in the metadata. Artifacts of another driver are
	// neither served nor cleaned up.
	Driver string
	// Retention is how long an artifact lives unless it is kept.
	Retention time.Duration
}

// Put stores content as a new artifact.
func (s *ArtifactStore) Put(ctx context.Context, in NewArtifact, content io.Reader) (Artifact, error) {
	a, err := s.newArtifact(in)
	if err != nil {
		return Artifact{}, err
	}
	if err = s.write(ctx, &a, content); err == nil {
		err = s.publish(ctx, &a, in.Keep, 1)
	}
	if err != nil {
		s.discard(ctx, a.ID)
		return Artifact{}, err
	}
	return a, nil
}

// PutReport stores the files of an HTML report, such as the directory
// Playwright writes, as one artifact of in's kind. Its page is index.html; in's
// name and content type are ignored. Files other than regular ones, notably
// symbolic links, and names a URL cannot carry safely are left out: tests
// control what is in the directory. Pass an os.Root's FS when the directory
// may still change.
func (s *ArtifactStore) PutReport(ctx context.Context, in NewArtifact, files fs.FS) (Artifact, error) {
	open := func(name string) ReportFile {
		return ReportFile{Name: name, Open: func() (io.ReadCloser, error) { return files.Open(name) }}
	}
	list := []ReportFile{open(reportPage)}
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || name == reportPage || !validArtifactName(name) {
			return err
		}
		list = append(list, open(name))
		return nil
	})
	if err != nil {
		return Artifact{}, fmt.Errorf("store report: %w", err)
	}
	return s.PutReportFiles(ctx, in, list)
}

// ReportFile is a file of an HTML report.
type ReportFile struct {
	// Name is the path below the folder of the report.
	Name string
	Open func() (io.ReadCloser, error)
}

// PutReportFiles is PutReport for files that need not be in a file system. The
// first one is the page, index.html.
func (s *ArtifactStore) PutReportFiles(ctx context.Context, in NewArtifact, files []ReportFile) (Artifact, error) {
	if len(files) == 0 || files[0].Name != reportPage {
		return Artifact{}, errors.New("a report starts with its page")
	}
	in.ContentType = ""
	var report Artifact
	put := func(file ReportFile) error {
		in.Name = file.Name
		a, err := s.newArtifact(in)
		if err != nil {
			return err
		}
		a.ReportID = report.ID
		content, err := file.Open()
		if err != nil {
			return err
		}
		defer content.Close()
		if report.ID == "" {
			report = a
			err = s.write(ctx, &report, content)
			return err
		}
		return s.write(ctx, &a, content)
	}
	var err error
	for _, file := range files {
		if err = put(file); err != nil {
			break
		}
	}
	if err == nil {
		err = s.publish(ctx, &report, in.Keep, len(files))
	}
	if err != nil {
		if report.ID != "" {
			s.discard(ctx, report.ID)
		}
		return Artifact{}, fmt.Errorf("store report: %w", err)
	}
	return report, nil
}

// List returns the readable artifacts of owner. A report is one artifact.
func (s *ArtifactStore) List(ctx context.Context, owner ArtifactOwner) ([]Artifact, error) {
	artifacts, err := s.Repo.OwnedArtifacts(ctx, owner, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(artifacts, func(a Artifact) bool { return a.Driver != s.Driver }), nil
}

// DeleteOwned stops serving every artifact of owner at once. DeleteExpired
// removes them.
func (s *ArtifactStore) DeleteOwned(ctx context.Context, owner ArtifactOwner) error {
	return s.Repo.ExpireOwnedArtifacts(ctx, owner, time.Now().UTC())
}

func (s *ArtifactStore) newArtifact(in NewArtifact) (Artifact, error) {
	if !in.Kind.TestArtifact() && in.Kind != ArtifactThreadTranscript {
		return Artifact{}, fmt.Errorf("unknown artifact kind %q", in.Kind)
	}
	if !validArtifactName(in.Name) {
		return Artifact{}, fmt.Errorf("invalid artifact name %q", in.Name)
	}
	if in.ContentType == "" {
		in.ContentType = contentTypeOf(in.Name)
	}
	if _, _, err := mime.ParseMediaType(in.ContentType); err != nil {
		return Artifact{}, fmt.Errorf("artifact content type %q: %w", in.ContentType, err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{ID: id.String(), Kind: in.Kind, Name: in.Name, ContentType: in.ContentType, Driver: s.Driver,
		StorageKey: storageKey(id.String()), Owner: in.Owner, CreatedAt: time.Now().UTC()}, nil
}

// storageKey spreads blobs over 256 directories by the random end of id.
func storageKey(id string) string { return id[len(id)-2:] + "/" + id }

func validArtifactName(name string) bool {
	return name != "." && fs.ValidPath(name) && len(name) <= maxArtifactName && utf8.ValidString(name) &&
		!strings.ContainsRune(name, '\\') && !strings.ContainsFunc(name, unicode.IsControl)
}

// write records a and stores its content.
func (s *ArtifactStore) write(ctx context.Context, a *Artifact, content io.Reader) error {
	a.ExpiresAt = new(a.CreatedAt.Add(uploadGrace))
	if err := s.Repo.InsertArtifact(ctx, *a); err != nil {
		return fmt.Errorf("record artifact: %w", err)
	}
	size, err := s.Blobs.Put(ctx, a.StorageKey, content)
	if err != nil {
		return fmt.Errorf("store artifact: %w", err)
	}
	a.Size = size
	if err := s.Repo.SetArtifactSize(ctx, a.ID, size); err != nil {
		return fmt.Errorf("record artifact size: %w", err)
	}
	return nil
}

// publish makes a and the rest of its files readable.
func (s *ArtifactStore) publish(ctx context.Context, a *Artifact, keep bool, files int) error {
	now := time.Now().UTC()
	a.ExpiresAt = nil
	if !keep {
		a.ExpiresAt = new(now.Add(s.Retention))
	}
	published, err := s.Repo.PublishArtifact(ctx, a.ID, now, a.ExpiresAt)
	if err != nil {
		return fmt.Errorf("publish artifact: %w", err)
	}
	if published != files {
		return errors.New("artifact upload took too long and was cleaned up")
	}
	return nil
}

// discard deletes a failed upload, even when the caller has given up. What it
// cannot delete now, DeleteExpired deletes after uploadGrace.
func (s *ArtifactStore) discard(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), discardTimeout)
	defer cancel()
	if err := s.Delete(ctx, id); err != nil {
		slog.WarnContext(ctx, "failed artifact upload left for retention", "artifact_id", id, "error", err)
	}
}

// Find returns the metadata of a readable artifact, or NotFound.
func (s *ArtifactStore) Find(ctx context.Context, id string) (Artifact, error) {
	if uuid.Validate(id) != nil {
		return Artifact{}, NotFound
	}
	a, err := s.Repo.Artifact(ctx, id, time.Now().UTC())
	if err != nil {
		return Artifact{}, err
	}
	if a.Driver != s.Driver {
		return Artifact{}, NotFound
	}
	return a, nil
}

// CheckReader returns nil if user, who may read the Test Runs of its Project,
// may also read the artifact, and NotFound otherwise. A transcript of the agent
// is part of a private conversation, so only the creator of the Chat Thread may.
// Nobody can once the thread was deleted. user has the permissions that they
// hold in the Project.
func (s *ArtifactStore) CheckReader(ctx context.Context, user Profile, id string) error {
	a, err := s.Find(ctx, id)
	if err != nil {
		return err
	}
	if !a.Kind.TestArtifact() {
		return NotFound
	}
	if !a.Kind.Private() {
		return nil
	}
	threadID, err := s.Repo.ArtifactChatThread(ctx, id)
	if err != nil {
		return err
	}
	refs, err := FindChatThreadRefs(ctx, s.Repo, user, threadID)
	if err != nil {
		return err
	}
	if refs.Visible(threadID) == "" {
		return NotFound
	}
	return nil
}

// Project returns the ID of the Project that a Test Artifact belongs to. It
// returns NotFound for anything else, such as a transcript.
func (s *ArtifactStore) Project(ctx context.Context, id string) (string, error) {
	if uuid.Validate(id) != nil {
		return "", NotFound
	}
	return s.Repo.ArtifactProject(ctx, id)
}

// Open returns the file called name of the artifact id: the artifact itself
// or, for a report, one of its other files. It returns NotFound when there is
// none, it expired or another driver holds it. The caller closes the content,
// whose reads end with ctx.
func (s *ArtifactStore) Open(ctx context.Context, id, name string) (Artifact, io.ReadSeekCloser, error) {
	if uuid.Validate(id) != nil || !validArtifactName(name) {
		return Artifact{}, nil, NotFound
	}
	queryCtx, cancel := context.WithTimeout(ctx, artifactQueryTimeout)
	defer cancel()
	a, err := s.Repo.ArtifactFile(queryCtx, id, name, time.Now().UTC())
	if err != nil {
		return Artifact{}, nil, err
	}
	if a.Driver != s.Driver {
		return Artifact{}, nil, NotFound
	}
	content, err := s.Blobs.Open(ctx, a.StorageKey)
	if errors.Is(err, ErrBlobMissing) {
		return Artifact{}, nil, fmt.Errorf("artifact %s: %w", a.ID, err)
	}
	if err != nil {
		slog.ErrorContext(ctx, "artifact storage unavailable", "artifact_id", a.ID, "error", err)
		return Artifact{}, nil, Unavailable
	}
	return a, content, nil
}

// Delete removes the artifact and, for a report, its other files. They stop
// being served at once, and DeleteExpired retries whatever Delete fails to
// remove. Deleting an unknown artifact succeeds.
func (s *ArtifactStore) Delete(ctx context.Context, id string) error {
	files, err := s.Repo.ExpireArtifact(ctx, id, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("expire artifact: %w", err)
	}
	var failed []error
	for _, a := range files {
		if a.Driver == s.Driver {
			failed = append(failed, s.remove(ctx, a))
		}
	}
	return errors.Join(failed...)
}

// DeleteExpired removes every artifact whose retention ended and every upload
// that was abandoned, and returns how many. It goes on after a failure and
// leaves that artifact's record for the next call.
func (s *ArtifactStore) DeleteExpired(ctx context.Context) (int, error) {
	now := time.Now().UTC()
	var last Artifact
	var failed error
	deleted, failures := 0, 0
	for {
		batch, err := s.Repo.ExpiredArtifacts(ctx, s.Driver, now, last, retentionBatch)
		if err != nil {
			return deleted, errors.Join(failed, fmt.Errorf("list expired artifacts: %w", err))
		}
		for _, a := range batch {
			if err := s.remove(ctx, a); err != nil {
				failures++
				if failures == 1 {
					failed = err // One cause is enough: an outage fails them all.
				}
				continue
			}
			deleted++
		}
		if len(batch) < retentionBatch || ctx.Err() != nil {
			break
		}
		last = batch[len(batch)-1]
	}
	if failures > 0 {
		return deleted, fmt.Errorf("%d expired artifacts not deleted: %w", failures, failed)
	}
	return deleted, nil
}

// RetentionJob deletes expired artifacts every hour.
func (s *ArtifactStore) RetentionJob() PeriodicJob {
	return PeriodicJob{Name: "artifact_retention", Every: time.Hour, Run: func(ctx context.Context) error {
		deleted, err := s.DeleteExpired(ctx)
		if deleted > 0 {
			slog.InfoContext(ctx, "expired artifacts deleted", "count", deleted)
		}
		return err
	}}
}

// remove deletes the bytes first: their record must survive a failure.
func (s *ArtifactStore) remove(ctx context.Context, a Artifact) error {
	if err := s.Blobs.Delete(ctx, a.StorageKey); err != nil {
		return fmt.Errorf("delete stored artifact %s: %w", a.ID, err)
	}
	if err := s.Repo.DeleteArtifact(ctx, a.ID); err != nil {
		return fmt.Errorf("forget artifact %s: %w", a.ID, err)
	}
	return nil
}

// contentTypes holds the files that Playwright and the runner produce. The
// mime package would add whatever the host happens to have installed.
var contentTypes = map[string]string{
	".css":         "text/css; charset=utf-8",
	".gif":         "image/gif",
	".htm":         "text/html; charset=utf-8",
	".html":        "text/html; charset=utf-8",
	".jpeg":        "image/jpeg",
	".jpg":         "image/jpeg",
	".js":          "text/javascript; charset=utf-8",
	".json":        "application/json",
	".jsonl":       "application/x-ndjson",
	".log":         "text/plain; charset=utf-8",
	".md":          "text/markdown; charset=utf-8",
	".mp4":         "video/mp4",
	".pdf":         "application/pdf",
	".png":         "image/png",
	".svg":         "image/svg+xml",
	".ttf":         "font/ttf",
	".txt":         "text/plain; charset=utf-8",
	".webm":        "video/webm",
	".webmanifest": "application/manifest+json",
	".webp":        "image/webp",
	".woff2":       "font/woff2",
	".xml":         "application/xml",
	".zip":         "application/zip",
}

func contentTypeOf(name string) string {
	if t, ok := contentTypes[strings.ToLower(path.Ext(name))]; ok {
		return t
	}
	return "application/octet-stream"
}
