package biz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// syncLease is how long a sync stays claimed without a sign of life. A
	// crashed worker blocks its repository for no longer.
	syncLease = 2 * time.Minute
	// syncHeartbeat is how often a running sync extends its lease.
	syncHeartbeat = 30 * time.Second
	// syncRecordTimeout bounds storing an outcome, also during a shutdown.
	syncRecordTimeout = 5 * time.Second
)

// GitSyncJob names syncs for a JobRecorder. Their outcomes are synced,
// failed, skipped (deleted or synced elsewhere), interrupted (shutdown or
// lost claim) and error (outcome not recorded).
const GitSyncJob = "git_sync"

// SyncErrorCode says why a sync failed.
type SyncErrorCode string

// The causes of a failed sync.
const (
	SyncAuthenticationFailed SyncErrorCode = "AUTHENTICATION_FAILED"
	SyncRepositoryNotFound   SyncErrorCode = "REPOSITORY_NOT_FOUND"
	SyncRepositoryEmpty      SyncErrorCode = "REPOSITORY_EMPTY"
	SyncRemoteUnreachable    SyncErrorCode = "REMOTE_UNREACHABLE"
	SyncRemoteForbidden      SyncErrorCode = "REMOTE_FORBIDDEN"
	SyncRemoteFailed         SyncErrorCode = "REMOTE_FAILED"
	SyncCertificateUntrusted SyncErrorCode = "CERTIFICATE_UNTRUSTED"
	SyncHostKeyChanged       SyncErrorCode = "SSH_HOST_KEY_CHANGED"
	SyncHostUnknown          SyncErrorCode = "SSH_HOST_UNKNOWN"
	SyncTimedOut             SyncErrorCode = "TIMED_OUT"
	SyncInternal             SyncErrorCode = "INTERNAL"
)

// syncErrorMessages explain the codes to a user. What a remote said is never
// passed on, because it could repeat the credential it received.
var syncErrorMessages = map[SyncErrorCode]string{
	SyncAuthenticationFailed: "The remote refused access. Check the Git Credential and its permissions.",
	SyncRepositoryNotFound:   "The remote has no such repository, or the Git Credential may not see it.",
	SyncRepositoryEmpty:      "The remote repository has no commits yet.",
	SyncRemoteUnreachable:    "The remote could not be reached.",
	SyncRemoteForbidden:      "The remote is on an address the server may not connect to.",
	SyncRemoteFailed:         "The remote did not answer as a Git server.",
	SyncCertificateUntrusted: "The remote's TLS certificate is not trusted.",
	SyncHostKeyChanged:       "The SSH host presented another key than before. Register the repository again if the change is expected.",
	SyncHostUnknown:          "The SSH host is not among the trusted hosts of this installation.",
	SyncTimedOut:             "The sync took too long and was stopped.",
	SyncInternal:             "The sync failed inside the platform. See the server logs.",
}

// Message explains the code to a user.
func (c SyncErrorCode) Message() string { return syncErrorMessages[c] }

// SyncError is a sync failure caused by the remote or by how it is reached.
type SyncError struct {
	Code SyncErrorCode
	// Err may contain text of the remote: neither show nor log it.
	Err error
}

func (e *SyncError) Error() string { return "sync failed: " + string(e.Code) }
func (e *SyncError) Unwrap() error { return e.Err }

// GitLogin is a decrypted Git Credential.
type GitLogin struct {
	Kind     GitCredentialKind
	Username string
	Secret   Secret
}

// MirrorSource is what a mirror is synced from.
type MirrorSource struct {
	RepositoryID, RemoteURL string
	// Login is nil for a public remote.
	Login *GitLogin
	// SSHHostKey is the only host key to accept. Empty accepts any, unless
	// the installation lists its trusted hosts.
	SSHHostKey string
}

// MirrorState describes a mirror after a successful sync.
type MirrorState struct {
	DefaultBranch string
	// Commit is the tip of DefaultBranch; empty without branches.
	Commit     string
	SSHHostKey string
}

// GitMirrors keeps local copies of Tracked Repositories.
type GitMirrors interface {
	// Sync updates the copy. After any error the previous state remains
	// readable. An error of the remote is a *SyncError.
	Sync(ctx context.Context, source MirrorSource) (MirrorState, error)
	MirrorRemover
}

// SyncResult is the outcome of a finished sync.
type SyncResult struct {
	RemoteURL string
	State     MirrorState
	// Error is empty after a success.
	Error      SyncErrorCode
	FinishedAt time.Time
}

// ErrSyncClaimLost reports that a sync no longer owns its repository, which
// was deleted or claimed by another worker.
var ErrSyncClaimLost = errors.New("sync claim lost")

// GitSyncRepo claims Tracked Repositories for one worker at a time. A claim
// is identified by a token.
type GitSyncRepo interface {
	SyncRequests
	GitCredentials(ctx context.Context, id string) ([]GitCredential, error)
	// ClaimSync takes the repository until the given time and ends its
	// request. ok is false when it is gone or claimed by another.
	ClaimSync(ctx context.Context, id, token string, now, until time.Time) (r TrackedRepository, ok bool, err error)
	// ExtendSync prolongs a claim. ok is false when the claim is lost.
	ExtendSync(ctx context.Context, id, token string, until time.Time) (ok bool, err error)
	// ReleaseSync ends a claim without an outcome.
	ReleaseSync(ctx context.Context, id, token string) error
	// FinishSync ends a claim and stores result unless the remote URL changed
	// meanwhile. again reports that another sync was requested meanwhile. It
	// returns NotFound when the repository was deleted and ErrSyncClaimLost
	// when another worker claimed it.
	FinishSync(ctx context.Context, id, token string, result SyncResult) (again bool, err error)
	// DueSyncs returns the repositories whose latest sync started before the
	// given time and that nobody is syncing.
	DueSyncs(ctx context.Context, startedBefore, now time.Time) ([]string, error)
}

// GitSyncUsecase syncs Tracked Repositories in the background.
type GitSyncUsecase struct {
	Repo    GitSyncRepo
	Mirrors GitMirrors
	Cipher  *SecretCipher
	Queue   SyncQueue
	Logger  *slog.Logger
	// Timeout is the longest a sync may take.
	Timeout time.Duration
	// Interval is how often every repository is synced.
	Interval time.Duration
	Jobs     JobRecorder // Optional.
}

// DueJob queues every Tracked Repository that was not synced within the
// interval.
func (uc GitSyncUsecase) DueJob() PeriodicJob {
	return PeriodicJob{Name: "git_sync_due", Every: uc.Interval, Run: uc.queueDue}
}

func (uc GitSyncUsecase) queueDue(ctx context.Context) error {
	now := time.Now().UTC()
	// The margin keeps a sync that started shortly after the previous round
	// from missing this one.
	due, err := uc.Repo.DueSyncs(ctx, now.Add(-uc.Interval*9/10), now)
	if err != nil {
		return fmt.Errorf("list due syncs: %w", err)
	}
	requester := SyncRequester{Repo: uc.Repo, Queue: uc.Queue}
	var failed error
	for _, id := range due {
		failed = errors.Join(failed, requester.Request(ctx, id))
	}
	return failed
}

// Sync brings the mirror of a Tracked Repository up to date and records the
// outcome on it. It does nothing when the repository is gone or being
// synced. An error means the sync should be tried again: it was interrupted
// or its outcome could not be stored.
func (uc GitSyncUsecase) Sync(ctx context.Context, id string) error {
	started, outcome := time.Now(), "error"
	defer func() {
		if uc.Jobs != nil {
			uc.Jobs.RecordJob(ctx, GitSyncJob, outcome, time.Since(started))
		}
	}()
	token, now := uuid.NewString(), started.UTC()
	repository, ok, err := uc.Repo.ClaimSync(ctx, id, token, now, now.Add(syncLease))
	if err != nil {
		return fmt.Errorf("claim sync: %w", err)
	}
	if !ok {
		outcome = "skipped"
		return nil
	}

	state, syncErr := uc.run(ctx, token, repository)

	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), syncRecordTimeout)
	defer cancel()
	if ctx.Err() != nil {
		outcome = "interrupted"
		return errors.Join(context.Cause(ctx), uc.Repo.ReleaseSync(record, id, token))
	}
	result := SyncResult{RemoteURL: repository.RemoteURL, State: state, FinishedAt: time.Now().UTC()}
	if syncErr != nil && !errors.Is(syncErr, ErrSyncClaimLost) {
		result.Error = uc.report(ctx, id, syncErr)
	}
	again, err := uc.Repo.FinishSync(record, id, token, result)
	switch {
	case errors.Is(err, NotFound):
		outcome = "skipped"
		removeMirror(ctx, uc.Mirrors, uc.Logger, id)
		return nil
	case errors.Is(err, ErrSyncClaimLost):
		outcome = "interrupted"
		return nil
	case err != nil:
		return fmt.Errorf("record sync: %w", err)
	}
	outcome = string(SyncSynced)
	if syncErr != nil {
		outcome = string(SyncFailed)
	}
	if again {
		if err := uc.Queue.EnqueueSync(ctx, id); err != nil {
			return errors.Join(err, uc.Repo.CancelSyncRequest(record, id))
		}
	}
	return nil
}

// run syncs the claimed repository within the timeout and extends the claim
// meanwhile.
func (uc GitSyncUsecase) run(ctx context.Context, token string, r TrackedRepository) (MirrorState, error) {
	login, err := uc.login(ctx, r)
	if err != nil {
		return MirrorState{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, uc.Timeout)
	defer cancel()
	ctx, stop := context.WithCancelCause(ctx)
	var heartbeat sync.WaitGroup
	defer heartbeat.Wait()
	defer stop(nil)
	heartbeat.Go(func() { uc.keepClaim(ctx, stop, r.ID, token) })
	state, err := uc.Mirrors.Sync(ctx, MirrorSource{RepositoryID: r.ID, RemoteURL: r.RemoteURL, Login: login, SSHHostKey: r.SSHHostKey})
	if err == nil {
		return state, nil
	}
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, ErrSyncClaimLost):
		return MirrorState{}, cause
	case errors.Is(cause, context.DeadlineExceeded):
		return MirrorState{}, &SyncError{Code: SyncTimedOut, Err: err}
	default:
		return MirrorState{}, err
	}
}

// keepClaim extends the claim until ctx ends, and ends it with ErrSyncClaimLost
// when that fails.
func (uc GitSyncUsecase) keepClaim(ctx context.Context, stop context.CancelCauseFunc, id, token string) {
	tick := time.NewTicker(syncHeartbeat)
	defer tick.Stop()
	until := time.Now().Add(syncLease)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			ok, err := uc.Repo.ExtendSync(ctx, id, token, now.UTC().Add(syncLease))
			switch {
			case err == nil && ok:
				until = now.Add(syncLease)
			case err == nil || now.Add(syncHeartbeat).After(until):
				stop(ErrSyncClaimLost)
				return
			}
		}
	}
}

// login decrypts the credential of r, if it has one.
func (uc GitSyncUsecase) login(ctx context.Context, r TrackedRepository) (*GitLogin, error) {
	if r.GitCredentialID == "" {
		return nil, nil
	}
	credentials, err := uc.Repo.GitCredentials(ctx, r.GitCredentialID)
	if err != nil {
		return nil, fmt.Errorf("read git credential: %w", err)
	}
	c := credentials[0]
	// Two updates at the same moment can store a pair that neither checked.
	remote, err := parseRemote(r.RemoteURL, true)
	if err == nil {
		err = checkCredential(remote, &c)
	}
	if err != nil {
		return nil, &SyncError{Code: SyncAuthenticationFailed, Err: err}
	}
	secret, err := uc.Cipher.Open(c.ID, c.SealedSecret)
	if err != nil {
		return nil, fmt.Errorf("open git credential: %w", err)
	}
	return &GitLogin{Kind: c.Kind, Username: c.Username, Secret: newSecret(string(secret))}, nil
}

// report logs a failed sync and returns the code to record. Only failures of
// the platform itself are logged with their cause.
func (uc GitSyncUsecase) report(ctx context.Context, id string, err error) SyncErrorCode {
	if failure, ok := errors.AsType[*SyncError](err); ok {
		uc.Logger.WarnContext(ctx, "repository not synced", "repository_id", id, "code", string(failure.Code))
		return failure.Code
	}
	uc.Logger.ErrorContext(ctx, "repository not synced", "repository_id", id, "code", string(SyncInternal), "error", err)
	return SyncInternal
}
