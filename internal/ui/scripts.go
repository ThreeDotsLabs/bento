package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func allowedScripts(st core.SandboxSettings, repo string) int {
	n := 0
	for _, c := range st.Scripts {
		if c.Repo == repo {
			n++
		}
	}
	return n
}

func sinceDay(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	at = at.Local()
	if at.Year() != now.Local().Year() {
		return " since " + at.Format("2 Jan 2006")
	}
	return " since " + at.Format("2 Jan")
}

func onDay(at, now time.Time) string {
	if at.Local().Year() != now.Local().Year() {
		return "on " + at.Local().Format("2 Jan 2006")
	}
	return "on " + at.Local().Format("2 Jan")
}

func (u *UI) scriptState(sp core.Space, sc core.Script, now time.Time) (state, help string, ink colour, way string) {
	st := u.state.Sandboxing
	if sc.Mine {
		return "Yours", "Yours, in " + spacefile.LocalName + ": it runs without asking.", theme.TextDim, ""
	}
	if at, ok := st.Allows(sp.Repo(), sc.Kind, sc.Text); ok {
		return "Allowed", "Allowed for " + sp.Name + sinceDay(at, now) + " · asks again if its text changes.", sbGreen(), "stop"
	}
	r := st.Refusal(sp.Repo(), sc.Kind, sc.Text)
	switch {
	case r.Never:
		return "Not run", "You pressed Don't Ask Again " + onDay(r.At, now) + ": it doesn't run, and doesn't ask.", sbAmber(), "again"
	case r.Count > 0:
		return "Not run", "You pressed Don't Run " + onDay(r.At, now) + ": it asks again the next time.", sbAmber(), ""
	}
	return "Not asked yet", "Asks the first time it would run, " + scriptWhere(sc.Kind) + ".", theme.TextDim, ""
}

func scriptWhere(k core.ScriptKind) string {
	switch k {
	case core.ScriptOnCreate:
		return "in a balloon as a worktree is made"
	case core.ScriptOnRemove:
		return "in a balloon as a worktree is removed"
	case core.ScriptRun:
		return "in a balloon at Run"
	case core.ScriptAgent:
		return "on the next agent's start"
	case core.ScriptAccountKey:
		return "in a balloon as the next agent starts"
	case core.ScriptSandbox:
		return "on the next agent's start"
	}
	return "where you are"
}

func (u *UI) scriptsPage(gtx layout.Context, p *spacePage) {
	sp := p.sp
	scripts := p.s.File.Scripts()
	if sp.Sandbox.On() {
		scripts = slices.DeleteFunc(scripts, func(sc core.Script) bool { return sc.Kind == core.ScriptAgent })
	}
	p.add(8, p.u.area("scripts:about", p.u.noteColour("These come from "+sp.Name+"'s files, so a pull can change them. bento runs them on your Mac, as you, with your files and keys: no sandbox holds them. Each asks the first time it would run, with its text; a changed text asks again.", theme.TextDim)), "mac.script-consent")
	if card, ok := u.shownProposal(); ok {
		for _, it := range card.Items {
			if ch, ok := core.SettingChangeOf(it); ok && !it.Off && ch.SpaceID == sp.ID && strings.HasPrefix(ch.Key, spacesettings.ScriptKeyPrefix) {
				p.row(setRow{key: ch.Key, label: ch.Label, noTag: true})
			}
		}
	}
	for _, k := range core.ScriptKinds {
		var of []core.Script
		for _, sc := range scripts {
			if sc.Kind == k {
				of = append(of, sc)
			}
		}
		if len(of) == 0 {
			if k == core.ScriptAgent || k == core.ScriptAccountKey {
				continue
			}
			p.add(0, u.scriptNoneRow(k), "scripts."+string(k), core.ScriptKey(k, ""), core.ScriptKey(k, "*"))
			continue
		}
		for _, sc := range of {
			p.add(0, u.scriptRow(gtx, p, sc), sc.Key, core.ScriptKey(sc.Kind, sc.Name))
		}
	}
	image := "None: bento's image"
	if df := p.d.sandbox.sb.Image.Dockerfile; df != "" {
		image = df
	}
	p.add(0, u.scriptInfoRow("scripts.image", "A custom image's build", image, "Built by the engine, not on your Mac: its steps run in the build's containers. A command its arguments run on your Mac is listed above."), "sandbox.image.dockerfile")
	p.text("scripts:not", "Allowing a script doesn't allow what it runs later (allowing make setup doesn't allow what the Makefile does next), and never allows a sandbox row: those are on Sandbox. Consent is kept for this repository: removing "+sp.Name+" and adding it back keeps it.")
}

func (u *UI) scriptRow(gtx layout.Context, p *spacePage, sc core.Script) layout.Widget {
	sp := p.sp
	w := &u.settings.win.sp
	id := string(sc.Kind) + ":" + sc.Name
	state, help, ink, way := u.scriptState(sp, sc, gtx.Now)
	c := w.click("btn:script-" + way + ":" + id)
	if card, ok := u.shownProposal(); ok && way != "" && c.Clicked(gtx) {
		if !u.proposeOnSide(card, sp.ID, sideEdit{side: core.SideMac, key: core.ScriptKey(sc.Kind, sc.Name), value: spacesettings.ScriptAsks}) {
			u.saidHeld(sc.Kind.Label() + " can't join the proposal from here: nothing changed")
		}
	} else if way != "" && c.Clicked(gtx) {
		if way == "stop" {
			u.sink.Push(core.StopAllowingScript{Repo: sp.Repo(), Hash: sc.Hash()})
		} else {
			u.sink.Push(core.AskScriptAgain{Repo: sp.Repo(), Hash: sc.Hash()})
		}
	}
	label := sc.Kind.Label()
	if sc.Name != "" {
		label += " · " + sc.Name
	}
	src := spacesettings.Team
	if sc.Mine {
		src = spacesettings.You
	}
	return u.area("script-row:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
							return layout.Inset{Top: 3, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, label)
										l.MaxLines = 2
										return l.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, sc.Key)
										l.MaxLines = 1
										return l.Layout(gtx)
									}),
								)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.codeBox(gtx, u.area("script-text:"+id, func(gtx layout.Context) layout.Dimensions {
										l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, sc.Text)
										l.MaxLines = 0
										return l.Layout(gtx)
									}))
								}),
								vspace(4),
								layout.Rigid(u.area("script-help:"+id, u.noteColour(help, theme.TextDim))),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(u.area("script-state:"+id, u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, state).Layout)),
											hspace(8),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return u.sourceTag(gtx, "script-tag:"+id, src)
											}),
										)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if way == "" {
											return layout.Dimensions{}
										}
										words := "Stop Allowing"
										if way == "again" {
											words = "Ask Again"
										}
										return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.button(gtx, c, "btn:script-"+way+":"+id, words, false)
										})
									}),
								)
							})
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})
}

func (u *UI) scriptNoneRow(k core.ScriptKind) layout.Widget {
	return u.scriptInfoRow("scripts."+string(k), k.Label(), "None", "")
}

func (u *UI) scriptInfoRow(id, label, value, help string) layout.Widget {
	return u.area("script-row:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
							return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, label)
								l.MaxLines = 2
								return l.Layout(gtx)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.plainValue(value, true)),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if help == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 4}.Layout(gtx, u.noteColour(help, theme.TextDim))
								}),
							)
						}),
					)
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
	})
}

func (u *UI) scriptsLine(gtx layout.Context, d *dialogState) layout.Dimensions {
	sp, ok := u.state.Space(d.target)
	if !ok {
		return layout.Dimensions{}
	}
	c := u.settings.win.sp.click("btn:runs-on-mac")
	if c.Clicked(gtx) {
		u.showSpacePage(sp, spaceTabScripts)
	}
	text := "This repository's scripts on your Mac ask the first time they would run, each with its text; allowing one lets that text run as you, outside any sandbox."
	if n := allowedScripts(u.state.Sandboxing, sp.Repo()); n > 0 {
		text = fmt.Sprintf("%s allowed on your Mac, each for its exact text: a changed text asks again.", plural(n, "script of this repository is", "scripts of this repository are"))
	}
	return labelledBox("space-scripts", func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.Border, theme.Popup, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, c, "btn:runs-on-mac", "Runs on your Mac ›")
				}),
			)
		})
	})(gtx)
}
