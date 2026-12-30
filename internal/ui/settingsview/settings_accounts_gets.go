package settingsview

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type agentGetsSheet struct {
	acc        core.Account
	key        int
	seg        [2]widget.Clickable
	keep       int
	keeps      [4]widget.Clickable
	rows       []agentGetsRow
	add        widget.Clickable
	suggestion widget.Clickable
	test       widget.Clickable
	cancel     widget.Clickable
	done       widget.Clickable
	scroll     widget.List
}

type agentGetsRow struct {
	name, value widget.Editor
	remove      widget.Clickable
}

func (u *SettingsView) openAgentGets(a core.Account) {
	p := &u.Settings.acc
	p.sheet = "gets"
	g := &p.gets
	*g = agentGetsSheet{acc: a, keep: a.KeepMinutes()}
	if !a.KeyAsked() {
		g.key = 1
	}
	for _, kv := range a.Gets {
		g.rows = append(g.rows, newGetsRow(kv))
	}
}

func newGetsRow(kv core.KeyValue) agentGetsRow {
	var r agentGetsRow
	r.name.SingleLine, r.value.SingleLine = true, true
	r.name.SetText(kv.Key)
	r.value.SetText(kv.Value)
	return r
}

func getsRowNote(name string) string {
	name = strings.TrimSpace(name)
	if core.EnvClassOf(name) != core.EnvBentoSets {
		return ""
	}
	return "bento sets " + name + " for the agent itself, so agents don't get this value: remove it to save the account."
}

func planGetsNote(a core.Account) string {
	noSandbox := a.Name + "'s sign-in on this Mac"
	if a.ID == core.TerminalAccountID(a.Agent) {
		noSandbox = "claude's own sign-in on this Mac, as in your terminal"
	}
	return "claude is signed in where the agent runs, and bento adds nothing to its requests. With No sandbox it is " + noSandbox +
		". In a Docker, VM or Mac sandbox it is a sign-in of its own, kept in a folder those sandboxes read: an agent there can read it."
}

func (g *agentGetsSheet) getsInSheet() []core.KeyValue {
	var out []core.KeyValue
	for i := range g.rows {
		name := strings.TrimSpace(g.rows[i].name.Text())
		if name == "" {
			continue
		}
		out = append(out, core.KeyValue{Key: name, Value: g.rows[i].value.Text()})
	}
	return out
}

func (g *agentGetsSheet) sheetAccount() core.Account {
	a := g.acc
	a.Gets = g.getsInSheet()
	a.Handover = core.HandoverAsked
	if g.key == 1 {
		a.Handover = core.HandoverVariable
	}
	if !a.SignsInItself() && g.keep != g.acc.KeepMinutes() {
		a.Keep = g.keep
	}
	return a
}

func (u *SettingsView) CloseAccountSheet() bool {
	p := &u.Settings.acc
	if p.sheet == "" {
		return p.page.closeLists()
	}
	if p.sheet == "add" && u.closeModelLists() {
		return true
	}
	p.sheet = ""
	return true
}

func (u *SettingsView) accountSheet(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	u.Area("sheet:scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(540), size.X-gtx.Dp(24))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		gtx.Constraints.Max.Y = size.Y - gtx.Dp(24)
		return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			switch u.Settings.acc.sheet {
			case "add":
				return u.Surface(gtx, 6, u.addSheet)
			case "types":
				return u.Surface(gtx, 6, u.agentTypesSheet)
			}
			return u.Surface(gtx, 6, u.agentGetsSheet)
		})
	})
}

func (u *SettingsView) agentGetsSheet(gtx layout.Context) layout.Dimensions {
	p := &u.Settings.acc
	g := &p.gets
	a := g.acc
	plan := a.SignsInItself()
	own := a.Agent.Name() != string(core.AgentClaude) && a.Agent.Name() != string(core.AgentCodex)
	for i := range g.seg {
		if g.seg[i].Clicked(gtx) && !(plan && i == 0) && !a.Project() {
			g.key = i
		}
	}
	for i, k := range accountKeeps {
		if g.keeps[i].Clicked(gtx) && !a.Project() {
			g.keep = k.minutes
		}
	}
	if g.add.Clicked(gtx) {
		g.rows = append(g.rows, newGetsRow(core.KeyValue{}))
	}
	if g.suggestion.Clicked(gtx) {
		g.rows = nil
	}
	for i := range g.rows {
		if g.rows[i].remove.Clicked(gtx) {
			g.rows = append(g.rows[:i:i], g.rows[i+1:]...)
			break
		}
	}
	if g.test.Clicked(gtx) && u.AccountsSrc() != nil {
		u.AccountsSrc().TestAccount(g.sheetAccount(), "")
	}
	if g.cancel.Clicked(gtx) {
		p.sheet = ""
		return layout.Dimensions{}
	}
	if g.done.Clicked(gtx) {
		if !a.Project() {
			u.updateAccount(a, g.sheetAccount())
		}
		if p.err == "" {
			p.sheet = ""
			return layout.Dimensions{}
		}
	}

	claudeKey := a.Agent.Name() == string(core.AgentClaude) && !plan
	keyNote := ""
	switch {
	case plan:
		keyNote = planGetsNote(a)
	case claudeKey:
		keyNote = "No agent gets it, sandbox or not: bento adds it to each request on the way out; the agent, and everything it runs, holds a stand-in that works only through bento."
	case own && g.key == 1:
		keyNote = "bento has no command for " + a.Agent.Name() + "'s key, so it receives " + a.KeyVariable() + " when it starts."
	case g.key == 0:
		keyNote = u.State().AgentTypeName(a.Agent) + " requests the key from bento at startup, when the duration below expires, and after a refusal. As an environment variable, " + a.KeyVariable() + " stays fixed until restart."
	default:
		keyNote = a.KeyVariable() + " is set when the agent starts and stays fixed until restart; commands run by the agent inherit it."
	}
	labels := []string{"Asked for when needed", "As a variable"}
	if own {
		labels[0] = "By a command it runs"
	}
	frow := func(name string, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(82)
					return layout.Inset{Top: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, name).Layout)
				}),
				layout.Flexed(1, w),
			)
		})
	}
	body := []layout.FlexChild{}
	switch {
	case plan:
		body = append(body, frow("The sign-in", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, u.Area("account-key-note", u.detailNote(keyNote)))
		}))
	case claudeKey:
		body = append(body, frow("The key", func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, u.Area("account-key-note", u.detailNote(keyNote)))
		}))
	default:
		body = append(body, frow("The key", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					btns := []*widget.Clickable{&g.seg[0], &g.seg[1]}
					return u.Segmented(gtx, "account-key", btns, labels, []string{"asked", "variable"}, g.key)
				}),
				kit.Vspace(6),
				layout.Rigid(u.detailNote(keyNote)),
			)
		}))
	}
	if !plan {
		body = append(body, kit.Vspace(10), frow("Keep a key", func(gtx layout.Context) layout.Dimensions {
			var row []layout.FlexChild
			for i, k := range accountKeeps {
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Chip(gtx, &g.keeps[i], "account-keep:"+uiview.Itoa(k.minutes), k.label, g.keep == k.minutes)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
				}),
				kit.Vspace(4),
				layout.Rigid(u.detailNote("bento refreshes the key before it expires so agents don't wait.")),
			)
		}))
	}
	body = append(body, u.detailLabel("It also gets"), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.FramedBox(gtx, func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			if len(g.rows) == 0 {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 9, Bottom: 9}, u.detailNote("No extra variables. Add any environment variables this account needs."))
				}))
			}
			for i := range g.rows {
				r := &g.rows[i]
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return accountListCell(gtx, layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(180), gtx.Dp(180)
								return u.Field("field:gets-name:"+uiview.Itoa(i), "", &r.name, "NAME", a.Project())(gtx)
							}),
							kit.Hspace(8),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "is").Layout),
							kit.Hspace(8),
							layout.Flexed(1, u.FieldFor("field:gets-value:"+uiview.Itoa(i), "", &r.value, "value", kit.FieldCodeAsked)),
							kit.Hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if a.Project() {
									return layout.Dimensions{}
								}
								return u.QuietLink(gtx, &r.remove, "btn:gets-remove:"+uiview.Itoa(i), "Remove")
							}),
						)
					})
				}))
				if note := getsRowNote(r.name.Text()); note != "" {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return accountListCell(gtx, layout.Inset{Left: 12, Right: 12, Top: 0, Bottom: 7}, u.detailNote(note))
					}))
				}
			}
			if !a.Project() {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: 12, Right: 12, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &g.add, "btn:gets-add", "+ Add a Variable")
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &g.suggestion, "btn:gets-suggestion", "Back to bento's Suggestion")
							}),
						)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}))
	if claudeKey {
		body = append(body, kit.Vspace(6), layout.Rigid(u.Area("account-gets-plain", u.detailNote("These reach the agent as they are: a key belongs to the account, not here."))))
	}
	body = append(body, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &g.test, "btn:gets-test", "Test", false)
			}),
			kit.Hspace(10),
			layout.Flexed(1, u.sheetAccountState(a)),
		)
	}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		t, shown := u.stateTest(a)
		if !shown {
			return layout.Dimensions{}
		}
		return u.testOutputBox(gtx, "account-status:"+string(a.ID), a.ID, t)
	}))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 20, Right: 20, Top: 16, Bottom: 12}.Layout(gtx,
				u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "What the agent gets · "+a.Name).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			g.scroll.Axis = layout.Vertical
			gtx.Constraints.Min.Y = 0
			return u.MaterialList(gtx, &g.scroll, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Inset{Left: 20, Right: 20, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Area("sheet:account-gets", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, body...)
					})(gtx)
				})
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 20, Right: 20, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &g.cancel, "btn:gets-cancel", "Cancel", false)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if a.Project() {
								return layout.Dimensions{}
							}
							return u.NowButton(gtx, &g.done, "btn:gets-done", "Done")
						}),
					)
				})
			})
		}),
	)
}
