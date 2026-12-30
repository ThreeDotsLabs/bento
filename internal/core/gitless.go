package core

import (
	"path/filepath"
	"strings"
)

const NeedsGit = "needs git"

func NoGitWhy(name string) string { return name + " isn't a git repository" }

const FolderLine = "Folder · no git: commits, worktrees and pull requests need git"

func InsideRepoLine(root string) string {
	return "Inside the git repository " + root + ". " + insideCost
}

func InsideSpaceLine(root, space string) string {
	return "Inside the git repository " + root + ", the space " + space + ". " + insideCost
}

const insideCost = "As its own space, agents here share this folder: no worktrees, commits or pull requests."

func UseRootLabel(root string) string { return "Use " + root }

func UnreadSubFileLine(sub, root string) string {
	return sub + "/.bento/space.yml isn't read: this space reads " + root + "/.bento/"
}

func FolderMissing(path string) string { return path + " isn't there" }

func FolderToCreate(path string) string {
	return FolderMissing(path) + " yet. bento makes it, as an empty folder."
}

func FolderToCreateInside(path, root string) string {
	return FolderMissing(path) + " yet. bento makes it, as an empty folder inside " + root + ": no worktrees, commits or pull requests."
}

const FolderCreatedLine = "isn't there yet: created, empty, on Approve, not before"

func FolderIsFile(path string) string {
	return filepath.Base(strings.TrimRight(path, "/")) + " is a file, not a folder"
}

func (s *State) SpaceAtFolder(dir string, home func(string) string) (Space, bool) {
	dir = filepath.Clean(dir)
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if sp.Path != "" && (filepath.Clean(home(sp.Path)) == dir || sp.RepoPath == dir) {
			return *sp, true
		}
	}
	return Space{}, false
}

type SetSpaceGit struct {
	SpaceID ID
	Git     bool
}

func (SetSpaceGit) isCommand() {}

func (a *applier) setSpaceGit(c SetSpaceGit) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	sp.NoGit = !c.Git
	return nil
}

func folderName(path string) string { return filepath.Base(strings.TrimRight(path, "/")) }

func NoCommitsYet(name string) string {
	return name + " has no commits yet, so this task works in the folder itself."
}

func NoGitHere(name string) string {
	return name + " has no git, so this task works in the folder itself."
}

func NoCommitsToSend(name, place string) string {
	return name + " has no commits yet, so there is nothing to start a task from on " + place + ". Make the first commit on this Mac, then start the task."
}

func (sp *Space) HasGit() bool { return !sp.NoGit }

func (s *State) GitOf(worktreeID ID) bool {
	sp, _ := s.worktree(worktreeID)
	return sp == nil || !sp.NoGit
}

func (s *State) gitOnly(cmd Command) *Space {
	var wtID, spID ID
	switch c := cmd.(type) {
	case RequestCommit:
		wtID = c.WorktreeID
	case CommitTyped:
		wtID = c.WorktreeID
	case RequestPush:
		wtID = c.WorktreeID
	case ShipWorktree:
		wtID = c.WorktreeID
	case OpenCreatePR:
		wtID = c.WorktreeID
	case CreatePR:
		wtID = c.WorktreeID
	case MoveChanges:
		wtID = c.WorktreeID
	case UpdateFromMain:
		wtID = c.WorktreeID
	case UseMacMainThere:
		wtID = c.WorktreeID
	case BringRemEnvMain:
		wtID = c.WorktreeID
	case MergeWithAgent:
		wtID = c.WorktreeID
	case FixConflictsWithAgent:
		wtID = c.WorktreeID
	case RevertChanges:
		wtID = c.WorktreeID
	case ChangesAction:
		wtID = c.WorktreeID
	case OpenBranchReview:
		wtID = c.WorktreeID
	case RemoveWorktree:
		wtID = c.ID
	case NewWorktree:
		if c.InFolder {
			return nil
		}
		spID = c.SpaceID
	case RefreshWorktrees:
		spID = c.SpaceID
	case FetchMain:
		spID = c.SpaceID
	default:
		return nil
	}
	if wtID != "" {
		sp, _ := s.worktree(wtID)
		return sp
	}
	return s.space(spID)
}

func (s *State) refuseGitless(cmd Command) error {
	if sp := s.gitOnly(cmd); sp != nil && sp.NoGit {
		return ValidationError{NoGitWhy(sp.Name)}
	}
	return nil
}

func NoBranchToGoInto(pr, remote string) string {
	return "The first push to " + remote + " makes the branch that a " + pr + " goes into. The next ship can open one."
}

func CommitsOnlyThere(name, remote string) string {
	return remote + " has commits already, and " + name + " has none. Pull them into " + name + " first."
}

func BranchesUnknown(pr, remote string) string {
	return "A " + pr + " needs a branch to go into, and " + remote + " didn't answer whether it has one."
}

const (
	NeedsNetwork     = "needs the network"
	NeedsWriteAccess = "needs write access"
	NeedsRemote      = "needs a remote"
)
