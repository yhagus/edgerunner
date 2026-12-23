package biz

import "context"

// AssetAuthor is who changed QA Assets.
type AssetAuthor struct {
	// UserID is required.
	UserID, Name string
	// ThreadID is the Chat Thread whose turn made the change, or empty.
	ThreadID string
}

// AssetEdit is one edit of a QA Asset file in the dashboard.
type AssetEdit struct {
	Path string
	// Version is the version of the file the edit started from. Empty
	// creates the file.
	Version string
	// Content is the new content; nil deletes the file.
	Content []byte
	// Message describes the change in the history. It may be empty.
	Message string
}

// AssetChange is the outcome of an edit.
type AssetChange struct {
	Path string
	// Version identifies the file's new content. Empty after a deletion.
	Version string
	// CommitID is the commit that holds the change. An edit that changes
	// nothing makes no commit and returns the latest one.
	CommitID string
}

// AssetWriter changes the QA Assets of a Project. Every change is a commit.
// Changes of one Project wait for each other, also across processes.
type AssetWriter interface {
	// EditFile returns AssetChanged when the file is not at the edit's
	// version, and AssetPathTaken when a new file has no room at its path.
	EditFile(ctx context.Context, projectID string, edit AssetEdit, author AssetAuthor) (AssetChange, error)
}

// AssetUsecase edits QA Assets on behalf of a user.
type AssetUsecase struct {
	Writer AssetWriter
	Audit  *Auditor
}

// Edit applies one edit and records it in the audit trail.
func (uc AssetUsecase) Edit(ctx context.Context, projectID string, edit AssetEdit, author AssetAuthor) (change AssetChange, err error) {
	event := AuditEvent{Action: AuditAssetUpdate, TargetType: TargetProject, TargetID: projectID, Details: map[string]any{"path": edit.Path}}
	switch {
	case edit.Content == nil:
		event.Action = AuditAssetDelete
	case edit.Version == "":
		event.Action = AuditAssetCreate
	}
	defer func() {
		event.Details["commit"] = change.CommitID
		uc.Audit.Result(ctx, event, err)
	}()
	if err := CheckAssetPath(edit.Path); err != nil {
		return AssetChange{}, err
	}
	return uc.Writer.EditFile(ctx, projectID, edit, author)
}

// AssetTurn is what an agent turn left in the directory its runner worked in.
type AssetTurn struct {
	Dir string
	// Base is the commit that was checked out into Dir. Empty when there was
	// none yet.
	Base string
	// Message describes the turn in the history. It may be empty.
	Message string
	Author  AssetAuthor
}

// AssetTurnResult says what became of a turn's changes.
type AssetTurnResult struct {
	// CommitID is empty when the turn changed nothing.
	CommitID string
	// Conflicts lists the files that the turn and somebody else changed in the
	// same place. The other change stays.
	Conflicts []AssetConflict
	// Skipped lists what is not a QA Asset. A committed file at or below such
	// a path stays as it was.
	Skipped []SkippedAsset
}

// AssetConflict is a file of a turn that did not fit the latest QA Assets.
type AssetConflict struct {
	Path string
	// SavedAs is where the turn's version was committed instead. Empty when
	// the turn had deleted the file.
	SavedAs string
}

// SkippedAsset is a path in a turn's directory that was not committed.
type SkippedAsset struct {
	Path   string
	Reason AssetSkipReason
}

// AssetSkipReason says why a path was not committed.
type AssetSkipReason string

// The reasons for skipping a path.
const (
	// AssetNotRegular is a symbolic link, device, socket or pipe.
	AssetNotRegular  AssetSkipReason = "not_regular"
	AssetTooLarge    AssetSkipReason = "too_large"
	AssetInvalidPath AssetSkipReason = "invalid_path"
	AssetUnreadable  AssetSkipReason = "unreadable"
)
