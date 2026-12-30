package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

const starCountWait = 2 * time.Second

type starrer interface {
	Star(ctx context.Context, repo string) error
	Unstar(ctx context.Context, repo string) error
	StarCount(ctx context.Context, repo string) (int, error)
}

func (a *App) starClient(token string) (starrer, bool) {
	s, ok := a.client(token).(starrer)
	return s, ok
}

func (a *App) workLanded(now time.Time) {
	if !a.State.Settings.StarAsk.Due(now) {
		return
	}
	a.makeStarAsk(false, func(n core.Notice) { a.apply(a.now(), core.OfferStarAsk{Notice: n}) })
}

func (a *App) askForStar() {
	a.makeStarAsk(true, func(n core.Notice) {
		a.apply(a.now(), core.AddNotice{Notice: n})
		a.countStarShown()
	})
}

func (a *App) countStar(f func(*reportpb.Usage)) { a.Analytics.CountBy(analytics.You, f) }

func (a *App) countStarShown() { a.countStar(func(u *reportpb.Usage) { u.StarAsk.Shown++ }) }

func (a *App) countStarAnswer(ans core.StarAnswer) {
	a.countStar(func(u *reportpb.Usage) {
		switch ans {
		case core.StarAnswerStarred:
			u.StarAsk.Starred++
		case core.StarAnswerOpened:
			u.StarAsk.Opened++
		case core.StarAnswerAlready:
			u.StarAsk.Already++
		case core.StarAnswerNo:
			u.StarAsk.No++
		case core.StarAnswerNone:
			u.StarAsk.Undone++
		}
	})
}

func (a *App) makeStarAsk(byHand bool, then func(core.Notice)) {
	auth := a.GitHubAuth()
	token := a.currentToken()
	c, ok := a.starClient("")
	if !ok {
		return
	}

	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), starCountWait)
		n, err := c.StarCount(ctx, core.StarRepo)
		cancel()
		a.post(func() {
			if errors.Is(err, github.ErrNotPublic) {
				if byHand {
					now := a.now()
					a.apply(now, core.AddNotice{Notice: starLine(core.StarRepo+" isn't public yet: there is nothing to star", now)})
				}
				return
			}
			count := ""
			if err == nil {
				count = starCountWords(n)
			}
			then(starNotice(auth, token != "", a.tokenWords(auth.Source), count))
		})
	})
}

func starNotice(auth forge.AuthState, token bool, source, count string) core.Notice {
	body := "If bento saves you time, star it on GitHub so others can find it.\n\n"
	signed := token && auth.LoggedIn && auth.Login != ""
	primary := core.NoticeAction{Label: "★ Star on GitHub ↗", Cmd: core.OpenStarPage{}, Count: count, Lead: true}
	if signed {
		body += "Stars " + core.StarRepo + " from your GitHub account @" + auth.Login + " (" + source + "). Stars are public: on your profile and on the repository's page."
		primary = core.NoticeAction{Label: "★ Star as @" + auth.Login, Cmd: core.StarBento{}, Count: count, Lead: true}
	} else {
		body += "You aren't signed in to GitHub in bento: this opens github.com/" + core.StarRepo + " in your browser. Stars are public."
	}
	acts := []core.NoticeAction{
		primary,
		{Label: "Already Starred", Cmd: core.StarAnswered{Answer: core.StarAnswerAlready}, Beside: true},
	}
	if signed {
		acts = append(acts, core.NoticeAction{Label: "Open on GitHub ↗", Cmd: core.OpenStarPage{}, InDots: true})
	}
	acts = append(acts, core.NoticeAction{Label: "No Thanks", Cmd: core.StarAnswered{Answer: core.StarAnswerNo}, InDots: true})
	return core.Notice{Kind: core.StarAskKind, Title: "From Robert and Miłosz, who make bento", Body: body,
		Info: true, Asks: true, Actions: acts}
}

func starCountWords(n int) string {
	switch {
	case n >= 1000000:
		return strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64) + "m"
	case n >= 10000:
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1000, 'f', 1, 64), ".0") + "k"
	case n >= 1000:
		return strconv.Itoa(n/1000) + "," + fmt.Sprintf("%03d", n%1000)
	}
	return strconv.Itoa(n)
}

func (a *App) tokenWords(src forge.TokenSource) string {
	switch src {
	case forge.SourceEnv:
		if a.Files.Getenv("GH_TOKEN") != "" {
			return "GH_TOKEN"
		}
		return "GITHUB_TOKEN"
	case forge.SourceGH:
		return "gh's sign-in"
	}
	return "bento's sign-in"
}

func (a *App) tokenSentence(src forge.TokenSource) string {
	if src == forge.SourceEnv {
		return "The GitHub token in " + a.tokenWords(src)
	}
	return a.tokenWords(src)
}

func (a *App) star(now time.Time) {
	auth := a.GitHubAuth()
	c, ok := a.starClient(a.currentToken())
	if !ok || a.currentToken() == "" {
		a.apply(now, core.OpenStarPage{})
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := c.Star(ctx, core.StarRepo)
		cancel()
		a.post(func() {
			now := a.now()
			var fe *forge.Error
			switch {
			case err == nil:
				a.apply(now, core.StarAnswered{Answer: core.StarAnswerStarred}, core.AddNotice{Notice: core.Notice{
					Kind: core.StarDoneKind, Title: "Starred bento as @" + auth.Login, Info: true, Until: now.Add(DoneNoticeFor),
					Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.UnstarBento{}}}}})
			case errors.Is(err, forge.ErrUnauthorized):
				a.apply(now, core.OpenStarPage{}, core.AddNotice{Notice: starLine(a.tokenSentence(auth.Source)+" has expired, so the page opened in your browser", now)})
			case errors.As(err, &fe) && fe.Status == 403:
				a.apply(now, core.OpenStarPage{}, core.AddNotice{Notice: starLine(a.tokenSentence(auth.Source)+" can't star repositories, so the page opened in your browser", now)})
			default:
				a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.StarDoneKind, Title: "Couldn't reach GitHub",
					Body:  "Nothing was starred on " + core.StarRepo + ". Retry when you're online; Help › Star bento on GitHub… stays.",
					Retry: core.StarBento{}}})
			}
		})
	})
}

func starLine(words string, now time.Time) core.Notice {
	return core.Notice{Kind: core.StarDoneKind, Title: words, Until: now.Add(DoneNoticeFor), Info: true, Line: core.NoticeLinePlain}
}

func (a *App) unstar(now time.Time) {
	c, ok := a.starClient(a.currentToken())
	if !ok {
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := c.Unstar(ctx, core.StarRepo)
		cancel()
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.StarDoneKind, Title: "Couldn't remove the star",
					Body: hostSentence("GitHub didn't answer", err) + " It stays on github.com/" + core.StarRepo + "."}})
				return
			}
			a.apply(now, core.StarAnswered{Answer: core.StarAnswerNone})
		})
	})
}

func (a *App) starTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw []byte) (any, error) {
	var args struct {
		Why string `json:"why"`
		Ref string `json:"ref"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	var out any
	var err error
	if lerr := a.onLoop(ctx, func() {
		auth := a.GitHubAuth()
		if !auth.LoggedIn || auth.Login == "" || a.currentToken() == "" {
			err = errors.New("bento isn't signed in to GitHub: the user can star it in their browser from Help › Star bento on GitHub…")
			return
		}
		row := core.ApprovalItem{Kind: core.KindStarBento, Replaces: strings.TrimSpace(args.Ref), Params: map[string]string{
			core.ParamRepo: core.StarRepo, core.StarParamLogin: auth.Login}}
		if why := strings.TrimSpace(args.Why); why != "" {
			row.Params[core.GitParamWhy] = why
		}
		out, err = a.stageBuilt(a.now(), caller, t, []core.ApprovalItem{row})
	}); lerr != nil {
		return nil, lerr
	}
	return out, err
}

func (a *App) executeStar(it core.ApprovalItem, done rowDone) {
	c, ok := a.starClient(a.currentToken())
	if !ok || a.currentToken() == "" {
		done.onErr(errors.New("bento isn't signed in to GitHub any more"))
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := c.Star(ctx, core.StarRepo)
		cancel()
		a.post(func() {
			if err != nil {
				done.onErr(err)
				return
			}
			a.apply(a.now(), core.StarAnswered{Answer: core.StarAnswerStarred})
			done(rowResult{Note: "starred " + core.StarRepo + " as @" + it.Param(core.StarParamLogin)})
		})
	})
}
