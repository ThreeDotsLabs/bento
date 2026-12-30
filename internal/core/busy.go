package core

import "fmt"

func BusyKeys(c Command) []string {
	switch c := c.(type) {
	case PRAction:
		return []string{prBusyKey(c)}
	case CIAction:
		return []string{CIBusyKey(c)}
	case IssueAction:
		return []string{IssueBusyKey(c.Repo, c.Number, c.Kind)}
	case IssueCreate:
		return []string{IssueCreateBusyKey(c.Repo)}
	case ChangesAction:
		keys := make([]string, 0, len(c.Paths))
		for _, p := range c.Paths {
			keys = append(keys, PathBusyKey(c.WorktreeID, p))
		}
		return keys
	case RevertChanges:
		return []string{PathBusyKey(c.WorktreeID, c.Path)}
	case UndoRevert:
		return []string{PathBusyKey(c.WorktreeID, c.Path)}
	case CreatePR:
		return []string{fmt.Sprintf("create-pr:%s", c.WorktreeID)}
	case RequestCommit:
		return []string{fmt.Sprintf("commit:%s", c.WorktreeID)}
	case CommitTyped:
		return BusyKeys(RequestCommit{WorktreeID: c.WorktreeID})
	case ConfirmPush:
		return []string{PushBusyKey(c.WorktreeID)}
	case RefreshWorktrees:
		return []string{fmt.Sprintf("worktrees:%s", c.SpaceID)}
	case RefreshFiles:
		return []string{fmt.Sprintf("files:%s", c.WorktreeID)}
	}
	return nil
}

func PathBusyKey(wt ID, path string) string {
	return fmt.Sprintf("path:%s:%s", wt, path)
}

func prBusyKey(c PRAction) string {
	pr := fmt.Sprintf("pr:%s:%d", c.WorktreeID, c.Number)
	switch c.Kind {
	case PRComment:
		return fmt.Sprintf("%s:comment:%s:%d:%d:%s:%t", pr, c.Path, c.StartLine, c.Line, c.Side, c.Pending)
	case PRReply:
		return fmt.Sprintf("%s:reply:%s:%t", pr, c.ThreadID, c.Pending)
	case PRResolve:
		return fmt.Sprintf("%s:resolve:%s", pr, c.ThreadID)
	case PRApprove, PRRequestChanges, PRSubmitComment:
		return pr + ":submit"
	}
	return pr + ":" + string(c.Kind)
}

func PushBusyKey(wt ID) string {
	return fmt.Sprintf("push:%s", wt)
}
