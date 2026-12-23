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
