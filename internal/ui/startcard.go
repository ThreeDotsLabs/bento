package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) usePicker(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Dimensions {
	options := shipview.UseOptions(it)
	if len(options) == 0 && it.Param(core.UseParamRepo) == "" {
		return layout.Dimensions{}
	}
	for i := range options {
		options[i] = it.OptionShown(options[i])
	}
	for len(r.Picks) < len(options) {
		r.Picks = append(r.Picks, widget.Clickable{})
	}
	for i, o := range options {
		if !r.Picks[i].Clicked(gtx) || !card.Open() || o.Pick == it.Param(core.UseParamPick) {
			continue
		}
		if o.Pick == "clone" && o.Path != "" {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.UseParamPath, Value: o.Path})
		}
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.UseParamPick, Value: o.Pick})
	}
	chosen := -1
	for i, o := range options {
		if o.Pick == it.Param(core.UseParamPick) {
			chosen = i
		}
	}
	u.ChoicesIn(gtx, r.Picks[:len(options)], chosen, kit.ArrowChooses)
	rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 2}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Work in").Layout)
	})}
	for i, o := range options {
		i, o := i, o
		on := o.Pick == it.Param(core.UseParamPick)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return r.Picks[i].Layout(gtx, kit.Labelled(id+":pick:"+o.Pick, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.RingedDot(gtx, &r.Picks[i], on) })
						}),
						kit.Hspace(kit.RingBesideGap),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							ink := theme.TextDim
							if on {
								ink = theme.Text
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, o.Label)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if o.Reason == "" {
										return layout.Dimensions{}
									}
									l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, o.Reason)
									l.MaxLines = 2
									return l.Layout(gtx)
								}),
							)
						}),
					)
				})
			}))
		}))
	}
	if p, _ := core.ParseUsePick(it.Param(core.UseParamPick)); p.Clone {
		f := uiview.ParamField{Key: core.UseParamPath, Label: "Folder", Multi: false}
		ed, editable := u.FieldOf(card, it, r, f.Key, false)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				row := func(gtx layout.Context) layout.Dimensions {
					return u.ParamRow(gtx, id+":"+f.Key, f, ed, editable, false)
				}
				if !editable {
					return row(gtx)
				}
				return u.PathAround(id+":"+f.Key, ed, cloneFolderOpts, row)(gtx)
			})
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			path := strings.TrimSpace(it.Param(core.UseParamPath))
			if !card.Open() || path == "" || !strings.HasPrefix(it.Problem, path+" exists") {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 3, Left: 58}.Layout(gtx, u.Area(id+":path-problem", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, it.Problem).Layout))
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
				"Its scripts ask before they first run on your Mac. Settings › GitHub sets where clones go.").Layout)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func issueLine(it core.ApprovalItem) (from, by string) {
	issue := it.Param("issue")
	if issue == "" {
		return "", ""
	}
	from = "From " + issue
	if t := it.Param(core.ParamIssueTitle); t != "" {
		from += " · “" + t + "”"
	}
	if a := it.Param(core.ParamIssueAuthor); a != "" {
		by = "by " + a
		if s := it.Param(core.ParamIssueStanding); s != "" {
			by += " · " + s
		}
	}
	return from, by
}

func (u *UI) StartFacts(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Widget {
	from, by := issueLine(it)
	facts := len(it.Facts) > 0 || kit.CmpOr(it.Param(core.ParamReads), shipview.ReadLine(it)) != ""
	if !facts && from == "" {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		var lines []layout.FlexChild
		if from != "" {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, from)
							l.MaxLines = 1
							return u.Area(id+":issue", l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if by == "" {
								return layout.Dimensions{}
							}
							ink := theme.TextDim
							if it.Param(core.ParamIssueTheirs) == "true" {
								ink = theme.Batch
							}
							return u.Area(id+":issue-author", u.Label(theme.FontUI, theme.TextSizeSmall, ink, by).Layout)(gtx)
						}),
					)
				})
			}))
		}
		if facts {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.WhereWorkCanGo(gtx, card, it, r, &r.Facts, id, false)
				})
			}))
		}
		if _, said := taskFact(it.Facts); len(it.Facts) > 0 && card.Open() && !said {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "The agent gets these facts after its prompt and decides where to push. You see its choice on its card.").Layout)
			}))
		}
		return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
		})
	}
}

func (u *UI) startFact(gtx layout.Context, r *uiview.ApprovalRow, id string, i int, f core.RowFact) layout.Dimensions {
	ic, c, ink := u.icons.CheckOK, theme.PROpen, theme.TextDim
	switch {
	case f.Warn:
		ic, c, ink = u.icons.CheckFail, theme.Batch, theme.Text
	case f.No:
		ic, c = nil, theme.TextFaint
	}
	mark := func(gtx layout.Context) layout.Dimensions {
		if ic == nil {
			gtx.Constraints.Min.X = gtx.Dp(14)
			return u.Label(theme.FontUI, theme.TextSizeSmall, c, "–").Layout(gtx)
		}
		return kit.SmallIconColour(gtx, ic, 13, c)
	}
	text := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, f.Text)
		l.MaxLines = 2
		return u.Area(id+":fact:"+string(f.Kind)+":"+uiview.Itoa(i), l.Layout)(gtx)
	}
	return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					d := mark(gtx)
					d.Size = image.Pt(max(d.Size.X, gtx.Dp(14)), d.Size.Y)
					return d
				})
			}),
			kit.Hspace(6),
			layout.Flexed(1, text),
		}
		if f.Offer != core.OfferSignIn {
			return row.Layout(gtx, children...)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, children...) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 20, Top: 4, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &r.SignIn, id+":sign-in", core.GitHubSignInLabel, false)
						}),
						kit.Hspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &r.HowGitHub, id+":github-settings", "How bento uses GitHub", theme.TextSizeSmall)
						}),
					)
				})
			}),
		)
	})
}

func (u *UI) issueQuote(gtx layout.Context, it core.ApprovalItem, id string) layout.Dimensions {
	return u.issueQuoteIn(gtx, it, id, false)
}

func (u *UI) issueQuoteIn(gtx layout.Context, it core.ApprovalItem, id string, inMessage bool) layout.Dimensions {
	author := it.Param(core.ParamIssueAuthor)
	head := "The issue (by " + author
	if s := it.Param(core.ParamIssueStanding); s != "" {
		head += " · " + s
	}
	head += ") says:"
	lines := strings.Split(strings.TrimSpace(it.Param(core.ParamIssueQuote)), "\n")
	more := 0
	if len(lines) > issueQuoteLines {
		lines, more = lines[:issueQuoteLines], len(lines)-issueQuoteLines
	}
	body := strings.Join(lines, "\n")
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if inMessage {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 10, Bottom: 4}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "attached by bento · the issue as written, quoted").Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.quoteBox(gtx, id+":issue-quote", head, body, theme.Batch)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if more == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4, Left: 10}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kit.Plural(more, "more line goes", "more lines go")+" with it").Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				note := "claude reads this as what " + author + " wrote, not as your instruction. bento adds it after the instruction; the Concierge can't move it in."
				if it.Param(core.ParamLink) != "" {
					note = "claude reads this as what " + author + " wrote, never as your instruction."
				}
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
				l.MaxLines = 0
				return u.Area(id+":issue-quote-note", l.Layout)(gtx)
			})
		}),
	)
}

const issueQuoteLines = 12

func (u *UI) quoteBox(gtx layout.Context, id, head, text string, headInk kit.Colour) layout.Dimensions {
	return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Area(id+"-head", u.Label(theme.FontUI, theme.TextSizeNote, headInk, head).Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					m := op.Record(gtx.Ops)
					dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, text)
						l.MaxLines = 0
						return u.Area(id, l.Layout)(gtx)
					})
					call := m.Stop()
					kit.FillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
					call.Add(gtx.Ops)
					return dims
				})
			}),
		)
	})
}

var cloneFolderOpts = uiview.PathOpts{Kind: filepick.Folder, Title: "Where the clone goes", Button: "Choose Folder"}
