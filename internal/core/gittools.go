package core

import (
	"encoding/json"
	"strings"
)

const (
	KindRollback       ApprovalKind = "rollback"
	KindUpdateWorktree ApprovalKind = "update_worktree"
	KindRewriteCommits ApprovalKind = "rewrite_commits"
	KindTrackFiles     ApprovalKind = "track_files"
	KindUpdatePR       ApprovalKind = "update_pull_request"
)

const (
	GitParamWorktree = "worktree"
	GitParamPaths    = "paths"
	GitParamBlocks   = "blocks"
	GitParamAction   = "action"
	GitParamWhy      = "why"
	GitParamMessage  = "message"
	GitParamCommit   = "commit"
	GitParamHead     = "head"
	GitParamPins     = "pins"
	GitParamThread   = "thread"
	GitParamOn       = "on"
	GitParamTitle    = "title"
	GitParamBody     = "body"
	GitParamBase     = "base"
)

const (
	TrackAdd     = "add"
	TrackKeep    = "keep_on_disk"
	TrackIgnore  = "gitignore"
	TrackExclude = "ignore_for_me"
)

const (
	UpdateWordUpdate          = "update"
	UpdateFetch               = "fetch"
	UpdateWordPull            = "pull"
	UpdateWordRebase          = "rebase"
	UpdateWordMerge           = "merge"
	UpdateWordBranch          = "pull_branch"
	UpdateWordMergeAgent      = "merge_with_agent"
	UpdateWordRebaseAgent     = "rebase_with_agent"
	UpdateWordMergeIntoBase   = "merge_into_base"
	UpdateWordFastForwardBase = "fast_forward_base"
	UpdateWordBringMain       = "bring_main_here"
	UpdateWordUseMacMain      = "use_mac_main_there"
)

const (
	RewriteAmend  = "amend"
	RewriteReword = "reword"
	RewriteUndo   = "undo"
)

const (
	PRWordReady    = "ready"
	PRWordDraft    = "draft"
	PRWordUpdate   = "update_branch"
	PRWordResolve  = "resolve"
	PRWordUnresolv = "unresolve"
	PRWordStack    = "stack"
	PRWordUnstack  = "unstack"
	PRWordRebase   = "rebase_stack"
	PRWordClose    = "close"
	PRWordReopen   = "reopen"
	PRWordEdit     = "edit"
)

func GitToolKind(k ApprovalKind) bool {
	switch k {
	case KindRollback, KindUpdateWorktree, KindRewriteCommits, KindTrackFiles, KindUpdatePR, KindRunCI:
		return true
	}
	return false
}

func GitPaths(it ApprovalItem) []string {
	var out []string
	_ = json.Unmarshal([]byte(it.Param(GitParamPaths)), &out)
	return out
}

func GitBlocks(it ApprovalItem) map[string][]ChangeBlock {
	out := map[string][]ChangeBlock{}
	_ = json.Unmarshal([]byte(it.Param(GitParamBlocks)), &out)
	return out
}

func GitPins(it ApprovalItem) []PinnedFile {
	var out []PinnedFile
	_ = json.Unmarshal([]byte(it.Param(GitParamPins)), &out)
	return out
}

func TrackWords(action string) string {
	switch action {
	case TrackAdd:
		return "Add to Git"
	case TrackKeep:
		return "Keep on Disk"
	case TrackIgnore:
		return "Add to .gitignore"
	case TrackExclude:
		return "Ignore for Me"
	}
	return action
}

func gitMessageLeaving(it ApprovalItem) []string {
	if strings.TrimSpace(it.Param(GitParamMessage)) == "" {
		return nil
	}
	return []string{GitParamMessage}
}
