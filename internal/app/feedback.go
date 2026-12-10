package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/secrets"
)

var feedbackRepo = forge.Repo{Host: "github.com", Owner: "ThreeDotsLabs", Name: "bento"}

const feedbackSimilarShown = 3

const feedbackReadLimit = 10 * time.Second

type feedbackRT struct {
	vis       core.FeedbackVisibility
	visGen    int
	found     forge.IssueSearch
	searching bool
	shown     bool
	searchGen int
}

func (a *App) FeedbackOpened() {
	a.count(func(u *reportpb.Usage) { u.App.Feedback.Opened++ })
	r := &a.feedback
	r.found, r.searching, r.shown = forge.IssueSearch{}, false, false
	r.searchGen++
	r.visGen++
	gen := r.visGen
	token := a.currentToken()
	if token == "" {
		r.vis = core.FeedbackUnread
		return
	}
	cl := a.client(token)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), feedbackReadLimit)
		defer cancel()
		private, err := cl.Private(ctx, feedbackRepo.Owner+"/"+feedbackRepo.Name)
		a.post(func() {
			if r.visGen != gen {
				return
			}
			switch {
			case err != nil:
				r.vis = core.FeedbackUnread
			case private:
				r.vis = core.FeedbackPrivate
			default:
				r.vis = core.FeedbackPublic
			}
		})
	})
}

func (a *App) FeedbackVisibility() core.FeedbackVisibility { return a.feedback.vis }

func (a *App) SearchFeedback(title string) {
	token := a.currentToken()
	if token == "" {
		return
	}
	r := &a.feedback
	r.searchGen++
	gen := r.searchGen
	r.searching = true
	cl := a.client(token)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), feedbackReadLimit)
		defer cancel()
		found, err := cl.SearchIssues(ctx, feedbackRepo, title, feedbackSimilarShown)
		a.post(func() {
			if r.searchGen != gen {
				return
			}
			r.searching = false
			if err != nil {
				return
			}
			r.found = found
			r.shown = r.shown || len(found.Issues) > 0
		})
	})
}

func (a *App) SimilarIssues() (found forge.IssueSearch, searching, shown bool) {
	r := &a.feedback
	return r.found, r.searching, r.shown
}

func (a *App) postFeedback(ev core.FeedbackPostAsked) {
	auth := a.GitHubAuth()
	token := a.currentToken()
	who := cmp.Or(auth.Login, "Your GitHub account")
	if token == "" {
		a.apply(a.now(), core.FeedbackPostFailed{Failed: core.FeedbackFailed{Why: core.FeedbackSignInRefused, Bold: "Not signed in to GitHub.", Rest: " Your text is kept."}})
		return
	}
	cl := a.client(token)
	a.background(func() {
		if s, ok := feedbackSecret(ev); ok {
			a.post(func() { a.apply(a.now(), core.FeedbackSecretFound{Secret: s}) })
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), core.FeedbackPostLimit)
		defer cancel()
		n, url, err := cl.CreateIssue(ctx, feedbackRepo, forge.NewIssue{Title: ev.Title, Body: ev.Body})
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.FeedbackPostFailed{Failed: feedbackFailure(err, who, string(auth.Source))})
				return
			}
			a.count(func(u *reportpb.Usage) { u.App.Feedback.Posted++ })
			a.apply(now, core.FeedbackPosted{Number: n, URL: url})
		})
	})
}

func feedbackSecret(ev core.FeedbackPostAsked) (core.FeedbackSecret, bool) {
	for _, p := range ev.Parts {
		for _, g := range secrets.InText(p.Text) {
			if slices.Contains(ev.Allowed, g.Fingerprint) {
				continue
			}
			return core.FeedbackSecret{Where: core.FeedbackSecretWhere(p, g.Line), Shown: g.Shown, Fingerprint: g.Fingerprint}, true
		}
	}
	return core.FeedbackSecret{}, false
}

func feedbackFailure(err error, who, source string) core.FeedbackFailed {
	kept := " Your text is kept."
	var fe *forge.Error
	var un *forge.Unreached
	switch {
	case errors.Is(err, forge.ErrUnauthorized):
		bold := "GitHub refused the sign-in."
		if source != "" {
			bold = "GitHub refused the sign-in from " + source + "."
		}
		return core.FeedbackFailed{Why: core.FeedbackSignInRefused, Bold: bold, Rest: kept}
	case errors.As(err, &un) && !un.TimedOut():
		return core.FeedbackFailed{Why: core.FeedbackUnanswered, Bold: "The issue wasn't posted.", Rest: " " + un.Error() + kept}
	case errors.As(err, &fe) && fe.RateLimited:
		return core.FeedbackFailed{Why: core.FeedbackLimit, Bold: fe.Sentence("the issue") + ".", Rest: kept, Said: fe.HostWords()}
	case errors.As(err, &fe) && fe.Status == 404:
		return core.FeedbackFailed{Why: core.FeedbackNoAccess, Bold: who + " has no access to " + core.FeedbackRepo + " on GitHub",
			Rest: ", so bento can't post there. Copy Report takes your words and the ticked rows."}
	case errors.As(err, &fe) && fe.Status >= 500:
		return core.FeedbackFailed{Why: core.FeedbackUnanswered, Bold: "The issue wasn't posted.", Rest: " " + fe.Sentence("the issue") + "." + kept, Said: fe.HostWords()}
	case errors.As(err, &fe) && (fe.Status != 0 || fe.Said):
		return core.FeedbackFailed{Why: core.FeedbackCantOpen, Bold: who + " can't open issues on " + core.FeedbackRepo + ".", Rest: kept, Said: fe.HostWords()}
	}
	return core.FeedbackFailed{Why: core.FeedbackUnanswered, Bold: "The issue wasn't posted.",
		Rest: fmt.Sprintf(" GitHub didn't answer in %d s.", int(core.FeedbackPostLimit/time.Second)) + kept}
}

func (a *App) StateUnsaved() string {
	if a.unsaved == nil {
		return ""
	}
	if errors.Is(a.unsaved, syscall.ENOSPC) {
		return "the disk is full"
	}
	return said.Of(a.unsaved)
}

type shareFeedbackArgs struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Why   string `json:"why"`
}

func (a *App) shareFeedbackTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw []byte) (any, error) {
	var args shareFeedbackArgs
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	title := strings.TrimSpace(args.Title)
	switch {
	case title == "":
		return nil, errors.New("write the report's title")
	case utf8.RuneCountInString(title) > core.FeedbackTitleMax:
		return nil, fmt.Errorf("the title has %d characters: GitHub takes %d", utf8.RuneCountInString(title), core.FeedbackTitleMax)
	case strings.TrimSpace(args.Why) == "":
		return nil, errors.New("say why bento's makers should know, in one sentence the user reads on your card")
	}
	if n := utf8.RuneCountInString(args.Text); n > core.FeedbackBodyMax {
		return nil, fmt.Errorf("the text has %d characters: GitHub takes %d in one issue", n, core.FeedbackBodyMax)
	}
	var out any
	var err error
	if lerr := a.onLoop(ctx, func() {
		row := core.ApprovalItem{Kind: core.KindShareFeedback, Params: map[string]string{
			core.FeedbackParamTitle: title, core.FeedbackParamText: args.Text, core.GitParamWhy: strings.TrimSpace(args.Why)}}
		by, in, kind := a.feedbackCaller(caller.ID)
		row.Params[feedbackParamBy], row.Params[feedbackParamIn], row.Params[feedbackParamAgent] = by, in, string(kind)
		row.Params[feedbackParamPane] = string(caller.ID)
		out, err = a.stageBuilt(a.now(), caller, t, []core.ApprovalItem{row})
	}); lerr != nil {
		return nil, lerr
	}
	return out, err
}

const (
	feedbackParamBy    = "by"
	feedbackParamIn    = "in"
	feedbackParamAgent = "agent"
	feedbackParamPane  = "pane"
)

func (a *App) feedbackCaller(id core.ID) (by, in string, kind core.AgentKind) {
	if id == core.CallerConcierge {
		return "the Concierge", "", ""
	}
	ag, ok := a.State.AgentForPane(id)
	if !ok {
		return "an agent", "", ""
	}
	if _, wt, _, ok := a.State.Pane(id); ok {
		in = wt.Name
		if in == "" {
			in = wt.Branch
		}
	}
	return ag.Name, in, core.AgentKindOfName(ag.Name)
}

func (a *App) executeShareFeedback(it core.ApprovalItem, done rowDone) {
	p := it.Params
	ask := core.FeedbackToReview{Title: p[core.FeedbackParamTitle], Text: p[core.FeedbackParamText], By: p[feedbackParamBy], In: p[feedbackParamIn],
		Agent: core.AgentKind(p[feedbackParamAgent]), Pane: core.ID(p[feedbackParamPane])}
	if err := a.applyOne(a.now(), core.ReviewAgentFeedback{Ask: ask}); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Note: core.FeedbackReviewTook})
}
