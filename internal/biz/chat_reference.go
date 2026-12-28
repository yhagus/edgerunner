package biz

import "context"

// PermissionReadChats lets a user read the Chat Threads that they created.
const PermissionReadChats = "chat_threads:read"

// ChatThreadOwners tells whose the Chat Threads are that shared records came
// from.
type ChatThreadOwners interface {
	// OwnChatThreads returns which of the threads the user created. Threads that
	// were deleted or lost their creator are nobody's.
	OwnChatThreads(ctx context.Context, creatorID string, threadIDs []string) ([]string, error)
	// OwnAssetCommits returns by commit the thread whose turn made it, for the
	// commits of the Project's QA Assets that came from threads the user created.
	OwnAssetCommits(ctx context.Context, projectID, creatorID string, commitIDs []string) (threads map[string]string, err error)
}

// ChatThreadRefs are the Chat Threads that a user may learn of. What an agent
// made is shared in its Project, but only the creator of the thread gets to
// know where it came from.
type ChatThreadRefs map[string]bool

// Visible returns threadID, or nothing when the user must not learn of it.
func (r ChatThreadRefs) Visible(threadID string) string {
	if r[threadID] {
		return threadID
	}
	return ""
}

// FindChatThreadRefs returns which of the threads user may learn of: those they
// created, as long as they may read chats. user has the permissions that they
// hold in the Project of the threads. Empty IDs are ignored.
func FindChatThreadRefs(ctx context.Context, repo ChatThreadOwners, user Profile, threadIDs ...string) (ChatThreadRefs, error) {
	refs := ChatThreadRefs{}
	if !user.May(PermissionReadChats) {
		return refs, nil
	}
	var named []string
	for _, id := range threadIDs {
		if id != "" {
			named = append(named, id)
		}
	}
	if len(named) == 0 {
		return refs, nil
	}
	own, err := repo.OwnChatThreads(ctx, user.ID, named)
	if err != nil {
		return nil, err
	}
	for _, id := range own {
		refs[id] = true
	}
	return refs, nil
}

// FindAssetCommitThreads returns by commit the thread that a QA Asset commit of
// the Project came from, as far as user may learn of it.
func FindAssetCommitThreads(ctx context.Context, repo ChatThreadOwners, user Profile, projectID string, commits ...AssetCommit) (map[string]string, error) {
	if !user.May(PermissionReadChats) || len(commits) == 0 {
		return nil, nil
	}
	ids := make([]string, len(commits))
	for i, commit := range commits {
		ids[i] = commit.ID
	}
	return repo.OwnAssetCommits(ctx, projectID, user.ID, ids)
}
