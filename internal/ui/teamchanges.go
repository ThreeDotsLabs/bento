package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func teamFrom(c core.TeamCommit, now time.Time) string {
	switch {
	case c.Subject == "not committed" && c.Hash == "":
		return "not committed, in the main checkout"
	case c.Hash == "":
		return ""
	}
	var parts []string
	if c.By != "" {
		parts = append(parts, c.By)
	}
	parts = append(parts, c.Hash)
	if !c.When.IsZero() {
		parts = append(parts, ago(now, c.When))
	}
	return strings.Join(parts, ", ")
}

func changeValue(text string) string {
	if strings.TrimSpace(text) == "" {
		return "—"
	}
	return text
}

func teamWaitWords(cs []core.TeamChange) string {
	var rows, scripts []string
	for _, c := range cs {
		if c.Script {
			what := "a changed script on your Mac"
			if c.Was == "" {
				what = "a new script on your Mac"
			}
			scripts = append(scripts, what)
			continue
		}
		rows = append(rows, c.Label+" → "+changeValue(c.Now))
	}
	if len(scripts) > 1 {
		scripts = []string{fmt.Sprintf("%d scripts on your Mac", len(scripts))}
	}
	all := append(rows, scripts...)
	switch len(all) {
	case 0:
		return ""
	case 1:
		return all[0]
	}
	return strings.Join(all[:len(all)-1], ", ") + ", and " + all[len(all)-1]
}

func (u *UI) teamWaitBar(gtx layout.Context, p *spacePage, asking []core.TeamChange) layout.Dimensions {
	w := &u.settings.win.sp
	sp := p.sp
	review, keep, allow := w.click("btn:team-review"), w.click("btn:team-keep-mine"), w.click("btn:team-allow")
	if keep.Clicked(gtx) {
		u.sink.Push(core.KeepMineTeamChanges{SpaceID: sp.ID})
		u.forgetSpaceRead(sp.ID)
	}
	if allow.Clicked(gtx) {
		u.sink.Push(core.AllowTeamChanges{SpaceID: sp.ID})
		u.forgetSpaceRead(sp.ID)
	}
	open := w.toggle(gtx, "btn:team-review")
	detail := teamWaitWords(asking)
	if from := teamFrom(asking[0].From, gtx.Now); from != "" {
		detail += " · " + from
	}
	detail += " · agents keep the old until you answer"
	return u.area("team-wait", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.strokeRoundRect(gtx, gtx.Constraints.Min, sbAmber(), gtx.Dp(theme.Radius))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.area("team-wait:head", u.label(theme.FontUIBold, theme.TextSize, theme.Text, "The team's "+spacefile.SharedName+" loosens "+sp.Name).Layout)),
								vspace(3),
								layout.Rigid(u.area("team-wait:detail", u.noteColour(detail, theme.TextDim))),
							)
						}),
						hspace(12),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							label := "Review…"
							if open {
								label = "Hide Review"
							}
							return u.link(gtx, review, "btn:team-review", label)
						}),
						hspace(12),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, keep, "btn:team-keep-mine", "Keep Mine", false)
						}),
						hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, allow, "btn:team-allow", "Allow", true)
						}),
					)
				})
			},
		)
	})(gtx)
}

func (u *UI) teamReview(gtx layout.Context, p *spacePage, asking []core.TeamChange) layout.Dimensions {
	var lines []layout.FlexChild
	diffLine := func(id, text string, ink colour) layout.FlexChild {
		return layout.Rigid(u.area(id, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontMono, theme.TextSizeNote, ink, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		}))
	}
	var scripts []string
	for _, c := range asking {
		lines = append(lines, diffLine("team-diff:key:"+c.Key, "  "+c.Key+":", theme.TextDim))
		if c.Was != "" {
			lines = append(lines, diffLine("team-diff:was:"+c.Key, "-   "+c.Was, theme.Danger))
		}
		if c.Now != "" {
			lines = append(lines, diffLine("team-diff:now:"+c.Key, "+   "+c.Now, sbGreen()))
		}
		if c.Script && c.Now != "" {
			scripts = append(scripts, c.Now)
		}
	}
	var effects []layout.FlexChild
	for _, c := range asking {
		effects = append(effects, layout.Rigid(u.area("team-effect:"+c.Key, u.noteColour(c.Label+": "+teamChangeMeans(c), theme.TextDim))), vspace(2))
	}
	allowWords := "Allow takes these exactly as written here; a changed text asks again."
	if len(scripts) > 0 {
		allowWords += " Allowing " + scripts[0] + " doesn't allow what it runs later, or any sandbox row."
	}
	return u.area("team-review", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Review: what the team's "+spacefile.SharedName+" changes").Layout),
			vspace(2),
			layout.Rigid(u.noteColour(spacefile.Project.Rel()+" · against what "+p.sp.Name+" runs now", theme.TextDim)),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.codeBox(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				})
			}),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, effects...)
			}),
			vspace(4),
			layout.Rigid(u.area("team-review:allow", u.noteColour(allowWords, theme.TextDim))),
		)
	})(gtx)
}

func teamChangeMeans(c core.TeamChange) string {
	reach := ""
	if r, ok := spacesettings.Find(c.Key); ok {
		reach = r.EffectOf(c.Was, c.Now).Line()
	}
	what := "looser"
	switch {
	case c.Script && c.Now == "":
		what = "removed"
	case c.Script && c.Was == "":
		what = "new: runs on your Mac, as you, outside any sandbox"
	case c.Script:
		what = "a new text: runs on your Mac, as you, outside any sandbox"
	case c.Key == "agent.command" && c.Now != "" && !c.Looser:
		what = "a new text: runs in the space's sandbox; it asks before it runs on your Mac"
	case !c.Looser:
		what = "tighter or neutral"
	}
	if reach == "" {
		return what
	}
	return what + " · " + reach
}

func (u *UI) fromTheTeam(gtx layout.Context, p *spacePage) {
	t := p.sp.Team
	type item struct {
		c     core.TeamChange
		state string
		ink   colour
		allow bool
	}
	var items []item
	for _, c := range t.Waiting {
		if c.Kept {
			items = append(items, item{c, "kept yours · agents keep the old", theme.TextDim, true})
			continue
		}
		items = append(items, item{c, "waits for you", sbAmber(), false})
	}
	for _, c := range t.Recent {
		if len(items) >= 8 {
			break
		}
		if c.Allowed {
			items = append(items, item{c, "allowed", sbGreen(), false})
			continue
		}
		items = append(items, item{c, "applied", sbGreen(), false})
	}
	if len(items) == 0 {
		return
	}
	sub := spacefile.SharedName
	if from := teamFrom(items[0].c.From, gtx.Now); from != "" {
		sub += " · " + from
	}
	p.heading("from-team", "From the team", sub)
	w := &u.settings.win.sp
	for _, it := range items {
		it := it
		allow := w.click("btn:team-allow:" + it.c.Key)
		if it.allow && allow.Clicked(gtx) {
			u.sink.Push(core.AllowTeamChanges{SpaceID: p.sp.ID, Keys: []string{it.c.Key}})
			u.forgetSpaceRead(p.sp.ID)
		}
		p.add(0, u.area("team-change:"+it.c.Key, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(labelWidth), gtx.Dp(labelWidth)
								return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, it.c.Label)
									l.MaxLines = 2
									return l.Layout(gtx)
								})
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								font := theme.FontUI
								if it.c.Script {
									font = theme.FontMono
								}
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										l := u.label(font, theme.TextSizeNote, theme.Text, changeValue(it.c.Was)+" → "+changeValue(it.c.Now))
										l.MaxLines = 2
										return l.Layout(gtx)
									}),
									vspace(3),
									layout.Rigid(u.noteColour(teamChangeMeans(it.c), theme.TextDim)),
								)
							}),
							hspace(12),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(u.area("team-change-state:"+it.c.Key, u.label(theme.FontUI, theme.TextSizeSmall, it.ink, it.state).Layout)),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !it.allow {
											return layout.Dimensions{}
										}
										return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.quietLink(gtx, allow, "btn:team-allow:"+it.c.Key, "Allow")
										})
									}),
								)
							}),
						)
					})
				}),
				layout.Rigid(hline(theme.Border)),
			)
		}), "overview.team:"+it.c.Key)
	}
}

func (u *UI) teamWaitLine(gtx layout.Context, d *dialogState, sp core.Space) layout.Dimensions {
	asking := sp.Team.Asking()
	if len(asking) == 0 || d.spaceTab == spaceTabOverview {
		return layout.Dimensions{}
	}
	c := u.settings.win.sp.click("btn:team-wait-review")
	if c.Clicked(gtx) {
		w := &u.settings.win.sp
		if w.open == nil {
			w.open = map[string]bool{}
		}
		w.open["btn:team-review"] = true
		u.showSpacePage(sp, spaceTabOverview)
	}
	text := plural(len(asking), "team change waits", "team changes wait") + " for you: agents keep the old until you answer"
	return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.area("settings:team-wait", func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), text)
				l.MaxLines = 0
				return l.Layout(gtx)
			})),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, c, "btn:team-wait-review", "Review…")
			}),
		)
	})
}
