package gitlab

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func stateOf(s string) (string, error) {
	switch s {
	case "opened", "locked":
		return forge.StateOpen, nil
	case "merged":
		return forge.StateMerged, nil
	case "closed":
		return forge.StateClosed, nil
	}
	return "", fmt.Errorf("GitLab's merge request state %q is new to bento", s)
}

func titleOf(title string, draft bool) string {
	if !draft {
		return title
	}
	for _, marker := range []string{"draft:", "[draft]", "(draft)"} {
		if len(title) >= len(marker) && strings.EqualFold(title[:len(marker)], marker) {
			return strings.TrimSpace(title[len(marker):])
		}
	}
	return title
}

type mergeability struct {
	Mergeable  string
	MergeState string
	Blocked    string
}

func mergeabilityOf(status string, conflicts, pipelineFailed bool) mergeability {
	m := mergeability{Mergeable: forge.Mergeable}
	if conflicts {
		m.Mergeable = forge.Conflicting
	}
	switch status {
	case "MERGEABLE":
		m.MergeState = forge.MergeClean
		if pipelineFailed {
			m.MergeState = forge.MergeUnstable
		}
	case "CONFLICT":
		m.Mergeable, m.MergeState = forge.Conflicting, forge.MergeDirty
	case "NEED_REBASE":
		m.MergeState = forge.MergeBehind
	case "DRAFT_STATUS":
		m.MergeState = forge.MergeDraft
	case "UNCHECKED", "CHECKING", "PREPARING", "APPROVALS_SYNCING", "":
		m.Mergeable, m.MergeState = forge.Unknown, forge.Unknown
	case "NOT_OPEN":
		m.Mergeable, m.MergeState = "", ""
	case "NOT_APPROVED", "REQUESTED_CHANGES":
		m.MergeState = forge.MergeBlocked
	case "CI_MUST_PASS", "CI_STILL_RUNNING":
		m.MergeState = forge.MergeBlocked
	case "DISCUSSIONS_NOT_RESOLVED":
		m.MergeState, m.Blocked = forge.MergeBlocked, "all threads must be resolved"
	case "BLOCKED_STATUS":
		m.MergeState, m.Blocked = forge.MergeBlocked, "a merge request it depends on is not merged"
	case "EXTERNAL_STATUS_CHECKS":
		m.MergeState, m.Blocked = forge.MergeBlocked, "external status checks must pass"
	case "JIRA_ASSOCIATION":
		m.MergeState, m.Blocked = forge.MergeBlocked, "the title or description must name a Jira issue"
	case "TITLE_NOT_MATCHING":
		m.MergeState, m.Blocked = forge.MergeBlocked, "the title must match the project's pattern"
	case "LOCKED_PATHS":
		m.MergeState, m.Blocked = forge.MergeBlocked, "it changes a path another user locked"
	case "LOCKED_LFS_FILES":
		m.MergeState, m.Blocked = forge.MergeBlocked, "it changes an LFS file another user locked"
	case "MERGE_TIME":
		m.MergeState, m.Blocked = forge.MergeBlocked, "it may not merge before its set time"
	case "COMMITS_STATUS":
		m.MergeState, m.Blocked = forge.MergeBlocked, "its source branch is missing or has no commits"
	case "SECURITY_POLICIES_VIOLATIONS":
		m.MergeState, m.Blocked = forge.MergeBlocked, "it breaks a security policy"
	case "SECURITY_POLICY_PIPELINE_CHECK":
		m.MergeState, m.Blocked = forge.MergeBlocked, "a security policy's pipeline must pass"
	default:
		m.Mergeable, m.MergeState, m.Blocked = forge.Unknown, forge.MergeBlocked, status
	}
	return m
}

func rollupOf(status string) string {
	switch status {
	case "":
		return ""
	case "SUCCESS", "SKIPPED":
		return forge.RollupSuccess
	case "FAILED", "CANCELED":
		return forge.RollupFailure
	case "CREATED", "WAITING_FOR_RESOURCE", "PREPARING", "WAITING_FOR_CALLBACK", "PENDING", "RUNNING", "CANCELING", "MANUAL", "SCHEDULED":
		return forge.RollupPending
	}
	return forge.RollupPending
}

func jobStatusOf(status string, allowFailure bool) (string, string) {
	switch status {
	case "CREATED", "PREPARING", "PENDING", "SCHEDULED":
		return forge.CheckQueued, ""
	case "WAITING_FOR_RESOURCE", "WAITING_FOR_CALLBACK":
		return forge.CheckWaiting, ""
	case "RUNNING", "CANCELING":
		return forge.CheckInProgress, ""
	case "SUCCESS":
		return forge.CheckCompleted, forge.ConclusionSuccess
	case "FAILED":
		return forge.CheckCompleted, forge.ConclusionFailure
	case "CANCELED":
		return forge.CheckCompleted, forge.ConclusionCancelled
	case "SKIPPED":
		return forge.CheckCompleted, forge.ConclusionSkipped
	case "MANUAL":
		if allowFailure {
			return forge.CheckCompleted, forge.ConclusionSkipped
		}
		return forge.CheckWaiting, ""
	}
	return forge.CheckWaiting, ""
}

func permissionOf(push, admin bool) string {
	switch {
	case admin:
		return "ADMIN"
	case push:
		return "WRITE"
	}
	return "READ"
}

func methodsOf(mergeMethod, squashOption string) (methods []string, def string, err error) {
	var method string
	switch mergeMethod {
	case "merge", "rebase_merge":
		method = forge.MethodMerge
	case "ff":
		method = forge.MethodRebase
	default:
		return nil, "", fmt.Errorf("GitLab's merge method %q is new to bento", mergeMethod)
	}
	switch squashOption {
	case "never":
		return []string{method}, method, nil
	case "default_off", "":
		return []string{forge.MethodSquash, method}, method, nil
	case "default_on":
		return []string{forge.MethodSquash, method}, forge.MethodSquash, nil
	case "always":
		return []string{forge.MethodSquash}, forge.MethodSquash, nil
	}
	return nil, "", fmt.Errorf("GitLab's squash option %q is new to bento", squashOption)
}

const developer = 30

func associationOf(access int) string {
	switch {
	case access >= 50:
		return "OWNER"
	case access >= developer:
		return "MEMBER"
	case access > 0:
		return "CONTRIBUTOR"
	}
	return "NONE"
}
