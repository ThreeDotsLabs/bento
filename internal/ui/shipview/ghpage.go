package shipview

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type GitHubPageView struct {
	mergeBox
	List                                                widget.List
	reread, start                                       widget.Clickable
	web                                                 kit.ActionClick
	conversation, commitsTab, checksTab, filesTab, side widget.Clickable
	scroll                                              int
	ref                                                 string
	files                                               map[string]*ghFileRow
	threads                                             map[string]*ghThreadWidgets
	linked                                              map[string]*widget.Clickable
	issues                                              map[string]*issueWidgets
	hostState                                           HostStateView
}

type ghFileRow struct {
	click widget.Clickable
	open  bool
}

func pageHost(u *ShipView, p core.Pane, page forge.Page) forge.HostView {
	if page.Host.Words.Site != "" {
		return page.Host
	}
	return u.hostOfLink(p.GitHubURL())
}

func noSpaceWhy(repo string, w forge.Words) string {
	return repo + " isn't in your spaces yet. Use Start Work on This… to clone a worktree, or open it on " + w.Site + "."
}

func (v *GitHubPageView) Layout(u *ShipView, gtx layout.Context, wt core.Worktree, p core.Pane) layout.Dimensions {
	kit.Fill(gtx, theme.Bg)
	gtx = kit.OnPane(gtx)
	if v.ref != p.Link {
		v.ref, v.scroll = p.Link, -1
		v.List.List = layout.List{Axis: layout.Vertical}
	}
	src := u.GitHubPages
	if src == nil {
		w := u.hostOfLink(p.GitHubURL()).Words
		return u.EmptyHint(gtx, w.Site+" is not connected.")
	}
	pull := p.PR > 0
	if v.reread.Clicked(gtx) {
		src.ReadGitHubPage(p.Link, pull)
	}
	if v.web.Clicked(gtx) {
		u.ShareClick(keymap.OpenOnGitHub)
		u.OpenPage(p.GitHubURL())
	}
	if v.start.Clicked(gtx) {
		u.StartWorkFrom(p.GitHubURL())
	}
	page, ok := src.GitHubPage(p.Link, pull)
	h := pageHost(u, p, page)
	switch {
	case unreadable(page.HostState):
		return v.hostState.Layout(u, gtx, "gh-page", page.HostState)
	case !ok:
		return u.LoadingHint(gtx, "Reading "+p.Link+" from "+h.Words.Site+"…", kit.Load{What: h.Words.Site + " is reading " + p.Link, Op: "load/github-page"})
	case page.PR != nil:
		return v.pullRequest(u, gtx, p, page, h)
	case page.Issue != nil:
		v.handleIssue(u, gtx, wt, p, *page.Issue)
		return v.issue(u, gtx, wt, p, page, h)
	}
	return v.unread(u, gtx, p, page, h)
}

func (v *GitHubPageView) unread(u *ShipView, gtx layout.Context, p core.Pane, page forge.Page, h forge.HostView) layout.Dimensions {
	why := page.Off
	if why == "" {
		why = page.Read.Err
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
		return u.Area("gh-page:unread", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Could not read "+p.Link).Layout),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, why)
					l.MaxLines = 4
					return l.Layout(gtx)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var load kit.Load
					if page.Read.Reading {
						load = kit.Load{What: h.Words.Site + " is reading " + p.Link, Op: "load/github-page"}
					}
					return u.UnderLoad(gtx, "gh-page:retry-wait", load, layout.Inset{}, v.unreadButtons(u, page, h.Words))
				}),
			)
		})(gtx)
	})
}

func (v *GitHubPageView) unreadButtons(u *ShipView, page forge.Page, w forge.Words) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.BusyButton(gtx, &v.reread, "gh-page:retry", "Retry", true, page.Read.Reading)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, u.For(&v.web, keymap.OpenOnGitHub), "gh-page:open-on-github", uiview.OpenOn(w), false)
			}),
		)
	}
}

func (v *GitHubPageView) openLink(u *ShipView, repo string, page forge.Page, h forge.HostView) func(string) {
	return func(link string) {
		if strings.HasPrefix(link, "#") {
			num := strings.TrimPrefix(link, "#")
			if page.Repo.Host != "" {
				path := "/issues/" + num
				if h.IsGitLab() {
					path = "/-/issues/" + num
				}
				u.Sink().Push(core.OpenGitHubLink{Link: page.Repo.URL() + path})
				return
			}
			u.Sink().Push(core.OpenGitHubLink{Link: (core.Pane{Link: repo + "#" + num}).GitHubURL()})
			return
		}
		if _, _, ok := core.GitHubRef(link); ok {
			u.Sink().Push(core.OpenGitHubLink{Link: link})
			return
		}
		u.OpenPage(link)
	}
}

func repoOf(ref string) string {
	repo, _, _ := strings.Cut(ref, "#")
	return repo
}

func repoRefOf(ref string) string {
	repo := repoOf(ref)
	if host, path, _ := strings.Cut(repo, "/"); strings.Contains(host, ".") && strings.Contains(path, "/") {
		return "https://" + repo
	}
	return repo
}

func titleWithEdit(u *ShipView, gtx layout.Context, area, text string, edit layout.Widget) layout.Dimensions {
	title := u.Area(area, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, text)
		l.MaxLines = 0
		return l.Layout(gtx)
	})
	if edit == nil {
		return title(gtx)
	}
	egtx := gtx
	egtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	ed := edit(egtx)
	editOps := m.Stop()
	gap := gtx.Dp(theme.Pad)
	tgtx := gtx
	tgtx.Constraints.Min = image.Point{}
	tgtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-ed.Size.X-gap)
	td := title(tgtx)
	line := gtx.Sp(theme.TextSizeDisplay) * 4 / 3
	y := max(0, (min(line, td.Size.Y)-ed.Size.Y)/2)
	st := op.Offset(image.Pt(td.Size.X+gap, y)).Push(gtx.Ops)
	editOps.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(td.Size.X+gap+ed.Size.X, max(td.Size.Y, y+ed.Size.Y)), Baseline: td.Baseline}
}

func (v *GitHubPageView) head(u *ShipView, gtx layout.Context, title string, number int, ref string, read forge.DetailRead, w forge.Words, edit layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			d := titleWithEdit(u, gtx, fmt.Sprintf("gh-page:%d", number), fmt.Sprintf("%s  %s", title, ref), edit)
			d.Size.X = gtx.Constraints.Max.X
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !read.At.IsZero() {
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
			}
			return readAgeOf(u, gtx, &v.reread, "gh-page:read:", read)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ActionTip(gtx, "gh-page:open-on-github", openOnTitle(w), keymap.OpenOnGitHub, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, u.For(&v.web, keymap.OpenOnGitHub), "gh-page:open-on-github", u.Icons().OpenExternal, false, 26)
			})
		}),
	)
}

func (v *GitHubPageView) startButton(u *ShipView, gtx layout.Context, primary bool) layout.Dimensions {
	return u.Button(gtx, &v.start, "gh-page:start-work", "Start Work on This…", primary)
}

func (v *GitHubPageView) pageList(u *ShipView, gtx layout.Context, blocks []layout.Widget, side layout.Widget) layout.Dimensions {
	if v.scroll >= 0 {
		v.List.List.ScrollTo(v.scroll)
		v.scroll = -1
	}
	wide := gtx.Constraints.Max.X >= gtx.Dp(prSideFrom) && side != nil
	column := gtx.Dp(prColumn)
	sideSpace := gtx.Dp(prSideWidth + theme.Pad*3)
	return kit.LayoutList(gtx, &v.List.List, len(blocks), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: theme.Pad * 3, Right: theme.Pad * 3, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			width := column
			if wide {
				width = min(column, gtx.Constraints.Max.X-sideSpace)
				if i == 0 {
					width += sideSpace
				}
			}
			full := gtx.Constraints.Max.X
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, width)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			if i != 1 || !wide {
				return blocks[i](gtx)
			}
			dims := blocks[i](gtx)
			sgtx := gtx
			sgtx.Constraints = layout.Exact(image.Pt(gtx.Dp(prSideWidth), 0))
			sgtx.Constraints.Max.Y = gtx.Constraints.Max.Y
			at := op.Offset(image.Pt(full-gtx.Dp(prSideWidth), 0)).Push(gtx.Ops)
			side(sgtx)
			at.Pop()
			return dims
		})
	})
}

func greyed(u *ShipView, id, label, repo string, w forge.Words) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.DisabledButton(gtx, id, label, noSpaceWhy(repo, w))
	}
}

func (v *GitHubPageView) pullRequest(u *ShipView, gtx layout.Context, p core.Pane, page forge.Page, h forge.HostView) layout.Dimensions {
	d := *page.PR
	pr := d.PR
	repo := repoOf(p.Link)
	items := prTimeline(d)
	open := v.openLink(u, repo, page, h)
	w := h.Words
	blocks := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return v.prHead(u, gtx, d, page, repo, w) },
		func(gtx layout.Context) layout.Dimensions {
			body := strings.TrimSpace(d.Body)
			if body == "" {
				body = "No description provided."
			}
			return prCard(u, gtx, fmt.Sprintf("gh-pr-body:%d", pr.Number), pr.Author, "opened this", body, uiview.Ago(gtx.Now, firstTime(items)), "", open)
		},
	}
	commitsAt := 0
	for _, it := range items {
		if commitsAt == 0 && it.commit != nil {
			commitsAt = len(blocks)
		}
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return v.item(u, gtx, d, it, repo, w, open) })
	}
	checksAt := len(blocks)
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return v.standing(u, gtx, d, repo, w) })
	filesAt := len(blocks)
	blocks = append(blocks,
		func(gtx layout.Context) layout.Dimensions { return v.filesBox(u, gtx, page, w) },
		func(gtx layout.Context) layout.Dimensions { return v.commentLine(u, gtx, repo, w) },
	)
	if v.commitsTab.Clicked(gtx) && commitsAt > 0 {
		v.scroll = commitsAt
	}
	if v.checksTab.Clicked(gtx) {
		v.scroll = checksAt
	}
	if v.filesTab.Clicked(gtx) {
		v.scroll = filesAt
	}
	if v.conversation.Clicked(gtx) {
		v.scroll = 0
	}
	side := func(gtx layout.Context) layout.Dimensions {
		return sideColumn(u, gtx, PrSideOf(d), func(PrSideLine) layout.Widget { return nil })
	}
	return v.pageList(u, gtx, blocks, side)
}

func (v *GitHubPageView) prHead(u *ShipView, gtx layout.Context, d forge.Detail, page forge.Page, repo string, w forge.Words) layout.Dimensions {
	pr := d.PR
	word := PrStateWord(pr)
	state, stateColour := strings.ToUpper(word[:1])+word[1:], PrColour(pr)
	return layout.Inset{Top: theme.Pad * 2, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.head(u, gtx, pr.Title, pr.Number, w.Ref(pr.Number), page.Read, w, nil)
			}),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				labels := []string{
					fmt.Sprintf("Conversation %d", conversationCount(d)),
					fmt.Sprintf("Commits %d", len(d.Commits)),
					fmt.Sprintf("Checks %d", max(d.ChecksTotal, len(d.Checks))),
					fmt.Sprintf("Files %d", len(page.Files)),
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SegmentedTips(gtx, kit.ButtonSmall, "gh-page:nav", []*widget.Clickable{&v.conversation, &v.commitsTab, &v.checksTab, &v.filesTab}, labels, []string{"conversation", "commits", "checks", "files"}, prNavTips(d, len(page.Files)), 0)
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.startButton(u, gtx, false) }),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(greyed(u, "btn:submit-review", "Submit Review…", repo, w)),
				)
			}),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Area("gh-page:state:"+strings.ToLower(state), func(gtx layout.Context) layout.Dimensions {
							return u.Pill(gtx, stateColour, theme.TextOnAccent, state)
						})(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, PrMergeWords(pr.Author, d.Viewer, len(d.Commits))).Layout),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, pr.BaseRef).Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, " from ").Layout),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, pr.HeadRef).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "+"+Thousands(pr.Additions)+" −"+Thousands(pr.Deletions)+" · "+kit.Plural(pr.ChangedFiles, "file", "files")).Layout)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if gtx.Constraints.Max.X >= gtx.Dp(prSideFrom) {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area("gh-page:side-line", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, prSideText(d))
					l.MaxLines = 3
					return l.Layout(gtx)
				}))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area("gh-page:why", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Read from "+w.Site+" · "+repo+" isn't in your spaces: actions that need a worktree are disabled. Use Start Work on This… to clone one.")
					l.MaxLines = 2
					return l.Layout(gtx)
				}))
			}),
		)
	})
}

func (v *GitHubPageView) item(u *ShipView, gtx layout.Context, d forge.Detail, it prItem, repo string, w forge.Words, open func(string)) layout.Dimensions {
	when := ""
	if !it.at.IsZero() {
		when = uiview.Ago(gtx.Now, it.at)
	}
	faint := func(s string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout)
	}
	line := u.PrTab.line
	switch {
	case it.commit != nil:
		c := it.commit
		ic, colour := u.checksGlyph(c.Checks)
		if ic == nil {
			ic, colour = u.Icons().Commit, theme.TextDim
		}
		return line(u, gtx, ic, colour, "gh-commit:"+c.Short,
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Short).Layout),
			kit.Hspace(theme.Pad),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Headline)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			faint(c.Author+" · "+when),
		)
	case it.review != nil:
		r := it.review
		verb, ic, colour := "reviewed", u.Icons().Eye, theme.TextDim
		switch r.State {
		case "APPROVED":
			verb, ic, colour = "approved these changes", u.Icons().CheckOK, theme.PROpen
		case "CHANGES_REQUESTED":
			verb, ic, colour = "requested changes", u.Icons().CheckFail, theme.PRClosed
		case "DISMISSED":
			verb = "left a review (dismissed)"
		}
		if strings.TrimSpace(r.Body) == "" {
			return line(u, gtx, ic, colour, "gh-review:"+r.ID,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Byline(gtx, r.Author, AvatarHead, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, r.Author).Layout)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, verb).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				faint(when),
			)
		}
		return prCard(u, gtx, "gh-review:"+r.ID, r.Author, verb, r.Body, when, "", open)
	case it.thread != nil:
		return v.thread(u, gtx, *it.thread, repo, w)
	case it.event != nil:
		e := it.event
		if e.Kind == "IssueComment" {
			return prCard(u, gtx, fmt.Sprintf("gh-comment:%s:%d", e.Actor, e.At.Unix()), e.Actor, "commented", e.Body, when, "", open)
		}
		text := eventTextIn(*e, w)
		if text == "" {
			return layout.Dimensions{}
		}
		return line(u, gtx, u.Icons().History, theme.TextFaint, "gh-event:"+e.Kind,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, e.Actor).Layout),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout),
			faint(when),
		)
	}
	return layout.Dimensions{}
}

func (v *GitHubPageView) thread(u *ShipView, gtx layout.Context, t forge.Thread, repo string, words forge.Words) layout.Dimensions {
	if v.threads == nil {
		v.threads = map[string]*ghThreadWidgets{}
	}
	w, ok := v.threads[t.ID]
	if !ok {
		w = &ghThreadWidgets{}
		v.threads[t.ID] = w
	}
	collapsed := w.folds.Folded(t.Resolved)
	if w.fold.Clicked(gtx) {
		collapsed = w.folds.Toggle()
	}
	if w.web.Clicked(gtx) {
		u.OpenPage(t.URL)
	}
	id := t.ID
	return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return u.Area("gh-thread:"+id, func(gtx layout.Context) layout.Dimensions {
				children := u.threadHead(w, t, threadPlace(t), words.Site, collapsed, false)
				if !collapsed {
					children = append(children, u.threadComments(t)...)
					children = append(children,
						layout.Rigid(kit.Hline(theme.Border)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, layout.Spacer{}.Layout),
									layout.Rigid(greyed(u, "gh-thread-resolve:"+id, "Resolve", repo, words)),
									kit.Hspace(theme.PadSmall),
									layout.Rigid(greyed(u, "gh-thread-reply:"+id, "Reply", repo, words)),
								)
							})
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})(gtx)
		})
	})
}

func (v *GitHubPageView) standing(u *ShipView, gtx layout.Context, d forge.Detail, repo string, w forge.Words) layout.Dimensions {
	st := forge.StandingWith(d, w)
	open := d.PR.Open()
	if v.showChecks.Clicked(gtx) {
		v.checksOpen = !v.checksOpen
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Area("pr-merge:status", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSize, toneColour(st.Tone), st.Line)
			l.MaxLines = 2
			return l.Layout(gtx)
		})),
		kit.Vspace(theme.PadSmall),
	}
	if open {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.step(u, gtx, "pr-step:review", st.Review, nil, nil)
		}))
	}
	if len(d.Checks) > 0 || open {
		quiet := st.Tally.Failed+st.Tally.Running == 0 || !open
		var detail, right layout.Widget
		if st.Tally.Total() > 0 {
			detail = func(gtx layout.Context) layout.Dimensions {
				return u.tallyOn(gtx, "pr-checks:summary", st.Tally, d.ChecksTotal-len(d.Checks), 0, w.Site)
			}
			if quiet {
				text := "Show ▸"
				if v.checksOpen {
					text = "Hide ▾"
				}
				right = func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &v.showChecks, "pr-checks:show", text)
				}
			}
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.step(u, gtx, "pr-step:checks", st.Checks, detail, right)
		}))
		if !quiet || v.checksOpen {
			children = append(children, v.checkRows(u, gtx, prCheckList, d.Checks)...)
		}
	}
	if open {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.step(u, gtx, "pr-step:branch", st.Branch, nil, nil)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Rigid(greyed(u, "btn:pr-merge", "Merge "+w.PRTitle, repo, w)))
				})
			}),
		)
	}
	return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (v *GitHubPageView) filesBox(u *ShipView, gtx layout.Context, page forge.Page, w forge.Words) layout.Dimensions {
	if v.files == nil {
		v.files = map[string]*ghFileRow{}
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Area("gh-files:head", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Files changed").Layout)),
		kit.Vspace(theme.PadSmall),
	}
	if page.FilesErr != "" {
		children = append(children, layout.Rigid(u.Area("gh-files:err", u.Label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, w.Site+" didn't list them: "+page.FilesErr).Layout)))
	}
	for _, f := range page.Files {
		row, ok := v.files[f.Path]
		if !ok {
			row = &ghFileRow{}
			v.files[f.Path] = row
		}
		if row.click.Clicked(gtx) {
			row.open = !row.open
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.fileRow(u, gtx, f, row, w)
		}))
	}
	return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (v *GitHubPageView) fileRow(u *ShipView, gtx layout.Context, f forge.PRFile, row *ghFileRow, w forge.Words) layout.Dimensions {
	mark := "▸ "
	if row.open {
		mark = "▾ "
	}
	name := f.Path
	if f.Previous != "" {
		name = f.Previous + " → " + f.Path
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return row.click.Layout(gtx, u.Area("gh-file:"+f.Path, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, mark).Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, name)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.Status+" · ").Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.PROpen, "+"+Thousands(f.Additions)+" ").Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.PRClosed, "−"+Thousands(f.Deletions)).Layout),
				)
			})
		}))
	}
	if !row.open {
		return head(gtx)
	}
	patch := f.Patch
	if patch == "" {
		patch = w.Site + " shows no diff of this file here (binary, or too large): " + uiview.OpenOn(w) + "."
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad * 2, Top: 2, Bottom: theme.Pad}.Layout(gtx, u.Area("gh-patch:"+f.Path, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, patch)
				l.MaxLines = 0
				return l.Layout(gtx)
			}))
		}),
	)
}

func (v *GitHubPageView) commentLine(u *ShipView, gtx layout.Context, repo string, w forge.Words) layout.Dimensions {
	return layout.Inset{Top: theme.Pad, Bottom: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(greyed(u, "btn:pr-comment", "Comment", repo, w)),
		)
	})
}

func (v *GitHubPageView) issue(u *ShipView, gtx layout.Context, wt core.Worktree, p core.Pane, page forge.Page, h forge.HostView) layout.Dimensions {
	d := *page.Issue
	repo := repoOf(p.Link)
	open := v.openLink(u, repo, page, h)
	w := v.issueOf(p.Link)
	blocks := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return v.issueHead(u, gtx, d, page, w, h.Words) },
		func(gtx layout.Context) layout.Dimensions { return v.issueBody(u, gtx, d, w, h.Words, open) },
	}
	if len(d.Linked) > 0 {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return v.linkedBox(u, gtx, d) })
	}
	for _, c := range d.Comments {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return prCard(u, gtx, "gh-issue-comment:"+c.ID, c.Author, "commented", c.Body, issueWhen(gtx.Now, c.Created), "", open)
		})
	}
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return v.issueCommentBox(u, gtx, wt, p, d, h.Words) })
	side := func(gtx layout.Context) layout.Dimensions {
		return sideColumnWith(u, gtx, issueSide(d), func(PrSideLine) layout.Widget { return nil }, v.issueGear(u, w))
	}
	return v.pageList(u, gtx, blocks, side)
}

func issueWhen(now, at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return uiview.Ago(now, at)
}

func issueSide(d forge.IssueDetail) []PrSideSection {
	lines := func(xs []string, none string) []PrSideLine {
		if len(xs) == 0 {
			return []PrSideLine{{Text: none, Faint: true}}
		}
		out := make([]PrSideLine, len(xs))
		for i, x := range xs {
			out[i] = PrSideLine{Text: x}
		}
		return out
	}
	milestone := []string(nil)
	if d.Milestone != "" {
		milestone = []string{d.Milestone}
	}
	return []PrSideSection{
		{"Assignees", lines(d.Assignees, "Nobody")},
		{"Labels", lines(d.Labels, "None")},
		{"Milestone", lines(milestone, "No milestone")},
	}
}

func linkedWord(p forge.LinkedPR) string {
	switch {
	case p.State == "MERGED":
		return "merged"
	case p.State == "CLOSED":
		return "closed"
	case p.Closes:
		return "closes it"
	}
	return "mentions it"
}

func (v *GitHubPageView) issueHead(u *ShipView, gtx layout.Context, d forge.IssueDetail, page forge.Page, w *issueWidgets, words forge.Words) layout.Dimensions {
	state, reason := issueStateWords(d)
	colour := theme.PROpen
	if d.State == "CLOSED" {
		colour = theme.PRMerged
	}
	who := d.Author + " opened this · " + forge.AssociationWords(d.Association)
	if reason != "" {
		who = "closed as " + reason + " · " + who
	}
	return layout.Inset{Top: theme.Pad * 2, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if w.editOn {
					return v.issueTitleFields(u, gtx, w, words)
				}
				return v.head(u, gtx, d.Title, d.Number, fmt.Sprintf("#%d", d.Number), page.Read, words, func(gtx layout.Context) layout.Dimensions { return v.issueEditButton(u, gtx, w) })
			}),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Area("gh-page:state:"+strings.ToLower(state), func(gtx layout.Context) layout.Dimensions {
							return u.Pill(gtx, colour, theme.TextOnAccent, state)
						})(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, u.Area("gh-page:author", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, who).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.startButton(u, gtx, true) }),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if gtx.Constraints.Max.X >= gtx.Dp(prSideFrom) {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area("gh-page:side-line", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, issueSideText(d)).Layout))
			}),
		)
	})
}

func (v *GitHubPageView) linkedBox(u *ShipView, gtx layout.Context, d forge.IssueDetail) layout.Dimensions {
	if v.linked == nil {
		v.linked = map[string]*widget.Clickable{}
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Area("gh-linked:head", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Linked pull requests").Layout)),
		kit.Vspace(theme.PadSmall),
	}
	for _, p := range d.Linked {
		key := p.Repo + fmt.Sprintf("#%d", p.Number)
		c, ok := v.linked[key]
		if !ok {
			c = &widget.Clickable{}
			v.linked[key] = c
		}
		if c.Clicked(gtx) && p.URL != "" {
			u.Sink().Push(core.OpenGitHubLink{Link: p.URL})
		}
		pr := forge.PR{Number: p.Number, Title: p.Title, State: p.State}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, u.Area("gh-linked:"+key, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.ChecksIcon(gtx, u.Icons().Pr, theme.IconInline, PrColour(pr))
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSize, theme.Text, fmt.Sprintf("#%d %s", p.Number, p.Title))
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, linkedWord(p)).Layout),
					)
				})
			}))
		}))
	}
	return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func issueSideText(d forge.IssueDetail) string {
	var parts []string
	for _, s := range issueSide(d) {
		var words []string
		for _, l := range s.Lines {
			words = append(words, l.Text)
		}
		parts = append(parts, s.Name+": "+strings.Join(words, ", "))
	}
	return strings.Join(parts, "  ·  ")
}
