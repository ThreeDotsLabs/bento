package settingsview

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

type accountStand struct {
	words            string
	bad              bool
	title, text, raw string
	button, off      string
	do               core.Command
	edit             bool
	test             bool
}

func (s accountStand) ink() kit.Colour {
	switch {
	case s.bad:
		return StateBad()
	case s.title != "":
		return StateWaits()
	}
	return StateFine()
}

func (u *SettingsView) accountStandOf(a core.Account) accountStand {
	if a.SignsInItself() {
		if s := u.signInStand(a); s.words != "" {
			return s
		}
	}
	if u.AccountsSrc() != nil {
		if t, ok := u.stateTest(a); ok && !t.Running && !t.OK {
			words := "Its last test failed"
			switch a.Way {
			case core.WayScript:
				words = "Its key script failed"
			case core.WayFile:
				words = "Its key file can't be used"
			case core.WayEnv:
				words = "Its variable can't be used"
			}
			s := accountStand{words: words, bad: true, title: words, raw: t.Line, test: true}
			if a.Kind != core.AccountPlan && a.Way != core.WayTerminal {
				s.button, s.edit = "Edit…", true
			}
			return s
		}
	}
	return u.limitStand(a)
}

func (u *SettingsView) signInStand(a core.Account) accountStand {
	st := u.State()
	signedIn, read := false, false
	for _, r := range st.SignInRows(a.ID) {
		l := SignInRowLookOf(st, a, r)
		signedIn, read = signedIn || r.SignedIn(), read || r.Read
		if l.Tone != toneBad {
			continue
		}
		words, _, _ := l.State()
		s := accountStand{words: words, bad: true, off: l.Off}
		where := "on " + r.Words
		if r.Place == core.SignInSandboxes {
			where = "for this Mac's sandboxes"
		}
		switch {
		case r.Differs:
			s.words = "Another person's sign-in"
			s.title, s.text = l.Email+" is signed in "+where, "This account is "+r.Want+"'s."
		case len(r.Waiting) > 0:
			s.title = words + " " + where
			s.text = waitingWords(st, r.Waiting) + " for it."
			s.button, s.do = l.Button, core.SignInPlan{Account: a.ID, Place: r.Place, Asker: core.AskedInSettings}
		default:
			s.title, s.text = words+" "+where, l.Sub
			s.button, s.do = l.Button, core.SignInPlan{Account: a.ID, Place: r.Place, Asker: core.AskedInSettings}
			if l.Button == "Try Again" {
				s.do = core.ReadPlanSignIn{Account: a.ID, Place: r.Place}
			}
		}
		if l.Off != "" {
			s.text = l.Sub
		}
		return s
	}
	if signedIn || !read {
		return accountStand{}
	}
	return accountStand{words: "Not signed in"}
}

func (u *SettingsView) limitStand(a core.Account) accountStand {
	now := u.Now()
	shown := core.UsageSnapshot{Limits: u.State().AccountMeter(a.ID).Limits}.Visible(core.UsagePrefs{Compact: true}, now)
	i := slices.IndexFunc(shown, func(l core.UsageLimit) bool { return l.Percent >= 100 })
	if i < 0 {
		return accountStand{}
	}
	l := shown[i]
	name := map[string]string{"session": "5-hour limit", "weekly_all": "weekly limit"}[l.Kind]
	if name == "" {
		name = l.Label() + " limit"
	}
	s := accountStand{words: "At its " + name, title: "At its " + name, text: "Its agents are refused until it resets."}
	if !l.ResetsAt.IsZero() {
		s.words += " until " + usage.ResetShort(l.ResetsAt, now)
		s.text = "Its agents are refused until " + usage.ResetShort(l.ResetsAt, now) + "."
	}
	return s
}

func (u *SettingsView) accountsLead() (string, kit.Colour) {
	bad, waits, n := 0, 0, 0
	for _, kind := range u.AccountGroups() {
		for _, a := range u.accountsOf(kind) {
			n++
			switch s := u.accountStandOf(a); {
			case s.bad:
				bad++
			case s.title != "":
				waits++
			}
		}
	}
	return NeedYouLead(bad, waits, n, "account", "accounts")
}

func (u *SettingsView) accountNotice(a core.Account) layout.Widget {
	s := u.accountStandOf(a)
	if s.title == "" {
		return nil
	}
	p := &u.Settings.acc
	kind := kit.NoticeWaits
	if s.bad {
		kind = kit.NoticeBad
	}
	n := kit.Notice{ID: "account-notice", Kind: kind, Title: s.title, Text: s.text, Raw: s.raw}
	if s.button != "" {
		n.Actions = func(gtx layout.Context) layout.Dimensions {
			if s.off != "" {
				return u.DisabledRowButton(gtx, "btn:account-mend", s.button, s.off)
			}
			if p.mend.Clicked(gtx) && !u.HeldInProposal() {
				if s.edit {
					u.openEditAccount(a, false)
					return layout.Dimensions{}
				}
				if err := u.dispatchNow(s.do); err != nil {
					p.err = err.Error()
				}
			}
			return u.RowPrimaryButton(gtx, &p.mend, "btn:account-mend", s.button)
		}
	}
	if !s.test {
		return func(gtx layout.Context) layout.Dimensions { return u.NoticeView(gtx, n) }
	}
	id := "account-status:" + string(a.ID)
	if t, ok := u.stateTest(a); ok && TestOutputShown(t) && u.testOutputOpens() {
		n.More = func(gtx layout.Context) layout.Dimensions { return u.testOutputLink(gtx, id, 0, a, t) }
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions { return u.NoticeView(gtx, n) })
}

func (u *SettingsView) signInTile(place core.SignInPlace) layout.Widget {
	switch {
	case place == core.SignInThisMac:
		return u.IconMark("laptop")
	case place == core.SignInSandboxes:
		return u.IconMark("cube")
	}
	return u.IconMark("hard-drives")
}

func (u *SettingsView) testedWords(t core.AccountTest) string {
	if t.At.IsZero() {
		return t.Line
	}
	ago := uiview.Ago(u.Now(), t.At)
	if ago == "" {
		ago = "just now"
	}
	return strings.TrimSuffix(t.Line, ".") + ", " + ago
}
