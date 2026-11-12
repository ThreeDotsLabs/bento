package ui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type infoAllowedCounts struct {
	key                                            uint64
	built                                          bool
	spaceTools, spaceRepos, everyTools, everyReads int
}

func (u *UI) infoAllowedCount(c *infoPanel, sp core.Space, pane core.Pane) infoAllowedCounts {
	key := u.permsWorldKey() ^ uint64(len(sp.GitHub)) ^ uint64(len(u.state.Settings.Permissions.GitHub))<<20
	if a := c.allowed; a.built && a.key == key {
		return a
	}
	a := infoAllowedCounts{key: key, built: true}
	if u.mcpSrc != nil {
		for _, x := range pane.MCP {
			if mcp.Source(x.Source) == mcp.FromBento {
				continue
			}
			use := mcp.Use{Server: mcp.Server{Name: x.Name, Source: mcp.Source(x.Source), URL: x.URL, Transport: mcp.HTTP}, Route: mcp.Route(x.Route)}
			if x.URL == "" {
				use.Transport = mcp.Stdio
			}
			for _, r := range u.mcpSrc.MCPToolRows(sp.ID, use) {
				if r.NotListed || r.Permission.Rule != core.MCPRuleRuns || r.Permission.Level == core.LevelDefault {
					continue
				}
				if r.Permission.Level == core.LevelEverywhere {
					a.everyTools++
				} else {
					a.spaceTools++
				}
			}
		}
	}
	for _, row := range sp.GitHub {
		if row.Repo == core.EveryOtherRepo {
			continue
		}
		for _, ans := range row.Areas {
			if ans == core.GrantYes {
				a.spaceRepos++
				break
			}
		}
	}
	a.everyReads = len(u.state.Settings.Permissions.GitHub)
	c.allowed = a
	return a
}

func fromWords(tools, reads int, readNoun, readsNoun string) string {
	var parts []string
	if tools > 0 {
		parts = append(parts, plural(tools, "tool", "tools"))
	}
	if reads > 0 {
		parts = append(parts, plural(reads, readNoun, readsNoun))
	}
	return strings.Join(parts, ", ")
}

func (u *UI) infoAllowedSummary(c *infoPanel, sp core.Space, pane core.Pane) []infoSeg {
	own := len(u.state.StandingOf(pane.ID)) + len(u.shellGrantsOf(pane.ID))
	a := u.infoAllowedCount(c, sp, pane)
	var segs []infoSeg
	if own > 0 {
		segs = append(segs, infoSeg{text: plural(own, "answer", "answers") + " of its own"})
	}
	if w := fromWords(a.spaceTools, a.spaceRepos, "repository", "repositories"); w != "" {
		segs = append(segs, infoSeg{text: "from " + sp.Name + ": " + w})
	}
	if w := fromWords(a.everyTools, a.everyReads, "read", "reads"); w != "" {
		segs = append(segs, infoSeg{text: "from every space: " + w})
	}
	if len(segs) == 0 {
		segs = []infoSeg{{text: "only what bento lets every agent do"}}
	}
	return segs
}

func (u *UI) infoAllowedBody(gtx layout.Context, c *infoPanel, sp core.Space, pane core.Pane) layout.Dimensions {
	own := u.state.StandingOf(pane.ID)
	shells := u.shellGrantsOf(pane.ID)
	a := u.infoAllowedCount(c, sp, pane)
	var children []layout.FlexChild
	for _, g := range shells {
		children = append(children, u.shellGrantRow(c, g))
	}
	if len(own) == 0 && len(shells) == 0 {
		children = append(children, layout.Rigid(u.area("info-allowed:none", u.noteColour("Nothing of its own: an Allow for This Session on its prompt, or a read a start card allows its task, is listed here with Revoke.", theme.TextDim))))
	}
	for _, g := range own {
		k := standingKey(g)
		b := c.revoke[k]
		if b == nil {
			b = &widget.Clickable{}
			c.revoke[k] = b
		}
		title, sub := standingWords(g)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.area("info-allowed:"+k, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, title)
								l.MaxLines = 2
								return l.Layout(gtx)
							}),
							layout.Rigid(u.noteColour(sub, theme.TextDim)),
						)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.smallButton(gtx, b, "btn:info-revoke:"+k, "Revoke", false)
					}),
				)
			}))
		}))
	}
	line := func(id, lead, words, link string, click *widget.Clickable) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.area(id, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, lead+words).Layout)),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, click, "link:"+id, link, theme.TextSizeNote)
					}),
				)
			})
		})
	}
	children = append(children, line("info-allowed-space", "from "+sp.Name+": ", cmpOr(fromWords(a.spaceTools, a.spaceRepos, "repository", "repositories"), "bento's defaults"), "Space Settings…", &c.fromSpace))
	if w := fromWords(a.everyTools, a.everyReads, "read", "reads"); w != "" {
		children = append(children, line("info-allowed-everywhere", "from every space: ", w, "Settings › Permissions…", &c.fromEverywhere))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
