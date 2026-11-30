package ui

import (
	"path/filepath"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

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

func (u *UI) scriptState(sp core.Space, sc core.Script, now time.Time) (state, way string) {
	st := u.state.Sandboxing
	if sc.Mine {
		return "Runs without asking: a script of yours never asks", ""
	}
	if at, ok := st.Allows(sp.Repo(), sc.Kind, sc.Text); ok {
		return "Allowed" + sinceDay(at, now) + " · asks again if its text changes", "stop"
	}
	if at, ok := sandboxGrant(st, sp, sc); ok {
		return "Allowed" + sinceDay(at, now) + " · asks again if its text changes", "stop"
	}
	r := st.Refusal(sp.Repo(), sc.Kind, sc.Text)
	switch {
	case r.Never:
		return "Not run: you said Turn Off in " + sp.Name + " " + onDay(r.At, now) + " · it doesn't run, and doesn't ask", "again"
	case r.Count > 0:
		return "Not run: you said Don't Allow " + onDay(r.At, now) + " · it asks again the next time", ""
	}
	return "Not asked yet · asks the first time it would run, " + scriptWhere(sc.Kind), ""
}

func sandboxGrant(st core.SandboxSettings, sp core.Space, sc core.Script) (time.Time, bool) {
	if sc.Kind != core.ScriptSandbox {
		return time.Time{}, false
	}
	return st.GrantAt(core.GrantCommand, sp.ID, sc.Text)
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
	case core.ScriptGenerator:
		return "in a balloon at Regenerate and Compare"
	}
	return "where you are"
}

func (u *UI) ScriptRow(gtx layout.Context, p *settingsview.SpacePage, sc core.Script) layout.Widget {
	sp := p.Sp
	w := &u.Settings.Win.Sp
	id := string(sc.Kind) + ":" + sc.Name
	state, way := u.scriptState(sp, sc, gtx.Now)
	c := w.Click("btn:script-" + way + ":" + id)
	if card, ok := u.ShownProposal(); ok && way != "" && c.Clicked(gtx) {
		if !u.ProposeOnSide(card, sp.ID, shipview.SideEdit{Side: core.SideMac, Key: core.ScriptKey(sc.Kind, sc.Name), Value: spacesettings.ScriptAsks}) {
			u.SaidHeld(sc.Kind.Label() + " can't join the proposal from here: nothing changed")
		}
	} else if way != "" && c.Clicked(gtx) {
		if _, granted := sandboxGrant(u.state.Sandboxing, sp, sc); way == "stop" && granted {
			u.sink.Push(core.RevokeSandboxGrant{Kind: core.GrantCommand, SpaceID: sp.ID, Value: sc.Text})
		} else if way == "stop" {
			u.sink.Push(core.StopAllowingScript{Repo: sp.Repo(), Hash: sc.Hash()})
		} else {
			u.sink.Push(core.AskScriptAgain{Repo: sp.Repo(), Hash: sc.Hash()})
		}
	}
	label := sc.Kind.Label()
	if sc.Name != "" {
		label += " · " + sc.Name
	}
	src, word, file := spacesettings.Team, spacesettings.Team.Pill(), spacefile.Project
	if sc.Mine {
		src, word, file = spacesettings.You, spacesettings.You.Pill(), spacefile.Mine
	}
	path := filepath.Join(sp.Path, file.Rel())
	head := "The team's, in " + spacefile.SharedName
	if sc.Mine {
		head = "Yours, in " + spacefile.LocalName
	}
	row := settingsview.LookRow{ID: "script:" + id, Label: label, Sub: sc.Key,
		Control: func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
			return u.Area("script-text:"+id, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, sc.Text)
				l.MaxLines = 0
				return layout.Inset{Top: 3}.Layout(gtx, l.Layout)
			})(gtx)
		},
		Word: func(gtx layout.Context) layout.Dimensions {
			return u.SourceWord(gtx, "script-word:"+string(sp.ID)+":"+id, "script-tag:"+id+":"+sourceWord(src), word, func() []menus.MenuItem {
				return []menus.MenuItem{
					{Id: "script-word-head:" + id, Label: head, Disabled: true},
					{Id: "btn:script-open:" + id, Label: "Open " + filepath.Base(path), Action: func() { u.OpenInBento(path, 0) }},
				}
			})
		},
		LineW: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("script-state:"+id, u.NoteColour(state, theme.TextDim))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch way {
					case "stop":
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.RevokeButton(gtx, c, "btn:script-"+way+":"+id)
						})
					case "again":
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, c, "btn:script-"+way+":"+id, "Ask Again", false)
						})
					}
					return layout.Dimensions{}
				}),
			)
		},
	}
	return u.Area("script-row:"+id, func(gtx layout.Context) layout.Dimensions { return u.LookRowView(gtx, row) })
}

func sourceWord(s spacesettings.Source) string {
	if s == spacesettings.You {
		return "you"
	}
	return "team"
}

func (u *UI) ScriptNoneRow(k core.ScriptKind) layout.Widget {
	return u.ScriptInfoRow("scripts."+string(k), k.Label(), "None", "")
}

func (u *UI) ScriptInfoRow(id, label, value, help string) layout.Widget {
	return u.Area("script-row:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.LookRowView(gtx, settingsview.LookRow{ID: id, Label: label, Control: u.PlainValue(value, true), Line: help})
	})
}
