package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type prDialog struct {
	prForm
	openPR   widget.Clickable
	run      actionRun
	copyCode widget.Clickable
	created  bool
}

type prText struct {
	title, body string
	at          time.Time
}

type prTextKey struct {
	wt     core.ID
	branch string
}

func (u *UI) keepPRText(d *dialogState) {
	wt, ok := u.worktreeByID(d.target)
	if !ok {
		return
	}
	key := prTextKey{wt: wt.ID, branch: wt.Branch}
	if d.pr.ship != nil {
		delete(u.review.kept.prs, key)
		return
	}
	title, body := d.pr.title.Text(), d.pr.body.Text()
	w := &d.pr.writer
	untouched := prUntouched(title, d.pr.info.Title, w.setTitle) && prUntouched(body, d.pr.info.Body, w.setBody)
	if d.pr.created || d.pr.info.Existing > 0 || untouched {
		delete(u.review.kept.prs, key)
		return
	}
	if u.review.kept.prs == nil {
		u.review.kept.prs = map[prTextKey]prText{}
	}
	u.review.kept.prs[key] = prText{title: title, body: body, at: u.now}
}

type prStash struct {
	dialog *dialogState
	commit bool
	back   widget.Clickable
}

func (u *UI) openCreatePR(wt core.Worktree) {
	if u.pulls == nil {
		return
	}
	if !u.pulls.GitHubAuth().LoggedIn {
		u.startLogin()
		return
	}
	u.dialog = &dialogState{kind: dialogCreatePR, target: wt.ID}
	d := u.dialog
	d.pr.init()
	if kept, ok := u.review.kept.prs[prTextKey{wt: wt.ID, branch: wt.Branch}]; ok {
		d.pr.title.SetText(kept.title)
		d.pr.body.SetText(kept.body)
		d.pr.writer.keptAt = kept.at
	}
	if u.bindShipPR(&d.pr.prForm, wt) {
		u.pollShipPR()
		d.pr.preview.preview = strings.TrimSpace(d.pr.body.Text()) != ""
	}
	if info, ok := u.pulls.CreatePRDefaults(wt.ID); ok {
		u.fillCreatePR(&d.pr.prForm, wt, info)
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
		d.pr.base.options = opts
	}
}

func (u *UI) stashPRDialog(commit bool) {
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
	wt, ok := u.worktreeByID(st.dialog.target)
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
		n := u.uncommitted(wt.ID)
		if n == 0 {
			u.restorePRDialog()
			return layout.Dimensions{}
		}
		detail = plural(n, "uncommitted file", "uncommitted files")
	} else if reviewed, total, ok := u.branchReviewed(wt); ok {
		detail = fmt.Sprintf("%d of %d files reviewed", reviewed, total)
	}
	return hbar(gtx, theme.TabHeight, theme.Selected, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.pr, 15, theme.Accent) }),
				hspace(8),
				layout.Rigid(u.area("create-pr:stash", u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Creating a pull request for "+wt.Branch).Layout)),
				hspace(10),
				layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &st.back, "btn:create-pr-back", "Back to Create Pull Request", true)
				}),
			)
		})
	})
}

func (u *UI) uncommitted(wt core.ID) int {
	if u.changes == nil {
		return 0
	}
	ch, ok := u.changes.Changes(wt)
	if !ok {
		return 0
	}
	return len(ch.Files)
}

func (u *UI) branchReviewed(wt core.Worktree) (reviewed, total int, ok bool) {
	if u.branches == nil {
		return 0, 0, false
	}
	ch, ok := u.branches.BranchChanges(wt.ID)
	if !ok {
		return 0, 0, false
	}
	for _, f := range ch.Files {
		if wt.Review.Mark(branchFileKey(f.Path), "") == core.Reviewed {
			reviewed++
		}
	}
	return reviewed, len(ch.Files), true
}

func (u *UI) fillCreatePR(f *prForm, wt core.Worktree, info github.CreatePRInfo) {
	f.info, f.loaded = info, true
	if f.title.Text() == "" {
		f.title.SetText(info.Title)
	}
	if f.body.Text() == "" {
		f.body.SetText(info.Body)
	}
	if f.baseTyped() {
		return
	}
	f.base.setText(info.Base)
	if b := prBase(wt.PR.Branch.Base); b != "" && b != wt.Branch {
		f.base.setText(b)
	}
}

func prBase(base string) string { return strings.TrimPrefix(base, "origin/") }

func (u *UI) openLoginDialog() {
	u.dialog = &dialogState{kind: dialogGitHubLogin}
}

func (u *UI) createPRBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	wt, _ := u.worktreeByID(d.target)
	info := d.pr.info
	if d.pr.openPR.Clicked(gtx) {
		u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: info.Existing})
		u.closeDialog()
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, fmt.Sprintf("%s already has pull request #%d.", wt.Branch, info.Existing)).Layout),
		vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, &d.pr.openPR, "create-pr:open-existing", fmt.Sprintf("Open #%d", info.Existing))
		}),
	)
}

func (u *UI) stackParent(wt core.ID, base string) (parent, top github.PR, why string, ok bool) {
	if u.pulls == nil {
		return github.PR{}, github.PR{}, "", false
	}
	list, ok := u.pulls.PullRequests(wt)
	if !ok || base == "" {
		return github.PR{}, github.PR{}, "", false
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
			why := fmt.Sprintf("#%d is not the top of its stack.", pr.Number)
			if top.Number > 0 {
				why = fmt.Sprintf("#%d is not the top of its stack, #%d is.", pr.Number, top.Number)
			}
			return pr, top, why, true
		}
		return pr, github.PR{}, "", true
	}
	return github.PR{}, github.PR{}, "", false
}

func (u *UI) stackRow(gtx layout.Context, f *prForm, wt core.ID) layout.Dimensions {
	parent, top, why, ok := u.stackParent(wt, strings.TrimSpace(f.base.ed.Text()))
	if !ok {
		return layout.Dimensions{}
	}
	if f.baseOnTop.Clicked(gtx) && top.HeadRef != "" {
		f.base.setText(top.HeadRef)
		return layout.Dimensions{}
	}
	if f.stackFor != parent.Number {
		f.stackFor, f.stack.Value = parent.Number, why == ""
	}
	label := fmt.Sprintf("Stack on #%d (%s)", parent.Number, parent.Title)
	return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why != "" {
					return u.area("create-pr:stack-disabled", u.label(theme.FontUI, theme.TextSize, theme.TextFaint, "☐ "+label).Layout)(gtx)
				}
				return u.checkbox("checkbox:pr-stack", &f.stack, label)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				note := "GitHub shows them as one stack and merges them bottom-up"
				if why != "" {
					note = why
				}
				return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
					l.MaxLines = 0
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.area("create-pr:stack-note:"+note, l.Layout)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if why == "" || top.HeadRef == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &f.baseOnTop, "create-pr:stack-base-on", fmt.Sprintf("Base on #%d", top.Number))
							})
						}),
					)
				})
			}),
		)
	})
}

func splitLogins(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if p = strings.TrimPrefix(strings.TrimSpace(p), "@"); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (u *UI) submitCreatePR() bool {
	d := u.dialog
	if d.pr.info.Existing > 0 {
		return true
	}
	if d.pr.blocked() != "" || d.pr.run.running() {
		return false
	}
	title := strings.TrimSpace(d.pr.title.Text())
	base := strings.TrimSpace(d.pr.base.ed.Text())
	if title == "" || base == "" {
		return false
	}
	stackOn := 0
	if parent, _, why, ok := u.stackParent(d.target, base); ok && why == "" && d.pr.stack.Value {
		stackOn = parent.Number
	}
	d.pr.run.startAt(u, u.now, core.CreatePR{
		WorktreeID: d.target, Base: base, Title: title, Body: strings.TrimSpace(d.pr.body.Text()),
		Draft: d.pr.draft.Value, Reviewers: d.pr.reviewerLogins(), Push: !d.pr.info.Pushed,
		StackOn: stackOn, Attachments: append([]string(nil), d.pr.writer.attachments...),
	})
	return false
}

func (u *UI) loginBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	if u.pulls == nil {
		u.closeDialog()
		return layout.Dimensions{}
	}
	st := u.pulls.GitHubAuth()
	if st.LoggedIn {
		u.closeDialog()
		return layout.Dimensions{}
	}
	if d.pr.copyCode.Clicked(gtx) && st.Device != nil {
		copyText(gtx, st.Device.UserCode)
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSize, theme.Text, "Enter this code on GitHub to let bento read and review pull requests. The token is kept in the Keychain.")
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		vspace(16),
	}
	switch {
	case st.Device != nil:
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, u.area("github-login:code", u.label(theme.FontMonoBold, theme.TextSizeDisplay, theme.Text, st.Device.UserCode).Layout))
			}),
			vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &d.pr.copyCode, "github-login:copy", "Copy code")
				})
			}),
			vspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				v := signInView{words: "Waiting for GitHub · " + st.Device.VerificationURI, ink: theme.TextDim, loading: true}
				return u.signInState(gtx, "github-login:waiting", v)
			}),
		)
	case st.Err != "":
		children = append(children, layout.Rigid(u.area("github-login:error", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, st.Err).Layout)))
	default:
		children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Asking GitHub for a code…").Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) submitLogin(gtx layout.Context) {
	st := u.pulls.GitHubAuth()
	if st.Device == nil {
		u.sink.Push(core.GitHubLogin{})
		return
	}
	copyText(gtx, st.Device.UserCode)
	u.pulls.OpenURL(st.Device.VerificationURI)
}

func (u *UI) worktreeByID(id core.ID) (core.Worktree, bool) {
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
	case dialogCreatePR:
		if d.pr.info.Existing > 0 {
			return []event.Tag{&d.cancel, &d.ok}
		}
		var targets []event.Tag
		for _, t := range d.pr.fieldTags() {
			targets = append(targets, t)
		}
		return append(targets, &d.cancel, &d.ok)
	case dialogGitHubLogin:
		return []event.Tag{&d.cancel, &d.ok}
	}
	return nil
}
