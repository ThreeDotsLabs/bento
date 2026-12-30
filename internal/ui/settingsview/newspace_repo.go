package settingsview

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type draftRepo struct {
	read           string
	waits          []core.TeamChange
	trusted, shown bool
	restricted     widget.Clickable
	trust          widget.Clickable
	show           widget.Clickable
	pressed        *widget.Clickable
}

func (u *SettingsView) draftRepoWaits(d SettingsDialog) []core.TeamChange {
	dr := d.Draft()
	root := u.draftRoot(d)
	if dr.link != "" || dr.makeFolder || root == "" || u.draftSpace(d).NoGit {
		dr.repo.read, dr.repo.waits = "", nil
		return nil
	}
	read := root
	if dr.like != nil {
		read += "\x00" + dr.like.from
	}
	if read == dr.repo.read {
		return dr.repo.waits
	}
	var team []byte
	switch src, ok := u.SpaceSettings().(uiview.SpaceTextsSource); {
	case dr.like != nil:
		team, _ = dr.like.texts()
	case ok:
		team, _, _ = src.SpaceTexts(root)
	}
	repo := core.RepoKey(root)
	st := u.State().Sandboxing
	j := spacesettings.Judge{Record: st.Record(repo), Script: func(kind core.ScriptKind, text string) bool {
		_, ok := st.Allows(repo, kind, text)
		return ok
	}}
	dr.repo.read, dr.repo.waits = read, spacesettings.WaitsAtAdd(team, j)
	return dr.repo.waits
}

func (u *SettingsView) draftTrusted(d SettingsDialog) bool {
	dr := d.Draft()
	return dr != nil && dr.repo.trusted && dr.link == "" && len(u.draftRepoWaits(d)) > 0
}

func (u *SettingsView) newSpaceRepoGroup(gtx layout.Context, p *SpacePage) {
	d, dr := p.D, p.D.Draft()
	waits := u.draftRepoWaits(d)
	link := dr.link != ""
	if !link && len(waits) == 0 {
		return
	}
	r := &dr.repo
	if r.show.Clicked(gtx) {
		r.shown = !r.shown
	}
	p.Heading("new-space-repo", "What its files may do on your Mac", "")
	p.Add(0, func(gtx layout.Context) layout.Dimensions { return u.repoRadios(gtx, r, link, len(waits)) }, core.RepoTrustKey)
	if r.shown && !link {
		p.Add(8, func(gtx layout.Context) layout.Dimensions {
			sb := d.Sandbox().Sb.Type
			return u.Area("new-space-repo:rows", func(gtx layout.Context) layout.Dimensions {
				return u.repoChanges(gtx, p, u.repoMemOf(core.DraftSpaceID), waits, promptSandbox(waits, sb))
			})(gtx)
		}, "repository.rows")
	}
}

func (u *SettingsView) repoRadios(gtx layout.Context, r *draftRepo, link bool, waits int) layout.Dimensions {
	if link {
		r.trusted = false
	}
	picked := 0
	if r.trusted {
		picked = 1
	}
	u.Choices(gtx, []*widget.Clickable{&r.restricted, &r.trust}, picked, kit.ArrowMoves)
	for i, c := range []*widget.Clickable{&r.restricted, &r.trust} {
		if r.pressed != nil && r.pressed != c && gtx.Focused(c) {
			r.pressed = nil
		}
		if !c.Clicked(gtx) || i == 1 && link {
			continue
		}
		keyed := gtx.Focused(c) && r.pressed != c
		r.trusted = i == 1
		gtx.Execute(key.FocusCmd{Tag: c})
		if !keyed {
			r.pressed = c
		}
	}
	type radio struct {
		c          *widget.Clickable
		id, title  string
		line       string
		amber, off bool
	}
	trustLine := "Anyone who can change space.yml can run commands on your Mac."
	if link {
		trustLine = "After cloning, on the first prompt."
	}
	rows := []radio{
		{&r.restricted, "new-space-repo:restricted", "Restricted", "bento asks you before space.yml can change anything on your Mac.", false, false},
		{&r.trust, "new-space-repo:trusted", "Trusted", trustLine, true, link},
	}
	children := make([]layout.FlexChild, 0, len(rows))
	for i, rd := range rows {
		on := picked == i
		end := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
		if i == 1 && !link {
			end = func(gtx layout.Context) layout.Dimensions { return u.repoCount(gtx, r, waits) }
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := rd.id
			if rd.off {
				label += ":disabled"
			}
			ring := gtx.Source.Focused(rd.c) && r.pressed != rd.c
			row := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return inGroupRow(func(gtx layout.Context) layout.Dimensions {
					return u.repoRadioRow(gtx, rd.c, rd.id, rd.title, rd.line, on, ring, rd.amber, rd.off)
				})(gtx)
			}
			press := func(gtx layout.Context) layout.Dimensions {
				if rd.off {
					return u.GreyedMember(gtx, rd.c, u.Area(label, row))
				}
				return rd.c.Layout(gtx, kit.LabelledBox(label, row))
			}
			return hairedRow(gtx, i > 0, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, press), layout.Rigid(end))
			})
		}))
	}
	return InWell(gtx, wellAlone, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *SettingsView) repoCount(gtx layout.Context, r *draftRepo, waits int) layout.Dimensions {
	label := "Show…"
	if r.shown {
		label = "Hide"
	}
	return layout.Inset{Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Area("new-space-repo:count", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim,
				kit.Plural(waits, "setting of space.yml reaches", "settings of space.yml reach")+" your Mac.").Layout)),
			kit.Hspace(12),
			layout.Rigid(u.smallButton(&r.show, "btn:new-space-repo-show", label)),
		)
	})
}

func (u *SettingsView) repoRadioRow(gtx layout.Context, ringKey *widget.Clickable, id, title, line string, on, ring, amber, off bool) layout.Dimensions {
	nameInk, lineInk := theme.Text, theme.TextDim
	if off {
		nameInk, lineInk = theme.TextFaint, theme.TextFaint
	}
	return layout.Inset{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(presetDot)
				return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					dims := u.RadioDot(gtx, on)
					if ring {
						u.RingHere(gtx, ringKey, image.Rectangle{Max: dims.Size}, dims.Size.X/2)
					}
					return dims
				})
			}),
			kit.Hspace(presetGap),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				name := u.Area(id+":title", u.Label(theme.FontUIBold, theme.TextSize, nameInk, title).Layout)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if amber {
							return u.CautionBefore(gtx, id, name)
						}
						return name(gtx)
					}),
					layout.Rigid(u.Area(id+":line", u.NoteColour(line, lineInk))),
				)
			}),
		)
	})
}

type RadioGroup struct {
	Rows []*widget.Clickable
	On   int
}

func (u *SettingsView) NewSpaceRadios(d SettingsDialog) []RadioGroup {
	w := &u.Settings.Win.Sp
	runs := RadioGroup{On: -1}
	f := d.Sandbox()
	for _, c := range sandbox.Presets {
		if !sandbox.OnThisOS(c.Type) {
			continue
		}
		if f.Sb.Type == c.Type {
			runs.On = len(runs.Rows)
		}
		runs.Rows = append(runs.Rows, w.Click("sandbox-type:"+c.Type.Key()))
	}
	groups := []RadioGroup{runs}
	dr := d.Draft()
	if dr == nil || dr.link == "" && len(u.draftRepoWaits(d)) == 0 {
		return groups
	}
	on := 0
	if dr.repo.trusted {
		on = 1
	}
	return append(groups, RadioGroup{Rows: []*widget.Clickable{&dr.repo.restricted, &dr.repo.trust}, On: on})
}
