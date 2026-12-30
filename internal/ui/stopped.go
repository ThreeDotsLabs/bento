package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) StopOf(card core.ApprovalCard, num func(core.ApprovalItem) int) (uiview.StopView, bool) {
	f, ok := card.Failed()
	if !ok || card.State != core.CardDone {
		return uiview.StopView{}, false
	}
	v := uiview.StopView{Row: f.Item, N: num(f.Item)}
	v.Words, v.Where = card.StopWords(v.N), card.StopWhere(v.N)
	mark := core.StepMark(v.N)
	var why []string
	fixing := false
	if ag, ok := u.state.AgentForPane(card.Caller); ok && card.Delivered && ag.Status == core.Working {
		fixing = true
		v.Words = "Stopped at " + mark + " " + core.StepWord(f.Item) + ". " + u.CardCallee(card) + " is fixing it."
		if a := strings.TrimSpace(ag.Activity); a != "" {
			v.Words = "Stopped at " + mark + " " + core.StepWord(f.Item) + ". " + u.CardCallee(card) + " is fixing " + mark + ": " + strings.TrimSuffix(a, ".") + "."
		}
		v.Where = v.Words
	}
	v.Retry = !f.Item.NoRetry
	u.stopWay(card, f.Item, &v)
	if v.WayLine != "" {
		why = append(why, v.WayLine)
	}
	if fixing {
		_, no := card.CanSkip(f.Item.ID)
		v.Skip = no == ""
		if v.Skip {
			v.SkipLabel = "Skip " + mark + " and Go On"
		}
		return v, true
	}
	if !v.Retry {
		why = append(why, uiview.UpperFirst(strings.TrimSuffix(strings.TrimPrefix(kit.CmpOr(f.Item.RetryWhy, "trying again would fail the same way"), "Retry is hidden: "), "."))+".")
	}
	if ok, _ := card.CanSkip(f.Item.ID); ok {
		v.Skip, v.SkipLabel = true, "Skip "+mark+" and Go On"
	}
	v.Why = strings.Join(why, " ")
	return v, true
}

func (u *UI) stopWay(card core.ApprovalCard, it core.ApprovalItem, v *uiview.StopView) {
	wt := shipview.RowWorktree(card, it)
	if wt == "" {
		return
	}
	switch it.Way {
	case core.StopWaySignIn:
		auth := u.HostAuthOf(wt)
		if auth.LoggedIn {
			if it.Kind == core.KindPush {
				v.WayLine = "Retry pushes with bento's GitHub sign-in."
			}
			return
		}
		in := u.CardSignIn(wt)
		v.WayName, v.WayLabel, v.WayLine = "sign-in", in.Label, in.Line
		if v.WayLine == "" && !strings.Contains(it.Error, auth.Err) {
			v.WayLine = auth.Err
		}
		v.Do = func() {
			u.signInRetries = slices.DeleteFunc(u.signInRetries, func(r signInRetry) bool { return r.card == card.ID })
			if in.Running {
				in.Do()
				return
			}
			u.signInRetries = append(u.signInRetries, signInRetry{card: card.ID, item: it.ID, wt: wt, until: u.now.Add(signInRetryFor)})
			in.Do()
		}
	case core.StopWaySSO:
		if page := it.SSOPage(); page != "" && u.Pulls() != nil {
			v.WayName, v.WayLabel = "sso", ssoLabel
			v.Do = func() { u.Pulls().OpenURL(page) }
		}
	case core.StopWayTerminal:
		v.WayName, v.WayLabel = "terminal", "Run in Terminal"
		v.Do = func() { u.sink.Push(core.PushInTerminal{WorktreeID: wt}) }
	}
}

type signInRetry struct {
	card, item, wt core.ID
	until          time.Time
}

const signInRetryFor = 15 * time.Minute

func (u *UI) BackOnceSignedIn(wt core.ID) { u.backOnSignIn = wt }

func (u *UI) goOnSignedIn(now time.Time) {
	if u.backOnSignIn != "" {
		switch {
		case !u.SettingsOpen():
			u.backOnSignIn = ""
		case u.HostAuthOf(u.backOnSignIn).LoggedIn:
			u.backOnSignIn = ""
			u.CloseDialog()
		}
	}
	u.signInRetries = slices.DeleteFunc(u.signInRetries, func(r signInRetry) bool {
		card, ok := u.state.Card(r.card)
		if !ok || now.After(r.until) {
			return true
		}
		f, failed := card.Failed()
		if !failed || f.Item.ID != r.item || card.State != core.CardDone {
			return true
		}
		if !u.HostAuthOf(r.wt).LoggedIn {
			return uiview.OnGitHub(u.WordsOf(r.wt)) && u.dialog.kind != uiview.DialogGitHubLogin
		}
		u.sink.Push(core.RetryCardFrom{CardID: r.card, ItemID: r.item, At: now})
		return true
	})
}

func cardStepNumber(card core.ApprovalCard) func(core.ApprovalItem) int {
	return func(it core.ApprovalItem) int {
		n := 0
		for _, o := range card.Items {
			if o.Result == core.ResultRejected {
				continue
			}
			n++
			if o.ID == it.ID {
				return n
			}
		}
		return n
	}
}
