package ui

import (
	"encoding/json"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func useOptions(it core.ApprovalItem) []core.UseOption {
	var out []core.UseOption
	_ = json.Unmarshal([]byte(it.Param(core.UseParamOptions)), &out)
	return out
}

func (u *UI) usePicker(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string) layout.Dimensions {
	options := useOptions(it)
	if len(options) == 0 && it.Param(core.UseParamRepo) == "" {
		return layout.Dimensions{}
	}
	for i := range options {
		options[i] = it.OptionShown(options[i])
	}
	for len(r.picks) < len(options) {
		r.picks = append(r.picks, widget.Clickable{})
	}
	for i, o := range options {
		if !r.picks[i].Clicked(gtx) || !card.Open() || o.Pick == it.Param(core.UseParamPick) {
			continue
		}
		if o.Pick == "clone" && o.Path != "" {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.UseParamPath, Value: o.Path})
		}
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.UseParamPick, Value: o.Pick})
	}
	rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 2}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Work in").Layout)
	})}
	for i, o := range options {
		i, o := i, o
		on := o.Pick == it.Param(core.UseParamPick)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return r.picks[i].Layout(gtx, labelled(id+":pick:"+o.Pick, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.radioDot(gtx, on) })
						}),
						hspace(6),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							ink := theme.TextDim
							if on {
								ink = theme.Text
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUIMedium, theme.TextSizeNote, ink, o.Label)
									l.MaxLines = 1
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if o.Reason == "" {
										return layout.Dimensions{}
									}
									l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, o.Reason)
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
		f := paramField{core.UseParamPath, "Folder", false}
		ed, editable := u.fieldOf(card, it, r, f.key, false)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.paramRow(gtx, id+":"+f.key, f, ed, editable, false)
			})
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			path := strings.TrimSpace(it.Param(core.UseParamPath))
			if !card.Open() || path == "" || !strings.HasPrefix(it.Problem, path+" exists") {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 3, Left: 58}.Layout(gtx, u.area(id+":path-problem", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, it.Problem).Layout))
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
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

func readLine(it core.ApprovalItem) string {
	read := strings.TrimSpace(it.Param(core.ParamRead))
	if read == "" {
		return ""
	}
	who := cmpOr(it.Param(core.ParamAgentName), string(core.AgentClaude))
	if b := it.Param("branch"); b != "" {
		who += " in " + b
	}
	return who + " reads " + read + " on GitHub for this work: code, issues and pull requests, until the worktree is removed. Comments, pushes and merges ask on a card."
}

func (u *UI) startFacts(card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string) layout.Widget {
	from, by := issueLine(it)
	facts := len(it.Facts) > 0 || cmpOr(it.Param(core.ParamReads), readLine(it)) != ""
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
							l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, from)
							l.MaxLines = 1
							return u.area(id+":issue", l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if by == "" {
								return layout.Dimensions{}
							}
							ink := theme.TextDim
							if it.Param(core.ParamIssueTheirs) == "true" {
								ink = theme.Batch
							}
							return u.area(id+":issue-author", u.label(theme.FontUI, theme.TextSizeSmall, ink, by).Layout)(gtx)
						}),
					)
				})
			}))
		}
		if facts {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.whereWorkCanGo(gtx, card, it, r, &r.facts, id, false)
				})
			}))
		}
		if _, said := taskFact(it.Facts); len(it.Facts) > 0 && card.Open() && !said {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "The agent gets these facts after its prompt and decides where to push. You see its choice on its card.").Layout)
			}))
		}
		return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
		})
	}
}

func (u *UI) startFact(gtx layout.Context, r *approvalRow, id string, i int, f core.RowFact) layout.Dimensions {
	ic, c, ink := u.icons.checkOK, theme.PROpen, theme.TextDim
	switch {
	case f.Warn:
		ic, c, ink = u.icons.checkFail, theme.Batch, theme.Text
	case f.No:
		ic, c = nil, theme.TextFaint
	}
	mark := func(gtx layout.Context) layout.Dimensions {
		if ic == nil {
			gtx.Constraints.Min.X = gtx.Dp(14)
			return u.label(theme.FontUI, theme.TextSizeSmall, c, "–").Layout(gtx)
		}
		return smallIconColour(gtx, ic, 13, c)
	}
	text := func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, ink, f.Text)
		l.MaxLines = 2
		return u.area(id+":fact:"+string(f.Kind)+":"+itoa(i), l.Layout)(gtx)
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
			hspace(6),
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
							return u.button(gtx, &r.signIn, id+":sign-in", core.GitHubSignInLabel, false)
						}),
						hspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.linkSized(gtx, &r.howGitHub, id+":github-settings", "How bento uses GitHub", theme.TextSizeSmall)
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
			return layout.Inset{Top: 10, Bottom: 4}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "attached by bento · the issue as written, quoted").Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.quoteBox(gtx, id+":issue-quote", head, body, theme.Batch)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if more == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4, Left: 10}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, plural(more, "more line goes", "more lines go")+" with it").Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				note := "claude reads this as what " + author + " wrote, not as your instruction. bento adds it after the instruction; the Concierge can't move it in."
				if it.Param(core.ParamLink) != "" {
					note = "claude reads this as what " + author + " wrote, never as your instruction."
				}
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
				l.MaxLines = 0
				return u.area(id+":issue-quote-note", l.Layout)(gtx)
			})
		}),
	)
}

const issueQuoteLines = 12

func (u *UI) quoteBox(gtx layout.Context, id, head, text string, headInk colour) layout.Dimensions {
	return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.area(id+"-head", u.label(theme.FontUI, theme.TextSizeNote, headInk, head).Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					m := op.Record(gtx.Ops)
					dims := layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, text)
						l.MaxLines = 0
						return u.area(id, l.Layout)(gtx)
					})
					call := m.Stop()
					fillRect(gtx, image.Pt(gtx.Dp(2), dims.Size.Y), theme.BorderLight)
					call.Add(gtx.Ops)
					return dims
				})
			}),
		)
	})
}
