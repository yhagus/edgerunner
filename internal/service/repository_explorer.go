package service

import (
	"context"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// RepositoryExplorerService serves the Repository Explorer of a Project.
type RepositoryExplorerService struct {
	v1.UnimplementedRepositoryExplorerServiceServer
	Explorer biz.RepositoryExplorerUsecase
}

func (s *RepositoryExplorerService) ListBranches(ctx context.Context, in *v1.ListBranchesRequest) (*v1.ListBranchesResponse, error) {
	repo, err := s.Explorer.Open(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	refs, err := repo.Branches(ctx, in.Search)
	if err != nil {
		return nil, err
	}
	return &v1.ListBranchesResponse{Items: gitRefViews(refs.Items), Truncated: refs.Truncated}, nil
}

func (s *RepositoryExplorerService) ListTags(ctx context.Context, in *v1.ListTagsRequest) (*v1.ListTagsResponse, error) {
	repo, err := s.Explorer.Open(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	refs, err := repo.Tags(ctx, in.Search)
	if err != nil {
		return nil, err
	}
	return &v1.ListTagsResponse{Items: gitRefViews(refs.Items), Truncated: refs.Truncated}, nil
}

func (s *RepositoryExplorerService) ListCommits(ctx context.Context, in *v1.ListCommitsRequest) (*v1.ListCommitsResponse, error) {
	repo, err := s.Explorer.Open(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	page, err := repo.Commits(ctx, biz.CommitQuery{Ref: in.Ref, Path: in.Path, Limit: int(in.GetLimit()), Cursor: in.PageToken})
	if err != nil {
		return nil, err
	}
	out := &v1.ListCommitsResponse{CommitSha: page.Head, NextPageToken: page.Next}
	for _, commit := range page.Commits {
		out.Items = append(out.Items, gitCommitView(commit))
	}
	return out, nil
}

func (s *RepositoryExplorerService) GetCommitDiff(ctx context.Context, in *v1.GetCommitDiffRequest) (*v1.GetCommitDiffResponse, error) {
	repo, err := s.Explorer.Open(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	d, err := repo.CommitDiff(ctx, in.Ref, in.Path)
	if err != nil {
		return nil, err
	}
	return &v1.GetCommitDiffResponse{Commit: gitCommitView(d.Commit), BaseSha: d.Base, Diff: gitDiffView(d.Diff)}, nil
}

func (s *RepositoryExplorerService) CompareRefs(ctx context.Context, in *v1.CompareRefsRequest) (*v1.CompareRefsResponse, error) {
	repo, err := s.Explorer.Open(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	c, err := repo.Compare(ctx, in.Base, in.Head, in.Path)
	if err != nil {
		return nil, err
	}
	return &v1.CompareRefsResponse{BaseSha: c.Base, HeadSha: c.Head, MergeBaseSha: c.MergeBase, Diff: gitDiffView(c.Diff)}, nil
}

func (s *RepositoryExplorerService) GetTree(ctx context.Context, in *v1.GetTreeRequest) (*v1.GetTreeResponse, error) {
	repo, err := s.Explorer.Open(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	tree, err := repo.Tree(ctx, in.Ref, in.Path)
	if err != nil {
		return nil, err
	}
	return gitTreeView(tree), nil
}

func (s *RepositoryExplorerService) GetFile(ctx context.Context, in *v1.GetFileRequest) (*v1.GetFileResponse, error) {
	repo, err := s.Explorer.Open(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	file, err := repo.File(ctx, in.Ref, in.Path)
	if err != nil {
		return nil, err
	}
	return gitFileView(file), nil
}

func gitTreeView(tree biz.GitTree) *v1.GetTreeResponse {
	out := &v1.GetTreeResponse{CommitSha: tree.Commit, Path: tree.Path, TotalEntries: int32(tree.Total), Truncated: tree.Truncated}
	for _, e := range tree.Entries {
		out.Entries = append(out.Entries, &v1.GitTreeEntry{Name: e.Name, Path: e.Path, Kind: string(e.Kind), Sha: e.SHA, Size: float64(e.Size)})
	}
	return out
}

func gitFileView(file biz.GitFile) *v1.GetFileResponse {
	return &v1.GetFileResponse{CommitSha: file.Commit, Path: file.Path, Kind: string(file.Kind), Sha: file.SHA, Size: float64(file.Size),
		Content: strings.ToValidUTF8(string(file.Content), "\uFFFD"), Binary: file.Binary, Truncated: file.Truncated}
}

func gitRefViews(refs []biz.GitRef) []*v1.GitRef {
	var out []*v1.GitRef
	for _, r := range refs {
		out = append(out, &v1.GitRef{Name: r.Name, FullName: r.FullName, CommitSha: r.Commit, IsDefault: r.Default})
	}
	return out
}

func gitCommitView(c biz.GitCommit) *v1.GitCommit {
	return &v1.GitCommit{Sha: c.SHA, ParentShas: c.Parents, Message: c.Message, Author: gitSignatureView(c.Author), Committer: gitSignatureView(c.Committer)}
}

// gitSignatureView leaves out a time that JSON cannot carry: commits may have
// any date.
func gitSignatureView(s biz.GitSignature) *v1.GitSignature {
	out := &v1.GitSignature{Name: s.Name, Email: s.Email}
	if at := timestamppb.New(s.Time); at.IsValid() {
		out.Time = at
	}
	return out
}

func gitDiffView(d biz.GitDiff) *v1.GitDiff {
	out := &v1.GitDiff{TotalFiles: int32(d.Total), Truncated: d.Truncated}
	for _, f := range d.Files {
		file := &v1.GitFileDiff{Change: string(f.Change), Path: f.Path, OldPath: f.OldPath, OldMode: f.OldMode, NewMode: f.NewMode,
			Additions: int32(f.Additions), Deletions: int32(f.Deletions), Binary: f.Binary, Truncated: f.Truncated}
		for _, h := range f.Hunks {
			hunk := &v1.GitHunk{OldStart: int32(h.OldStart), OldLines: int32(h.OldLines), NewStart: int32(h.NewStart), NewLines: int32(h.NewLines)}
			for _, l := range h.Lines {
				hunk.Lines = append(hunk.Lines, &v1.GitDiffLine{Kind: string(l.Kind), OldNumber: int32(l.OldNumber), NewNumber: int32(l.NewNumber),
					Text: l.Text, NoNewline: l.NoNewline})
			}
			file.Hunks = append(file.Hunks, hunk)
		}
		out.Files = append(out.Files, file)
	}
	return out
}
