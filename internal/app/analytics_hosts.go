package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func counted(err error, count func(*reportpb.Usage)) error {
	if se, ok := err.(stepError); ok {
		se.err = analytics.WrapFailure(se.err, count)
		return se
	}
	return analytics.WrapFailure(err, count)
}

func hostFailed(failed, why func(*reportpb.Usage)) func(*reportpb.Usage) {
	return func(u *reportpb.Usage) {
		failed(u)
		if why != nil {
			why(u)
		}
	}
}

type signedOut string

func (e signedOut) Error() string { return string(e) }

func (a *App) notSignedInTo(host string, failed func(*reportpb.Usage)) error {
	err := signedOut(a.notSignedIn(host))
	return counted(err, hostFailed(failed, hostWhy(err)))
}

func hostWhy(err error) func(*reportpb.Usage) {
	var out signedOut
	if errors.As(err, &out) {
		return func(u *reportpb.Usage) { u.CodeHost.Errors.SignedOutOfHost++ }
	}
	var fe *forge.Error
	if !errors.As(err, &fe) {
		if unreachableHost(err) {
			return func(u *reportpb.Usage) { u.CodeHost.Errors.RemoteEnvironmentUnreachable++ }
		}
		return nil
	}
	low := strings.ToLower(fe.Message)
	switch {
	case fe.SAML:
		return func(u *reportpb.Usage) { u.CodeHost.Errors.SsoBlocked++ }
	case fe.Status == http.StatusUnauthorized:
		return func(u *reportpb.Usage) { u.CodeHost.Errors.TokenRejected++ }
	case fe.Status == http.StatusTooManyRequests, strings.Contains(low, "rate limit"):
		return func(u *reportpb.Usage) { u.CodeHost.Errors.RateLimited++ }
	case fe.Status == http.StatusForbidden, strings.Contains(low, "not accessible by"):
		return func(u *reportpb.Usage) { u.CodeHost.Errors.NotAllowed++ }
	case fe.Status == http.StatusNotFound, fe.Status == http.StatusGone, strings.Contains(low, "could not resolve to"):
		return func(u *reportpb.Usage) { u.CodeHost.Errors.NotFoundOrDeleted++ }
	case fe.Status == http.StatusConflict, fe.Status == http.StatusPreconditionFailed, strings.Contains(low, "was modified"):
		return func(u *reportpb.Usage) { u.CodeHost.Errors.ChangedOnHost++ }
	}
	return func(u *reportpb.Usage) { u.CodeHost.Errors.Other++ }
}

func unreachableHost(err error) bool {
	var ne net.Error
	var ue *url.Error
	return errors.As(err, &ne) || errors.As(err, &ue) || errors.Is(err, context.DeadlineExceeded)
}

func prWrite(k core.PRActionKind) (ok, failed func(*reportpb.Usage)) {
	switch k {
	case core.PRComment, core.PRReply:
		return func(u *reportpb.Usage) { u.CodeHost.Comments.CommentsAdded++ }, func(u *reportpb.Usage) { u.CodeHost.Comments.Failed++ }
	case core.PRMerge:
		return func(u *reportpb.Usage) { u.CodeHost.PullRequests.Merged.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.PullRequests.Merged.Failed++ }
	case core.PRClose:
		return func(u *reportpb.Usage) { u.CodeHost.PullRequests.Closed.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.PullRequests.Closed.Failed++ }
	case core.PRReopen:
		return func(u *reportpb.Usage) { u.CodeHost.PullRequests.Reopened.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.PullRequests.Reopened.Failed++ }
	case core.PREdit:
		return func(u *reportpb.Usage) { u.CodeHost.PullRequests.Edited.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.PullRequests.Edited.Failed++ }
	case core.PRReady:
		return func(u *reportpb.Usage) { u.CodeHost.PullRequests.MarkedReady.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.PullRequests.MarkedReady.Failed++ }
	case core.PRToDraft:
		return func(u *reportpb.Usage) { u.CodeHost.PullRequests.ConvertedToDraft.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.PullRequests.ConvertedToDraft.Failed++ }
	case core.PRRequestReview:
		return func(u *reportpb.Usage) { u.CodeHost.PullRequests.ReviewRerequested.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.PullRequests.ReviewRerequested.Failed++ }
	case core.PRResolve, core.PRApprove, core.PRRequestChanges, core.PRSubmitComment, core.PRStartReview,
		core.PRAutoMerge, core.PRAutoMergeOff, core.PRUpdateBranch, core.PRRebaseStack, core.PRStackWith, core.PRUnstack:
		return nil, nil
	}
	return nil, nil
}

func issueWrite(k core.IssueActionKind) (ok, failed func(*reportpb.Usage)) {
	switch k {
	case core.IssueClose:
		return func(u *reportpb.Usage) { u.CodeHost.Issues.Closed.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.Issues.Closed.Failed++ }
	case core.IssueReopen:
		return func(u *reportpb.Usage) { u.CodeHost.Issues.Reopened.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.Issues.Reopened.Failed++ }
	case core.IssueEdit, core.IssueLabels, core.IssueAssignees, core.IssueMilestone:
		return func(u *reportpb.Usage) { u.CodeHost.Issues.Edited.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.Issues.Edited.Failed++ }
	case core.IssueComment:
		return func(u *reportpb.Usage) { u.CodeHost.Comments.CommentsAdded++ }, func(u *reportpb.Usage) { u.CodeHost.Comments.Failed++ }
	}
	return func(*reportpb.Usage) {}, func(*reportpb.Usage) {}
}

func ciWrite(k core.CIActionKind) (ok, failed func(*reportpb.Usage)) {
	switch k {
	case core.CIRerunFailed:
		return func(u *reportpb.Usage) { u.CodeHost.Ci.FailedJobsRerun.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.Ci.FailedJobsRerun.Failed++ }
	case core.CIRunWorkflow:
		return func(u *reportpb.Usage) { u.CodeHost.Ci.WorkflowRun.Ok++ }, func(u *reportpb.Usage) { u.CodeHost.Ci.WorkflowRun.Failed++ }
	case core.CIRerunAll, core.CIRerunJob, core.CICancel:
		return nil, nil
	}
	return nil, nil
}

func (a *App) commentRefused(ctx context.Context, c forge.API, repo forge.Repo, what string, err error) error {
	why := hostWhy(err)
	if err = a.whyRefused(ctx, c, repo, err); err != nil {
		err = hostRefused(what, err)
		err = counted(err, hostFailed(func(u *reportpb.Usage) { u.CodeHost.Comments.Failed++ }, why))
	}
	return err
}

func pushFailed(res gitdiff.PushResult) func(*reportpb.Usage) {
	switch {
	case errors.Is(res.Err, errPushRunning):
		return func(u *reportpb.Usage) { u.Shipping.PushFailed.AlreadyPushing++ }
	case res.Secret != nil:
		return func(u *reportpb.Usage) { u.Shipping.PushFailed.SecretFound++ }
	case res.ProtectedBranch:
		return func(u *reportpb.Usage) { u.Shipping.PushFailed.ProtectedBranch++ }
	case res.Stale:
		return func(u *reportpb.Usage) { u.Shipping.PushFailed.LeaseStale++ }
	case res.Rejected:
		return func(u *reportpb.Usage) { u.Shipping.PushFailed.BranchMovedOnOrigin++ }
	case res.Stopped == gitdiff.PushHook:
		return func(u *reportpb.Usage) { u.Shipping.PushFailed.PrePushHookRefused++ }
	case errors.Is(res.Err, git.ErrAuth):
		return func(u *reportpb.Usage) { u.Shipping.PushFailed.SignInRefused++ }
	}
	return func(u *reportpb.Usage) { u.Shipping.PushFailed.Other++ }
}

func filesAction(k core.ChangesActionKind) func(*reportpb.Usage) {
	switch k {
	case core.ActionTrack:
		return func(u *reportpb.Usage) { u.Shipping.CommitWindowFiles.AddedToGit++ }
	case core.ActionUntrack:
		return func(u *reportpb.Usage) { u.Shipping.CommitWindowFiles.KeptOnDisk++ }
	case core.ActionIgnore, core.ActionExclude:
		return func(u *reportpb.Usage) { u.Shipping.CommitWindowFiles.Ignored++ }
	case core.ActionRollback:
		return func(*reportpb.Usage) {}
	}
	return func(*reportpb.Usage) {}
}

func (a *App) signInFailed(err error) {
	if _, named := analytics.FailureOf(err); !named {
		err = analytics.WrapFailure(err, signInWhy(err))
	}
	a.Analytics.Error(analytics.WithActor(context.Background(), analytics.You), err)
}

func signInWhy(err error) func(*reportpb.Usage) {
	switch {
	case errors.Is(err, forge.ErrDenied):
		return func(u *reportpb.Usage) { u.CodeHostSignIn.SignInFailed.DeniedInBrowser++ }
	case errors.Is(err, forge.ErrExpired):
		return func(u *reportpb.Usage) { u.CodeHostSignIn.SignInFailed.CodeExpired++ }
	case errors.Is(err, forge.ErrUnauthorized):
		return func(u *reportpb.Usage) { u.CodeHostSignIn.SignInFailed.TokenRefused++ }
	case errors.Is(err, context.DeadlineExceeded):
		return func(u *reportpb.Usage) { u.CodeHostSignIn.SignInFailed.TimedOut++ }
	}
	return func(u *reportpb.Usage) { u.CodeHostSignIn.SignInFailed.Other++ }
}

func (a *App) countRewords(n int) {
	if n == 0 {
		return
	}
	a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) {
		u.Shipping.Ship.CommitReworded += uint32(n)
		u.Shipping.CommitsRewritten.Ok++
	})
}

func committedBy(ev core.CommitRequested) func(*reportpb.Usage) {
	if ev.Amend {
		return func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Ok++ }
	}
	return func(u *reportpb.Usage) { u.Shipping.CommittedFrom.CommitWindow++ }
}
