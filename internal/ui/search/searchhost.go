package search

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	NumberQuiet   = 300 * time.Millisecond
	hostRowsShown = 6
	titleLetters  = 3
	listOld       = 5 * time.Minute
)

type HostAsks struct {
	TypedAt time.Time
	asked   map[string]bool
	Waits   bool
	titles  map[core.ID]*spaceTitles
}

func (h *HostAsks) Typed(at time.Time) { h.TypedAt, h.asked = at, nil }

type HostItem struct {
	Number        int
	Pull          bool
	Title         string
	URL           string
	Repo          forge.Repo
	Head          string
	OnRepo        bool
	detail, right string
	at            hostSpace
}

func (i HostItem) Ref() string {
	if i.Pull {
		return i.at.view.Words.Ref(i.Number)
	}
	return fmt.Sprintf("#%d", i.Number)
}

type hostGap struct {
	title, why, right string
	opens             string
	reading           bool
}

type hostSpace struct {
	known bool
	sp    core.Space
	wt    core.Worktree
	list  forge.PRList
	view  forge.HostView
}

func (u *Search) hostSpaceOf(sp core.Space, known bool) (hostSpace, bool) {
	if u.Pulls() == nil || len(sp.Worktrees) == 0 {
		return hostSpace{}, false
	}
	h := hostSpace{known: known, sp: sp, wt: sp.Worktrees[0]}
	if i := slices.IndexFunc(sp.Worktrees, func(w core.Worktree) bool { return w.ID == u.State().ActiveWorktreeID }); i >= 0 {
		h.wt = sp.Worktrees[i]
	}
	if known {
		h.list, _ = u.Pulls().KnownPullRequests(h.wt.ID)
	} else {
		h.list, _ = u.Pulls().PullRequests(h.wt.ID)
	}
	h.view = u.Pulls().Host(h.wt.ID)
	if h.list.Repo.Kind == forge.KindUnknown {
		h.list.Repo.Kind = h.view.Kind
	}
	return h, true
}

func (u *Search) hostSpaces(name string, said bool) []hostSpace {
	var out []hostSpace
	add := func(sp core.Space, known bool) {
		h, ok := u.hostSpaceOf(sp, known)
		if !ok || slices.ContainsFunc(out, func(o hostSpace) bool {
			return o.sp.ID == sp.ID || h.list.Repo.Owner != "" && strings.EqualFold(o.list.Repo.URL(), h.list.Repo.URL())
		}) {
			return
		}
		out = append(out, h)
	}
	if sp, ok := u.State().SpaceByName(name); ok && name != "" {
		add(sp, false)
	}
	if !said {
		for i := range u.State().Spaces {
			add(u.State().Spaces[i], true)
		}
	}
	return out
}

func (u *Search) NoCodeHost(sp core.Space, wt core.ID) string {
	if sp.NoGit || u.Pulls() != nil && u.Pulls().HostState(wt).NoPRs() {
		return sp.Name + " has no GitHub or GitLab repository"
	}
	return ""
}

func (u *Search) issues(h hostSpace) (forge.IssueList, string) {
	if u.NoCodeHost(h.sp, h.wt.ID) != "" || !uiview.HostAuthOf(u.Pulls(), h.wt.ID).LoggedIn || h.list.Repo.Owner == "" {
		return forge.IssueList{}, ""
	}
	if h.known {
		return u.Pulls().KnownIssues(h.wt.ID, forge.IssuesOpen)
	}
	return u.Pulls().Issues(h.wt.ID, forge.IssuesOpen)
}

func (u *Search) listAge(h hostSpace, failed bool, at time.Time) string {
	if at.IsZero() || !failed && !(h.known && u.Now().Sub(at) > listOld) {
		return ""
	}
	return "list read " + uiview.Ago(u.Now(), at)
}

func joined(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

func (u *Search) pullItem(h hostSpace, pr forge.PR) HostItem {
	state := "open"
	if pr.Draft {
		state = "draft"
	}
	return HostItem{
		Number: pr.Number, Pull: true, Title: pr.Title, URL: pr.URL, Repo: h.list.Repo, Head: pr.HeadRef,
		OnRepo: pr.HeadOwner == "" || strings.EqualFold(pr.HeadOwner, h.list.Repo.Owner),
		detail: joined(state, lowerFirst(u.ChecksWords(pr))),
		right:  joined(h.view.Words.PR, h.sp.Name, u.listAge(h, h.list.Err != "", h.list.ListedAt)), at: h,
	}
}

func (u *Search) issueItem(h hostSpace, is forge.IssueSummary, list forge.IssueList, failed bool) HostItem {
	return HostItem{Number: is.Number, Title: is.Title, URL: is.URL, Repo: h.list.Repo, detail: "open",
		right: joined("issue", h.sp.Name, u.listAge(h, failed, list.ListedAt)), at: h}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func (u *Search) listed(h hostSpace, number int, pulls, issues bool) []HostItem {
	var out []HostItem
	if pulls {
		for _, pr := range h.list.PRs {
			if pr.Number == number {
				out = append(out, u.pullItem(h, pr))
			}
		}
	}
	if issues {
		list, err := u.issues(h)
		for _, is := range list.Issues {
			if is.Number == number {
				out = append(out, u.issueItem(h, is, list, failedRead(err)))
			}
		}
	}
	return out
}

func failedRead(err string) bool { return err != "" && err != "reading" }

func wanted(gitlab bool, c localcmd.Call) (pulls, issues bool) {
	if !gitlab {
		return true, true
	}
	return c.Of == localcmd.OfPullRequest || c.Of == "" && !c.Hash, c.Of != localcmd.OfPullRequest
}

func (u *Search) number(h hostSpace, c localcmd.Call) (items []HostItem, gaps []hostGap) {
	gitlab := h.view.IsGitLab()
	pulls, issues := wanted(gitlab, c)
	if !gitlab {
		if items = u.listed(h, c.Number, true, true); len(items) > 0 {
			return items, nil
		}
		it, gap := u.readNumber(h, c.Number, false, fmt.Sprintf("no pull request or issue #%d in %s", c.Number, h.sp.Name))
		if gap.title != "" {
			return nil, []hostGap{gap}
		}
		return []HostItem{it}, nil
	}
	missing := 0
	for _, pull := range []bool{true, false} {
		if pull && !pulls || !pull && !issues {
			continue
		}
		if on := u.listed(h, c.Number, pull, !pull); len(on) > 0 {
			items = append(items, on...)
			continue
		}
		what := fmt.Sprintf("no issue #%d in %s", c.Number, h.sp.Name)
		if pull {
			what = fmt.Sprintf("no merge request !%d in %s", c.Number, h.sp.Name)
		}
		it, gap := u.readNumber(h, c.Number, pull, what)
		switch {
		case gap.title == "":
			items = append(items, it)
		case gap.why == what:
			missing++
			gaps = append(gaps, gap)
		default:
			gaps = append(gaps, gap)
		}
	}
	if missing == 2 {
		return nil, []hostGap{{title: fmt.Sprint(c.Number), why: fmt.Sprintf("no merge request or issue %d in %s", c.Number, h.sp.Name)}}
	}
	if len(items)+len(gaps) > missing && missing > 0 {
		gaps = slices.DeleteFunc(gaps, func(g hostGap) bool { return strings.HasPrefix(g.why, "no ") })
	} else if len(gaps) == 2 && gaps[0].why == gaps[1].why {
		gaps = gaps[:1]
	}
	return items, gaps
}

func (u *Search) readNumber(h hostSpace, number int, pull bool, none string) (HostItem, hostGap) {
	gap := hostGap{title: fmt.Sprintf("#%d", number), right: h.sp.Name}
	if pull {
		gap.title = fmt.Sprintf("!%d", number)
	}
	if why := u.NoCodeHost(h.sp, h.wt.ID); why != "" {
		gap.why, gap.right = why, ""
		return HostItem{}, gap
	}
	host := h.list.Repo.Host
	if host == "" {
		host = h.view.Host
	}
	switch auth := uiview.HostAuthOf(u.Pulls(), h.wt.ID); {
	case auth.Checked && !auth.LoggedIn:
		gap.why, gap.opens = "not signed in to "+h.view.Words.Site, h.view.Words.PRsTitle
		return HostItem{}, gap
	case h.list.Repo.Owner == "" && h.list.Err != "":
		gap.why = h.list.Err
		return HostItem{}, gap
	}
	read, ok := u.Pulls().Numbered(h.wt.ID, number, pull)
	if h.list.Repo.Owner != "" {
		u.askNumber(h, number, pull)
	}
	switch {
	case !ok || read.Reading:
		gap.why, gap.reading = "reading from "+host+"…", true
	case read.None:
		gap.why, gap.right = none, ""
	case read.Unreached:
		gap.why, gap.right = joined("could not reach "+host, u.listAge(h, true, h.list.ListedAt)), ""
	case read.Err != "":
		gap.why = read.Err
	default:
		it := read.Item
		kind := "issue"
		if it.Pull {
			kind = h.view.Words.PR
		}
		return HostItem{Number: it.Number, Pull: it.Pull, Title: it.Title, URL: it.URL, Repo: h.list.Repo, Head: it.Head,
			OnRepo: it.Pull && strings.EqualFold(it.HeadRepo, h.list.Repo.String()),
			detail: joined(numberedState(it, u.Now()), "read "+uiview.Ago(u.Now(), read.At)+" from "+host),
			right:  joined(kind, h.sp.Name), at: h}, hostGap{}
	}
	return HostItem{}, gap
}

func (u *Search) askNumber(h hostSpace, number int, pull bool) {
	asks := &u.SearchRef().Asks
	key := fmt.Sprint(h.sp.ID, number, pull)
	if asks.asked[key] {
		return
	}
	if u.Now().Sub(asks.TypedAt) < NumberQuiet {
		asks.Waits = true
		return
	}
	if asks.asked == nil {
		asks.asked = map[string]bool{}
	}
	asks.asked[key] = true
	u.Pulls().ReadNumber(h.wt.ID, number, pull)
}

func numberedState(it forge.Numbered, now time.Time) string {
	state := strings.ToLower(it.State)
	switch {
	case it.State == forge.StateOpen && it.Draft:
		return "draft"
	case it.State == forge.StateOpen || it.Closed.IsZero():
		return state
	}
	return state + " " + longAgo(now.Sub(it.Closed))
}

func longAgo(d time.Duration) string {
	const day = 24 * time.Hour
	for _, s := range []struct {
		of        time.Duration
		one, many string
	}{{365 * day, "a year", "years"}, {30 * day, "a month", "months"}, {7 * day, "a week", "weeks"}, {day, "a day", "days"}, {time.Hour, "an hour", "hours"}, {time.Minute, "a minute", "minutes"}} {
		switch n := int(d / s.of); {
		case n == 1:
			return s.one + " ago"
		case n > 1:
			return fmt.Sprintf("%d %s ago", n, s.many)
		}
	}
	return "just now"
}

func (u *Search) findItems(sentence string, r localcmd.Result) []SearchItem {
	c := r.Call
	said := slices.ContainsFunc(r.Spans, func(s localcmd.Span) bool { return s.Kind == localcmd.SpanSpace })
	spaces := u.hostSpaces(c.Space, said)
	if len(spaces) == 0 {
		return nil
	}
	if c.Number == 0 {
		rows := u.titleRows(sentence, c.Title, c.Of, spaces)
		if len(rows) == 0 {
			what := spaces[0].view.Words.PR
			if c.Of == localcmd.OfIssue {
				what = "issue"
			}
			why := u.NoCodeHost(spaces[0].sp, spaces[0].wt.ID)
			if why == "" {
				why = fmt.Sprintf("no open %s like %q", what, c.Title)
			}
			return []SearchItem{{Kind: SearchHost, Id: "command:problem", Title: upperFirst(what), Detail: why, Sentence: sentence, Off: true}}
		}
		return rows
	}
	if u.SearchRef().Tab == FilterAll && c.Of == "" && !c.Hash {
		return nil
	}
	var rows []SearchItem
	for i, h := range spaces {
		if i > 0 {
			pulls, issues := wanted(h.view.IsGitLab(), c)
			for _, it := range u.listed(h, c.Number, pulls, issues) {
				if len(rows) < hostRowsShown {
					rows = append(rows, u.hostRow(sentence, it, true))
				}
			}
			continue
		}
		items, gaps := u.number(h, c)
		for _, it := range items {
			rows = append(rows, u.hostRow(sentence, it, true))
		}
		for _, g := range gaps {
			rows = append(rows, u.gapRow(sentence, g, len(rows)))
		}
	}
	return rows
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (u *Search) gapRow(sentence string, g hostGap, n int) SearchItem {
	it := SearchItem{Kind: SearchHost, Id: "command:problem", Title: g.title, Detail: g.why, Right: g.right, Sentence: sentence, Off: true}
	if n > 0 {
		it.Id = "command:problem:" + g.title
	}
	if g.opens != "" {
		it.Id, it.Off, it.Right = "command:sign-in", false, joined(g.right, "opens "+g.opens)
		it.Runs = []func(){func() { u.ShowToolWindow(uiview.TwPulls) }}
	}
	return it
}

func (u *Search) hostRow(sentence string, h HostItem, sentenceRead bool) SearchItem {
	kind := "issue"
	if h.Pull {
		kind = "pr"
	}
	it := SearchItem{Kind: SearchHost, Id: fmt.Sprintf("command:%s:%s:%d", kind, h.at.sp.Name, h.Number), Title: h.Ref() + " " + h.Title,
		Detail: h.detail, Right: h.right, Sentence: sentence}
	var cmd core.Command
	label := "Open Issue " + h.Ref()
	if h.Pull {
		wt := h.at.wt
		if i := slices.IndexFunc(h.at.sp.Worktrees, func(w core.Worktree) bool { return h.OnRepo && w.Branch == h.Head }); i >= 0 {
			wt = h.at.sp.Worktrees[i]
		}
		label = "Open " + h.at.view.Words.PRTitle + " " + h.Ref()
		cmd = core.OpenPR{WorktreeID: wt.ID, Number: h.Number, Title: h.Title, As: core.TabPR}
	} else {
		cmd = core.OpenGitHubTab{WorktreeID: u.State().ActiveWorktreeID, Link: h.Link(), Title: h.Title}
	}
	if sentenceRead {
		it.Steps = []core.TypedStep{{Label: label, Where: h.at.sp.Name, Cmd: cmd}}
	} else {
		it.Runs = append(it.Runs, func() { u.PushCmd(cmd) })
	}
	it.Runs = append(it.Runs, func() {
		if h.Pull {
			u.ShowToolWindow(uiview.TwPulls)
		}
		u.SetFocusArea(uiview.AreaPane)
	})
	return it
}

func (i HostItem) Link() string {
	if i.URL != "" {
		return i.URL
	}
	if i.Pull {
		return i.Repo.PullURL(i.Number)
	}
	return i.Repo.IssueURL(i.Number)
}

type spaceTitles struct {
	prs    []forge.PR
	issues []forge.IssueSummary
	words  [][]string
}

func sameList[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (u *Search) titlesOf(h hostSpace, issues []forge.IssueSummary) *spaceTitles {
	asks := &u.SearchRef().Asks
	t := asks.titles[h.sp.ID]
	if t != nil && sameList(t.prs, h.list.PRs) && sameList(t.issues, issues) {
		return t
	}
	t = &spaceTitles{prs: h.list.PRs, issues: issues}
	for _, pr := range t.prs {
		t.words = append(t.words, SearchWords(pr.Title))
	}
	for _, is := range issues {
		t.words = append(t.words, SearchWords(is.Title))
	}
	if asks.titles == nil {
		asks.titles = map[core.ID]*spaceTitles{}
	}
	asks.titles[h.sp.ID] = t
	return t
}

func saysTitle(asked, title []string) bool {
	for _, w := range asked {
		if !slices.ContainsFunc(title, func(t string) bool { return strings.HasPrefix(t, w) }) {
			return false
		}
	}
	return true
}

func titleWords(title string) []string {
	var asked []string
	letters := 0
	for _, w := range SearchWords(title) {
		if !SearchAround[w] {
			asked, letters = append(asked, w), letters+utf8.RuneCountInString(w)
		}
	}
	if letters < titleLetters {
		return nil
	}
	return asked
}

func HasWords(query string, it SearchItem) bool {
	return saysTitle(titleWords(query), SearchWords(it.Title+" "+it.Detail))
}

func (u *Search) titleRows(sentence, title, of string, spaces []hostSpace) []SearchItem {
	asked := titleWords(title)
	if len(asked) == 0 {
		return nil
	}
	var rows []SearchItem
	more := 0
	for _, h := range spaces {
		var issues forge.IssueList
		var err string
		if of != localcmd.OfPullRequest {
			issues, err = u.issues(h)
		}
		t := u.titlesOf(h, issues.Issues)
		for i, words := range t.words {
			if of == localcmd.OfIssue && i < len(t.prs) || !saysTitle(asked, words) {
				continue
			}
			if len(rows) == hostRowsShown {
				more++
				continue
			}
			var it HostItem
			if i < len(t.prs) {
				it = u.pullItem(h, t.prs[i])
			} else {
				it = u.issueItem(h, t.issues[i-len(t.prs)], issues, failedRead(err))
			}
			it.detail = ""
			rows = append(rows, u.hostRow(sentence, it, of != ""))
		}
	}
	if more > 0 {
		rows = append(rows, SearchItem{Kind: SearchHost, Id: "command:more-titles", Detail: fmt.Sprintf("%d more · type more of the title", more)})
	}
	return rows
}

func (u *Search) TitleItems(query string) []SearchItem {
	if u.Pulls() == nil || len(titleWords(query)) == 0 {
		return nil
	}
	name := ""
	if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
		name = sp.Name
	}
	return u.titleRows(query, query, "", u.hostSpaces(name, false))
}

func (u *Search) NumberItems(query string) []SearchItem {
	rows := u.SearchCommand(query)
	if r := u.Command.Starts; r == nil || r.Call.Action != localcmd.Find || r.Call.Number == 0 {
		return nil
	}
	return rows
}

func (u *Search) SearchHostRow(gtx layout.Context, it SearchItem) layout.Dimensions {
	mark := u.Icons().Pr
	if strings.HasPrefix(it.Id, "command:issue:") {
		mark = u.Icons().RadioOn
	}
	name := func(gtx layout.Context) layout.Dimensions {
		return u.Label(theme.FontUI, theme.TextSize, kit.RowWords(gtx), it.Title).Layout(gtx)
	}
	state := func(gtx layout.Context) layout.Dimensions {
		return u.Area("search:host-state", u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, theme.TextDim), it.Detail).Layout)(gtx)
	}
	icon := RowIcon(mark, theme.Accent)
	words := func(gtx layout.Context) layout.Dimensions { return kit.ListWords(gtx, name, state) }
	switch {
	case it.Off:
		icon = RowIcon(u.Icons().Info, theme.TextDim)
		name = u.Label(theme.FontUI, theme.TextSize, theme.TextDim, it.Title).Layout
		state = u.Area("search:host-state", u.Label(theme.FontUI, theme.TextSize, theme.Text, it.Detail).Layout)
	case it.Title == "":
		icon = rowMark(layout.Spacer{}.Layout)
		words = u.Label(theme.FontUI, theme.TextSize, theme.TextDim, it.Detail).Layout
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		icon,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			room := gtx.Constraints.Max.X
			dims := words(gtx)
			dims.Size.X = room
			return dims
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(u.Area("search:host-right", u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, theme.TextDim), it.Right).Layout)),
	)
}
