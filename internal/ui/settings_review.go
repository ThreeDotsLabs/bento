package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type reviewSettings struct {
	group      core.ReviewGroup
	above      widget.Editor
	fold       widget.Bool
	counted    widget.Bool
	rules      map[review.Rule]review.RuleSetting
	signals    map[review.Signal]*widget.Bool
	groupBtns  [3]widget.Clickable
	effectBtns map[review.Rule]*[3]widget.Clickable
	points     map[review.Rule]*widget.Editor
	patterns   widget.Clickable
	reset      widget.Clickable
	list       widget.List
}

var reviewGroups = []struct {
	group core.ReviewGroup
	id    string
}{{core.GroupNever, "never"}, {core.GroupAbove, "above"}, {core.GroupAlways, "always"}}

func (s *reviewSettings) seed(r core.ReviewSettings) {
	s.group = r.Group
	s.above.SingleLine, s.above.Filter = true, "0123456789"
	above := r.GroupAbove
	if above <= 0 {
		above = core.DefaultGroupAbove
	}
	s.above.SetText(strconv.Itoa(above))
	s.fold.Value, s.counted.Value = !r.KeepInPlace, !r.FoldedNotReviewed
	s.rules = map[review.Rule]review.RuleSetting{}
	s.effectBtns = map[review.Rule]*[3]widget.Clickable{}
	s.points = map[review.Rule]*widget.Editor{}
	cfg := reviewConfig(r)
	for _, rule := range review.Rules {
		s.rules[rule] = cfg.Rule(rule)
		s.effectBtns[rule] = &[3]widget.Clickable{}
		ed := &widget.Editor{SingleLine: true, Filter: "-−0123456789"}
		s.points[rule] = ed
	}
	s.seedPoints()
	s.signals = map[review.Signal]*widget.Bool{}
	for _, sig := range review.Signals {
		s.signals[sig] = &widget.Bool{Value: r.SignalOn(string(sig))}
	}
	s.list.Axis = layout.Vertical
}

func (s *reviewSettings) seedPoints() {
	for rule, ed := range s.points {
		p := s.rules[rule].Points
		if p == 0 {
			p = review.LowerPoints(rule)
		}
		ed.SetText(strconv.Itoa(p))
	}
}

func reviewConfig(r core.ReviewSettings) review.Config {
	cfg := review.Config{Rules: map[review.Rule]review.RuleSetting{}, SignalsOff: map[review.Signal]bool{}}
	for name, set := range r.Rules {
		cfg.Rules[review.Rule(name)] = review.RuleSetting{Effect: review.Effect(set.Effect), Points: set.Points}
	}
	for _, sig := range r.SignalsOff {
		cfg.SignalsOff[review.Signal(sig)] = true
	}
	return cfg
}

func (s *reviewSettings) resetRules() {
	for _, rule := range review.Rules {
		s.rules[rule] = review.DefaultRule(rule)
	}
	s.seedPoints()
	for _, b := range s.signals {
		b.Value = true
	}
}

func (s *reviewSettings) staged(rule review.Rule) review.RuleSetting {
	set := s.rules[rule]
	if set.Effect != review.EffectLower {
		return review.RuleSetting{Effect: set.Effect}
	}
	if n, ok := pointsOf(s.points[rule].Text()); ok {
		set.Points = n
	} else if set.Points == 0 {
		set.Points = review.LowerPoints(rule)
	}
	return set
}

func (s *reviewSettings) commands(cur core.ReviewSettings) []core.Command {
	var out []core.Command
	above := cur.GroupAbove
	if n, err := strconv.Atoi(strings.TrimSpace(s.above.Text())); err == nil && n > 0 {
		above = n
		if n == core.DefaultGroupAbove {
			above = 0
		}
	}
	if s.group != cur.Group || above != cur.GroupAbove {
		out = append(out, core.SetReviewGrouping{Group: s.group, Above: above})
	}
	if s.fold.Value == cur.KeepInPlace {
		out = append(out, core.SetReviewKeepInPlace{On: !s.fold.Value})
	}
	if s.counted.Value == cur.FoldedNotReviewed {
		out = append(out, core.SetReviewCountFolded{On: s.counted.Value})
	}
	cfg := reviewConfig(cur)
	for _, rule := range review.Rules {
		want, have := s.staged(rule), cfg.Rule(rule)
		if want == have {
			continue
		}
		if want == review.DefaultRule(rule) {
			out = append(out, core.SetReviewRule{Rule: string(rule)})
			continue
		}
		out = append(out, core.SetReviewRule{Rule: string(rule), Effect: string(want.Effect), Points: want.Points})
	}
	for _, sig := range review.Signals {
		if on := s.signals[sig].Value; on != cur.SignalOn(string(sig)) {
			out = append(out, core.SetReviewSignal{Signal: string(sig), On: on})
		}
	}
	return out
}

type segLook struct {
	track, inset, padX unit.Dp
	text               unit.Sp
	trackR, segR       unit.Dp
}

var (
	segRegular = segLook{inset: 3, padX: 10, text: theme.TextSizeNote, trackR: 6, segR: 4}
	segSmall   = segLook{track: 22, inset: 2, padX: 8, text: theme.TextSizeSmall, trackR: 5, segR: 3}
)

func segLookOf(size buttonSize) segLook {
	if size == buttonSmall {
		return segSmall
	}
	return segRegular
}

func (u *UI) segmented(gtx layout.Context, id string, btns []*widget.Clickable, labels, ids []string, on int) layout.Dimensions {
	return u.segmentedTips(gtx, buttonRegular, id, btns, labels, ids, nil, on)
}

func (u *UI) segmentedSmall(gtx layout.Context, id string, btns []*widget.Clickable, labels, ids []string, on int) layout.Dimensions {
	return u.segmentedTips(gtx, buttonSmall, id, btns, labels, ids, nil, on)
}

func (u *UI) segmentedTips(gtx layout.Context, size buttonSize, id string, btns []*widget.Clickable, labels, ids, tips []string, on int) layout.Dimensions {
	look := segLookOf(size)
	segH := u.segHeight(gtx, look)
	children := make([]layout.FlexChild, len(btns))
	for i := range btns {
		i := i
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if i < len(tips) && tips[i] != "" {
				return u.textTip(gtx, id+":"+ids[i], tips[i], func(gtx layout.Context) layout.Dimensions {
					return u.segment(gtx, look, segH, id, btns, labels, ids, i, on)
				})
			}
			return u.segment(gtx, look, segH, id, btns, labels, ids, i, on)
		})
	}
	return u.segTrackOf(gtx, look, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *UI) segTrackOf(gtx layout.Context, look segLook, id string, row layout.Widget) layout.Dimensions {
	cell := gtx.Constraints.Min
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	dims := u.segTrackBox(gtx, look, id, row)
	call := m.Stop()
	off := 0
	if cell.Y > dims.Size.Y {
		off = (cell.Y - dims.Size.Y) / 2
	}
	func() {
		defer op.Offset(image.Pt(0, off)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
	}()
	return layout.Dimensions{Size: image.Pt(max(dims.Size.X, cell.X), max(dims.Size.Y, cell.Y)), Baseline: dims.Baseline}
}

func (u *UI) segTrackBox(gtx layout.Context, look segLook, id string, row layout.Widget) layout.Dimensions {
	return labelledBox("segmented:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(look.trackR)
				fillRoundRect(gtx, gtx.Constraints.Min, segTrack(), r)
				u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Border, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(look.inset).Layout(gtx, row)
			},
		)
	})(gtx)
}

func (u *UI) segHeight(gtx layout.Context, look segLook) int {
	trackH := gtx.Dp(look.track)
	if look.track == 0 {
		trackH = u.buttonHeight(gtx, buttonRegular)
	}
	return trackH - 2*gtx.Dp(look.inset)
}

func (u *UI) segFace(gtx layout.Context, look segLook, on, held, over bool) layout.Dimensions {
	r := gtx.Dp(look.segR)
	switch {
	case on:
		fillRoundRect(gtx, gtx.Constraints.Min, segmentOn(), r)
		if theme.Current() == theme.Light {
			u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.BorderLight, r)
		}
	case held || over:
		fillRoundRect(gtx, gtx.Constraints.Min, segOver(held), r)
	}
	return layout.Dimensions{Size: gtx.Constraints.Min}
}

func segTrack() color.NRGBA {
	if theme.Current() == theme.Light {
		return theme.SurfaceRaised
	}
	return theme.Bg
}

func segOver(held bool) color.NRGBA {
	t := float32(0.06)
	if held {
		t = 0.10
	}
	return theme.Mix(segTrack(), theme.Text, t)
}

func segmentOn() color.NRGBA {
	if theme.Current() == theme.Light {
		return theme.Popup
	}
	return theme.Mix(theme.SurfaceRaised, theme.Text, 0.14)
}

func (u *UI) segment(gtx layout.Context, look segLook, height int, id string, btns []*widget.Clickable, labels, ids []string, i, on int) layout.Dimensions {
	return btns[i].Layout(gtx, labelledBox(id+":"+ids[i], func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(i == on).Add(gtx.Ops)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return u.segFace(gtx, look, i == on, u.held(btns[i], id+":"+ids[i]), btns[i].Hovered())
			},
			func(gtx layout.Context) layout.Dimensions {
				c, font := theme.TextDim, theme.FontUIMedium
				if look.text == theme.TextSizeSmall {
					font = theme.FontUI
				}
				if i == on {
					c, font = theme.Text, theme.FontUIBold
				}
				return layout.Inset{Left: look.padX, Right: look.padX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(0, height)
					return layout.Center.Layout(gtx, u.label(font, look.text, c, labels[i]).Layout)
				})
			},
		)
	}))
}

func (u *UI) reviewPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.review
	for i, g := range reviewGroups {
		if s.groupBtns[i].Clicked(gtx) {
			s.group = g.group
		}
	}
	for _, rule := range review.Rules {
		for i, e := range review.Effects {
			if s.effectBtns[rule][i].Clicked(gtx) {
				set := s.rules[rule]
				set.Effect = e
				s.rules[rule] = set
			}
		}
	}
	if s.reset.Clicked(gtx) {
		s.resetRules()
	}
	if s.patterns.Clicked(gtx) {
		u.openSpaceReviewFromSettings()
	}
	b := u.newRows(pageReview)
	u.reviewRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) reviewRows(b *pageRows) {
	s := &u.settings.review
	on := 1
	for i, g := range reviewGroups {
		if g.group == s.group {
			on = i
		}
	}
	groupLabels := []string{"Never", "Above " + strings.TrimSpace(s.above.Text()) + " files", "Always"}

	b.section("files", "Changed files")
	b.note("How the Commit and Pull Requests windows list what changed. The Importance / Path switch in each window still works; this is where a window starts.")
	b.widget(12, func(gtx layout.Context) layout.Dimensions {
		btns := []*widget.Clickable{&s.groupBtns[0], &s.groupBtns[1], &s.groupBtns[2]}
		ids := []string{"never", "above", "always"}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, "Group by importance").Layout),
			hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segmented(gtx, "settings:review-group", btns, groupLabels, ids, on)
			}),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.group != core.GroupAbove {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.numberField("settings:review-above", &s.above, 44)),
					hspace(6),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "files").Layout),
				)
			}),
		)
	})
	b.entry("settings:review-group:above", "Group by importance")
	b.problem("settings:review-above")
	b.note("\"Never\": the plain directory tree; the rules below still apply in place.")
	b.widget(10, u.checkbox("settings:review-fold", &s.fold, "Fold files that need no review"))
	b.entry("settings:review-fold", "Fold files that need no review")
	b.hint("Off: they stay where they are, dimmed and tagged.")
	b.check("settings:review-counted", &s.counted, "Count folded files as reviewed")

	b.section("rules", "What needs less review")
	b.note("Each rule can fold a file away, lower its score, or do nothing. The reason is always on the file's hover. Which files are generated, vendored or fixtures is set per space.")
	b.widget(10, func(gtx layout.Context) layout.Dimensions {
		return u.reviewRuleRow(gtx, "", "Rule", "Matches", nil, nil)
	})
	for _, rule := range review.Rules {
		b.widget(0, func(gtx layout.Context) layout.Dimensions {
			set := s.rules[rule]
			on := 0
			for i, e := range review.Effects {
				if e == set.Effect {
					on = i
				}
			}
			btns := s.effectBtns[rule]
			effect := func(gtx layout.Context) layout.Dimensions {
				return u.segmented(gtx, "settings:review-rule:"+string(rule), []*widget.Clickable{&btns[0], &btns[1], &btns[2]}, []string{"Fold", "Lower", "Off"}, []string{"fold", "lower", "off"}, on)
			}
			var points layout.Widget
			if set.Effect == review.EffectLower {
				points = u.numberField("settings:review-points:"+string(rule), s.points[rule], 44)
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
				layout.Rigid(hline(theme.BorderLight)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.reviewRuleRow(gtx, string(rule), rule.Label(), rule.Matches(), effect, points)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					id := "settings:review-points:" + string(rule)
					if u.settings.bad[id] == "" {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min.X = 0
					return layout.Inset{Bottom: 4}.Layout(gtx, u.problemLine(id))
				}),
			)
		})
		b.found("settings:review-rule:"+string(rule)+":fold", rule.Label(), rule.Matches())
	}
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, u.noteColour("Fold: into \"No review needed\", or under the first file for identical changes. Lower: stays in the tiers with minus points. Off: the rule is ignored.", theme.TextDim)),
			hspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &s.reset, "settings:review-reset", "Reset to defaults")
					}),
					vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &s.patterns, "settings:review-patterns", "Patterns of this space…")
					}),
				)
			}),
		)
	})
	b.entry("settings:review-patterns", "Patterns of this space…")

	b.section("signals", "What needs more attention")
	b.note("The positive signals. Turn one off and its points disappear from every score.")
	for _, sig := range review.Signals {
		name, points, _ := strings.Cut(sig.Label(), " (")
		b.check("settings:review-signal:"+string(sig), s.signals[sig], name)
		b.hint(strings.TrimSuffix(points, ")"))
	}

	b.section("comments", "Review comments")
	b.note("Comments reach an agent by typing into its terminal. With channels, agents started as plain claude get them through Claude Code's channel API instead (research preview), even while a prompt is on screen. Applies to agents started afterwards.")
	b.check("settings:channels", &u.settings.channels, "Deliver through Claude Code channels")
	b.widget(12, layout.Spacer{}.Layout)
}

func (u *UI) reviewRuleRow(gtx layout.Context, rule, name, matches string, effect, points layout.Widget) layout.Dimensions {
	header := effect == nil
	font, size, c := theme.FontUI, theme.TextSize, theme.Text
	if header {
		font, size, c = theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim
	}
	return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := gtx.Dp(26)
				if rule != "" {
					smallIconColour(gtx, u.ruleIcon(review.Rule(rule)), theme.IconInline, theme.TextDim)
				}
				return layout.Dimensions{Size: image.Pt(w, gtx.Dp(theme.IconInline))}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(180), gtx.Dp(180)
				return u.label(font, size, c, name).Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, matches)
				if header {
					l = u.label(font, size, c, matches)
				}
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(170)
				if header {
					return u.label(font, size, c, "Effect").Layout(gtx)
				}
				return effect(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(56), gtx.Dp(56)
				switch {
				case header:
					return layout.E.Layout(gtx, u.label(font, size, c, "Points").Layout)
				case points == nil:
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}
				return layout.E.Layout(gtx, points)
			}),
		)
	})
}

func (u *UI) openSpaceReviewFromSettings() {
	sp, ok := u.state.Space(u.state.ActiveSpaceID)
	if !ok {
		return
	}
	u.stackDialog(func() { u.openSpaceSettingsOn(sp, spaceTabReview) })
}
