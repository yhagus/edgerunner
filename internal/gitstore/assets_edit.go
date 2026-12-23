package gitstore

import (
	"context"

	"github.com/go-git/go-git/v5"

	"edgerunner/internal/biz"
)

// EditFile applies one edit from the dashboard to the latest QA Assets.
func (a Assets) EditFile(ctx context.Context, projectID string, edit biz.AssetEdit, author biz.AssetAuthor) (biz.AssetChange, error) {
	entry := assetEntry{author: author, message: edit.Message}
	if entry.message == "" {
		entry.message = editVerb(edit) + " " + edit.Path
	}
	change := biz.AssetChange{Path: edit.Path}
	commitID, _, err := a.commit(ctx, projectID, entry, func(repo *git.Repository, files assetFiles) (assetFiles, error) {
		current, exists := files[edit.Path]
		switch {
		case edit.Version == "" && !files.hasRoom(edit.Path):
			return nil, biz.AssetPathTaken
		case edit.Version != "" && (!exists || current.String() != edit.Version):
			return nil, biz.AssetChanged
		}
		if edit.Content == nil {
			delete(files, edit.Path)
			return files, nil
		}
		blob, err := writeBlob(repo.Storer, edit.Content)
		if err != nil {
			return nil, err
		}
		files[edit.Path], change.Version = blob, blob.String()
		return files, nil
	})
	if err != nil {
		return biz.AssetChange{}, err
	}
	change.CommitID = commitID.String()
	return change, nil
}

func editVerb(edit biz.AssetEdit) string {
	switch {
	case edit.Content == nil:
		return "Delete"
	case edit.Version == "":
		return "Add"
	default:
		return "Update"
	}
}
