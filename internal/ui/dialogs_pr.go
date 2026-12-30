package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) keepPRText(d *dialogState) {
	wt, ok := u.WorktreeByID(d.target)
	if !ok {
		return
	}
	key := uiview.PrTextKey{Wt: wt.ID, Branch: wt.Branch}
	if d.pr.Ship != nil {
		delete(u.review.Kept.Prs, key)
		return
	}
	title, body := d.pr.Title.Text(), d.pr.Body.Text()
	w := &d.pr.Writer
	untouched := shipview.PrUntouched(title, d.pr.Info.Title, w.SetTitle) && shipview.PrUntouched(body, d.pr.Info.Body, w.SetBody)
	if d.pr.Created || d.pr.Info.Existing > 0 || untouched {
		delete(u.review.Kept.Prs, key)
		return
	}
	if u.review.Kept.Prs == nil {
		u.review.Kept.Prs = map[uiview.PrTextKey]uiview.PrText{}
	}
	u.review.Kept.Prs[key] = uiview.PrText{Title: title, Body: body, At: u.now}
}

type prStash struct {
	dialog *dialogState
	commit bool
	back   widget.Clickable
}

func (u *UI) OpenCreatePR(wt core.Worktree) {
	if u.pulls == nil {
		return
	}
	if !u.HostAuthOf(wt.ID).LoggedIn {
		u.StartSignIn(wt.ID)
		return
	}
	u.dialog = &dialogState{kind: uiview.DialogCreatePR, target: wt.ID, words: u.WordsOf(wt.ID)}
	d := u.dialog
	d.pr.Init()
	if kept, ok := u.review.Kept.Prs[uiview.PrTextKey{Wt: wt.ID, Branch: wt.Branch}]; ok {
		d.pr.Title.SetText(kept.Title)
		d.pr.Body.SetText(kept.Body)
		d.pr.Writer.KeptAt = kept.At
	}
	if u.BindShipPR(&d.pr.PrForm, wt) {
		u.PollShipPR()
		d.pr.Preview.Preview = strings.TrimSpace(d.pr.Body.Text()) != ""
	}
	if info, ok := u.pulls.CreatePRDefaults(wt.ID); ok {
		u.FillCreatePR(&d.pr.PrForm, wt, info)
	}
	if list, ok := u.pulls.PullRequests(wt.ID); ok {
		seen := map[string]bool{}
		opts := []string{}
		add := func(b string) {
			if b != "" && b != wt.Branch && !seen[b] {
				seen[b] = true
				opts = append(opts, b)
			}
		}
		add(list.Info.DefaultBranch)
		for _, pr := range list.PRs {
			add(pr.HeadRef)
		}
		d.pr.Base.Options = opts
	}
}

func (u *UI) StashPRDialog(commit bool) {
	u.prStash = &prStash{dialog: u.dialog, commit: commit}
	u.dialog = &dialogState{}
}

func (u *UI) restorePRDialog() {
	if u.prStash == nil {
		return
	}
	u.dialog = u.prStash.dialog
	u.dialog.focused = false
	u.prStash = nil
}

func (u *UI) prStashBar(gtx layout.Context) layout.Dimensions {
	st := u.prStash
	if st == nil {
		return layout.Dimensions{}
	}
	wt, ok := u.WorktreeByID(st.dialog.target)
	if !ok {
		u.prStash = nil
		return layout.Dimensions{}
	}
	if st.back.Clicked(gtx) {
		u.restorePRDialog()
		return layout.Dimensions{}
	}
	detail := ""
	if st.commit {
		n := u.Uncommitted(wt.ID)
		if n == 0 {
			u.restorePRDialog()
			return layout.Dimensions{}
		}
		detail = kit.Plural(n, "uncommitted file", "uncommitted files")
	} else if reviewed, total, ok := u.BranchReviewed(wt); ok {
		detail = fmt.Sprintf("%d of %d files reviewed", reviewed, total)
	}
	return kit.Hbar(gtx, theme.TabHeight, theme.Selected, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Pr, 15, theme.Accent)
				}),
				kit.Hspace(8),
				layout.Rigid(u.Area("create-pr:stash", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Creating a "+u.WordsOf(wt.ID).PR+" for "+wt.Branch).Layout)),
				kit.Hspace(10),
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &st.back, "btn:create-pr-back", "Back to Create "+u.WordsOf(wt.ID).PRTitle, true)
				}),
			)
		})
	})
}

func (u *UI) Uncommitted(wt core.ID) int {
	if u.changes == nil {
		return 0
	}
	ch, ok := u.changes.Changes(wt)
	if !ok {
		return 0
	}
	return len(ch.Files)
}

func (u *UI) BranchReviewed(wt core.Worktree) (reviewed, total int, ok bool) {
	if u.branches == nil {
		return 0, 0, false
	}
	ch, ok := u.branches.BranchChanges(wt.ID, core.BranchCommitted)
	if !ok {
		return 0, 0, false
	}
	src := uiview.FileSource{Branch: true, List: core.BranchCommitted}
	ins, _ := u.branches.BranchInsights(wt.ID, core.BranchCommitted)
	var marks uiview.TreeMarks
	marks.Read(wt, src, nil)
	for _, f := range ch.Files {
		if h := ins.Hashes[f.Path]; marks.Mark(f.Path, h, src.ContentOf(ch, f, h)) == core.Reviewed {
			reviewed++
		}
	}
	return reviewed, len(ch.Files), true
}

func (u *UI) FillCreatePR(f *shipview.PrForm, wt core.Worktree, info forge.CreatePRInfo) {
	f.Info, f.Loaded = info, true
	if f.Title.Text() == "" {
		f.Title.SetText(info.Title)
	}
	if f.Body.Text() == "" {
		f.Body.SetText(info.Body)
	}
	if f.BaseTyped() {
		return
	}
	f.Base.SetText(info.Base)
	if b := wt.PR.Branch.BaseBranch(); b != "" && b != wt.Branch {
		f.Base.SetText(b)
	}
}

func (u *UI) OpenLoginDialog() {
	u.dialog = &dialogState{kind: uiview.DialogGitHubLogin}
}

func (u *UI) noteLoginWindow() {
	open := u.dialog != nil && u.dialog.kind == uiview.DialogGitHubLogin
	if open == u.loginOpen || u.pulls == nil {
		return
	}
	u.loginOpen = open
	u.pulls.LoginShown(open)
}

func loginWhy() string {
	return oswords.Say("Enter this code on GitHub to sign bento in. GitHub asks to let bento reach your repositories, private ones too: bento reads, opens and merges pull requests there, and pushes where git on this Mac has no password. Agents never see the token; it stays in the Keychain until you sign out in Settings › GitHub.")
}

func more(n int, one, many string) string {
	if n == 1 {
		return "1 more " + one
	}
	return fmt.Sprint(n) + " more " + many
}

func codeLeft(now, expires time.Time) (string, time.Time) {
	left := expires.Sub(now)
	switch {
	case left <= 0:
		return "", time.Time{}
	case left < time.Minute:
		s := int((left + time.Second - 1) / time.Second)
		return "The code works for " + more(s, "second", "seconds") + ".", now.Add(left - time.Duration(s-1)*time.Second)
	}
	m := int((left + time.Minute - 1) / time.Minute)
	return "The code works for " + more(m, "minute", "minutes") + ".", now.Add(left - time.Duration(m-1)*time.Minute)
}

func (u *UI) createPRBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	wt, _ := u.WorktreeByID(d.target)
	info := d.pr.Info
	if d.pr.OpenPR.Clicked(gtx) {
		u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: info.Existing})
		u.CloseDialog()
		return layout.Dimensions{}
	}
	w := u.WordsOf(wt.ID)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, fmt.Sprintf("%s already has %s %s.", wt.Branch, w.PR, w.Ref(info.Existing))).Layout),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, &d.pr.OpenPR, "create-pr:open-existing", "Open "+w.Ref(info.Existing))
		}),
	)
}

func (u *UI) StackParent(wt core.ID, base string) (parent, top forge.PR, why string, ok bool) {
	base = strings.TrimPrefix(base, "origin/")
	if u.pulls == nil {
		return forge.PR{}, forge.PR{}, "", false
	}
	list, ok := u.pulls.PullRequests(wt)
	if !ok || base == "" {
		return forge.PR{}, forge.PR{}, "", false
	}
	for _, pr := range list.PRs {
		if pr.HeadRef != base {
			continue
		}
		if st := pr.Stack; st != nil && st.Position != st.Size {
			for _, o := range list.PRs {
				if o.Stack != nil && o.Stack.Number == st.Number && o.Stack.Position == st.Size {
					top = o
				}
			}
			w := u.WordsOf(wt)
			why := w.Ref(pr.Number) + " is not the top of its stack."
			if top.Number > 0 {
				why = w.Ref(pr.Number) + " is not the top of its stack, " + w.Ref(top.Number) + " is."
			}
			return pr, top, why, true
		}
		return pr, forge.PR{}, "", true
	}
	return forge.PR{}, forge.PR{}, "", false
}

func (u *UI) StackRow(gtx layout.Context, f *shipview.PrForm, wt core.ID) layout.Dimensions {
	parent, top, why, ok := u.StackParent(wt, strings.TrimSpace(f.Base.Ed.Text()))
	if !ok {
		return layout.Dimensions{}
	}
	if f.BaseOnTop.Clicked(gtx) && top.HeadRef != "" {
		f.Base.SetText(top.HeadRef)
		return layout.Dimensions{}
	}
	h := u.HostOf(wt)
	if ok, lacks := h.Can(forge.CanStackWrites); !ok {
		why, top = lacks, forge.PR{}
		f.Stack.Value = false
	}
	if f.StackFor != parent.Number {
		f.StackFor, f.Stack.Value = parent.Number, why == ""
	}
	label := fmt.Sprintf("Stack on %s (%s)", h.Words.Ref(parent.Number), parent.Title)
	return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why != "" {
					return u.Area("create-pr:stack-disabled", u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "☐ "+label).Layout)(gtx)
				}
				return u.Checkbox("checkbox:pr-stack", &f.Stack, label)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				note := "GitHub shows them as one stack and merges them bottom-up"
				if why != "" {
					note = why
				}
				return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
					l.MaxLines = 0
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Area("create-pr:stack-note:"+note, l.Layout)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if why == "" || top.HeadRef == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &f.BaseOnTop, "create-pr:stack-base-on", "Base on "+h.Words.Ref(top.Number))
							})
						}),
					)
				})
			}),
		)
	})
}

func (u *UI) submitCreatePR() bool {
	d := u.dialog
	if d.pr.Info.Existing > 0 {
		return true
	}
	if d.pr.Blocked() != "" || d.pr.Run.Running() {
		return false
	}
	title := strings.TrimSpace(d.pr.Title.Text())
	base := strings.TrimSpace(d.pr.Base.Ed.Text())
	if title == "" || base == "" {
		return false
	}
	stackOn := 0
	if parent, _, why, ok := u.StackParent(d.target, base); ok && why == "" && d.pr.Stack.Value {
		stackOn = parent.Number
	}
	d.pr.Run.StartAt(u, u.now, core.CreatePR{
		WorktreeID: d.target, Base: base, Title: title, Body: strings.TrimSpace(d.pr.Body.Text()),
		Draft: d.pr.Draft.Value, Reviewers: d.pr.ReviewerLogins(), Push: !d.pr.Info.Pushed,
		StackOn: stackOn, Attachments: append([]string(nil), d.pr.Writer.Attachments...),
	})
	return false
}

func (u *UI) loginBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	if u.pulls == nil {
		u.CloseDialog()
		return layout.Dimensions{}
	}
	st := u.pulls.GitHubAuth()
	if st.LoggedIn {
		u.CloseDialog()
		return layout.Dimensions{}
	}
	if d.pr.CopyCode.Clicked(gtx) && st.Device != nil {
		uiview.CopyText(gtx, st.Device.UserCode)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.Text, loginWhy())
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		kit.Vspace(16),
	}
	switch {
	case st.Device != nil:
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, u.Area("github-login:code", u.Label(theme.FontMonoBold, theme.TextSizeDisplay, theme.Text, st.Device.UserCode).Layout))
			}),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &d.pr.CopyCode, "github-login:copy", "Copy Code", false)
				})
			}),
			kit.Vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				v := uiview.SignInView{Words: "Waiting for GitHub · " + st.Device.VerificationURI, Ink: theme.TextDim, Loading: true}
				return u.SignInState(gtx, "github-login:waiting", v)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LoadLine(gtx, "github-login:wait", kit.Load{What: "GitHub is waiting for the code " + st.Device.UserCode + " at " + st.Device.VerificationURI})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				words, next := codeLeft(u.now, st.Expires)
				if words == "" {
					return layout.Dimensions{}
				}
				u.WakeAt(next)
				return layout.Center.Layout(gtx, u.Area("github-login:left", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout))
			}),
		)
	case st.Err != "":
		children = append(children, layout.Rigid(u.Area("github-login:error", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, st.Err).Layout)))
	default:
		children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Asking GitHub for a code…").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LoadLine(gtx, "github-login:code-wait", kit.Load{What: "GitHub is making a sign-in code", Op: "github/device-code"})
			}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) submitLogin(gtx layout.Context) {
	st := u.pulls.GitHubAuth()
	if st.Device == nil {
		u.sink.Push(core.GitHubLogin{})
		return
	}
	uiview.CopyText(gtx, st.Device.UserCode)
	u.pulls.OpenURL(st.Device.VerificationURI)
}

func (u *UI) WorktreeByID(id core.ID) (core.Worktree, bool) {
	for _, sp := range u.state.Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == id {
				return w, true
			}
		}
	}
	return core.Worktree{}, false
}

func (d *dialogState) prFocusTargets() []event.Tag {
	switch d.kind {
	case uiview.DialogCreatePR:
		if d.pr.Info.Existing > 0 {
			return []event.Tag{&d.cancel, &d.ok}
		}
		var targets []event.Tag
		for _, t := range d.pr.FieldTags() {
			targets = append(targets, t)
		}
		return append(targets, &d.cancel, &d.ok)
	case uiview.DialogGitHubLogin:
		return []event.Tag{&d.cancel, &d.ok}
	}
	return nil
}
