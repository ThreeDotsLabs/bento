package settingsview

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	cfg := ReviewConfig(r)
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

func ReviewConfig(r core.ReviewSettings) review.Config {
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
	cfg := ReviewConfig(cur)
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

func (u *SettingsView) Segmented(gtx layout.Context, id string, btns []*widget.Clickable, labels, ids []string, on int) layout.Dimensions {
	return u.SegmentedTips(gtx, kit.ButtonRegular, id, btns, labels, ids, nil, on)
}

func (u *SettingsView) SegmentedSmall(gtx layout.Context, id string, btns []*widget.Clickable, labels, ids []string, on int) layout.Dimensions {
	return u.SegmentedTips(gtx, kit.ButtonSmall, id, btns, labels, ids, nil, on)
}

func (u *SettingsView) SegmentedBar(gtx layout.Context, id string, btns []*widget.Clickable, labels, ids []string, on int) layout.Dimensions {
	return u.segmentedOf(gtx, uiview.SegBar, id, btns, labels, ids, nil, on)
}

func (u *SettingsView) SegmentedTips(gtx layout.Context, size kit.ButtonSize, id string, btns []*widget.Clickable, labels, ids, tips []string, on int) layout.Dimensions {
	return u.segmentedOf(gtx, uiview.SegLookOf(size), id, btns, labels, ids, tips, on)
}

func (u *SettingsView) segmentedOf(gtx layout.Context, look uiview.SegLook, id string, btns []*widget.Clickable, labels, ids, tips []string, on int) layout.Dimensions {
	segH := u.SegHeight(gtx, look)
	u.Choices(gtx, btns, on, kit.ArrowChooses)
	children := make([]layout.FlexChild, len(btns))
	for i := range btns {
		i := i
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if i < len(tips) && tips[i] != "" {
				return u.TextTip(gtx, id+":"+ids[i], tips[i], func(gtx layout.Context) layout.Dimensions {
					return u.Segment(gtx, look, segH, id, btns, labels, ids, i, on)
				})
			}
			return u.Segment(gtx, look, segH, id, btns, labels, ids, i, on)
		})
	}
	return u.SegTrackOf(gtx, look, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *SettingsView) SegmentedOff(gtx layout.Context, size kit.ButtonSize, id string, btns []*widget.Clickable, labels, ids, offs []string, on int) layout.Dimensions {
	look := uiview.SegLookOf(size)
	segH := u.SegHeight(gtx, look)
	u.Choices(gtx, btns, on, kit.ArrowChooses)
	children := make([]layout.FlexChild, len(btns))
	for i := range btns {
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if i < len(offs) && offs[i] != "" {
				return u.Tipped(gtx, "tooltip:"+id+":"+ids[i], offs[i], u.Area(id+":"+ids[i]+":disabled", func(gtx layout.Context) layout.Dimensions {
					return u.segmentFace(gtx, look, segH, labels[i], i == on, theme.TextFaint, false, false)
				}))
			}
			return u.Segment(gtx, look, segH, id, btns, labels, ids, i, on)
		})
	}
	return u.SegTrackOf(gtx, look, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *SettingsView) SegTrackOf(gtx layout.Context, look uiview.SegLook, id string, row layout.Widget) layout.Dimensions {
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

func (u *SettingsView) segTrackBox(gtx layout.Context, look uiview.SegLook, id string, row layout.Widget) layout.Dimensions {
	return kit.LabelledBox("segmented:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.WellFace(gtx, gtx.Constraints.Min)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(look.Inset).Layout(gtx, row)
			},
		)
	})(gtx)
}

func (u *SettingsView) SegHeight(gtx layout.Context, look uiview.SegLook) int {
	trackH := gtx.Dp(look.Track)
	if look.Track == 0 {
		trackH = u.ButtonHeight(gtx, kit.ButtonRegular)
	}
	return trackH - 2*gtx.Dp(look.Inset)
}

func (u *SettingsView) SegFace(gtx layout.Context, look uiview.SegLook, on, held, over bool) layout.Dimensions {
	trackH := u.SegHeight(gtx, look) + 2*gtx.Dp(look.Inset)
	kit.SegThumbFace(gtx, gtx.Constraints.Min, trackH, on, over, held)
	return layout.Dimensions{Size: gtx.Constraints.Min}
}

func (u *SettingsView) Segment(gtx layout.Context, look uiview.SegLook, height int, id string, btns []*widget.Clickable, labels, ids []string, i, on int) layout.Dimensions {
	return u.RingedInside(gtx, btns[i], gtx.Dp(look.SegR), func(gtx layout.Context) layout.Dimensions {
		return u.segmentLaid(gtx, look, height, id, btns, labels, ids, i, on)
	})
}

func (u *SettingsView) segmentLaid(gtx layout.Context, look uiview.SegLook, height int, id string, btns []*widget.Clickable, labels, ids []string, i, on int) layout.Dimensions {
	return btns[i].Layout(gtx, kit.LabelledBox(id+":"+ids[i], func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(i == on).Add(gtx.Ops)
		ink := theme.TextDim
		if i == on {
			ink = theme.Text
		}
		return u.segmentFace(gtx, look, height, labels[i], i == on, ink, u.Held(btns[i], id+":"+ids[i]), btns[i].Hovered())
	}))
}

func (u *SettingsView) segmentFace(gtx layout.Context, look uiview.SegLook, height int, label string, on bool, ink color.NRGBA, held, over bool) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return u.SegFace(gtx, look, on, held, over)
		},
		func(gtx layout.Context) layout.Dimensions {
			font := theme.FontUIMedium
			if on {
				font = theme.FontUIBold
			}
			return layout.Inset{Left: look.PadX, Right: look.PadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Pt(0, height)
				return layout.Center.Layout(gtx, u.Label(font, look.Text, ink, label).Layout)
			})
		},
	)
}

func (u *SettingsView) reviewPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.review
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
	b := u.NewRows(uiview.PageReview)
	u.reviewRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) reviewRows(b *PageRows) {
	s := &u.Settings.review
	b.Group("files", "Changed files", nil)
	group := func(gtx layout.Context) layout.Dimensions {
		on := 1
		for i, g := range reviewGroups {
			if g.group == s.group {
				on = i
			}
		}
		track := func(gtx layout.Context) layout.Dimensions {
			return u.LookTrack(gtx, "settings:review-group", []string{"never", "above", "always"}, []string{"Never", "Above", "Always"}, on, kit.ArrowChooses, func(i int) { s.group = reviewGroups[i].group })
		}
		if s.group != core.GroupAbove {
			return track(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(track),
			kit.Hspace(8),
			layout.Rigid(u.shortField("settings:review-above", &s.above, 52)),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "files").Layout),
		)
	}
	groupRow := LookRow{ID: "settings:review-group:above", Label: "Group by importance", Control: group}
	if u.Settings.bad["settings:review-above"] != "" {
		groupRow.LineW = u.problemLine("settings:review-above")
	}
	if s.group == core.GroupNever {
		groupRow.Line = "The plain directory tree; the rules below still apply in place."
	}
	b.Row(u.macRow("review.group", groupRow),
		"Initial grouping in the Commit and Pull Requests windows. You can still toggle Importance / Path in each window.")
	fold := LookRow{ID: "settings:review-fold", Label: "Fold files that need no review", Control: u.boolSwitch("settings:review-fold", &s.fold)}
	if !s.fold.Value {
		fold.Line = "When off, these files stay in place, dimmed and tagged."
	}
	b.Row(u.macRow("review.fold", fold), "")
	b.Row(u.macRow("review.count_folded_reviewed", LookRow{ID: "settings:review-counted", Label: "Count folded files as reviewed", Control: u.boolSwitch("settings:review-counted", &s.counted)}), "")

	b.GroupWithLead("rules", "What needs less review", "Fold puts a file under No review needed. Lower takes points from it, so it comes later. Off leaves it where it is.",
		func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &s.reset, "settings:review-reset", "Reset to Defaults", false)
		})
	rules := make([]TableRow, 0, len(review.Rules))
	for _, rule := range review.Rules {
		rules = append(rules, u.reviewRuleRow(rule))
	}
	b.Table([]Col{{Head: "Files", W: 176}, {Head: "How bento knows", Flex: 1, Dim: true, Wraps: true}, {Head: "What happens", W: 276, End: true}}, rules,
		"Fold moves matching files to \"No review needed\" (or under the first identical change); Lower subtracts points from their score; Off ignores the rule.")
	space := "this space"
	if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
		space = sp.Name
	}
	b.Row(LookRow{ID: "settings:review-patterns", Label: "Which files match", Control: func(gtx layout.Context) layout.Dimensions {
		return u.dimLink(gtx, &s.patterns, "settings:review-patterns", "Patterns of "+space+" ›")
	}}, "Which files are generated, vendored or fixtures is set per space: its patterns.")

	b.GroupWithLead("signals", "What needs more attention", "A file with more points comes first.", nil)
	signals := make([]TableRow, 0, len(review.Signals))
	for _, sig := range review.Signals {
		name, _, _ := strings.Cut(sig.Label(), " (")
		id := "settings:review-signal:" + string(sig)
		row := u.macRow("review.signals."+string(sig), LookRow{})
		signals = append(signals, TableRow{ID: id, Cells: []string{name, sig.Points()}, CellW: map[int]layout.Widget{2: controls(u.boolSwitch(id, s.signals[sig]), row.Word)}, Caution: row.Caution, Line: row.Line})
	}
	b.Table([]Col{{Head: "Files", W: 216}, {Head: "What it adds", Flex: 1, Dim: true, Wraps: true}, {W: 60}}, signals,
		"A positive signal: turn one off and its points disappear from every score.")

	b.Group("comments", "Review comments", nil)
	b.Row(u.macRow("review.channels", LookRow{ID: "settings:channels", Label: "Deliver through Claude Code channels", Control: u.boolSwitch("settings:channels", &u.Settings.channels)}),
		"Comments reach an agent by typing into its terminal. With channels, agents started as plain claude get them through Claude Code's channel API instead (research preview), even while a prompt is on screen. Applies to agents started afterwards.")

	u.treeRows(b)
}

func (u *SettingsView) reviewRuleRow(rule review.Rule) TableRow {
	s := &u.Settings.review
	id := "settings:review-rule:" + string(rule)
	row := u.macRow("review.rules."+string(rule), LookRow{})
	order := []review.Effect{review.EffectOff, review.EffectLower, review.EffectFold}
	level := func(gtx layout.Context) layout.Dimensions {
		on := max(slices.Index(order, s.rules[rule].Effect), 0)
		track := func(gtx layout.Context) layout.Dimensions {
			return u.LookTrack(gtx, id, []string{"off", "lower", "fold"}, []string{"Off", "Lower", "Fold"}, on, kit.ArrowChooses, func(i int) {
				set := s.rules[rule]
				set.Effect = order[i]
				s.rules[rule] = set
			})
		}
		if s.rules[rule].Effect != review.EffectLower {
			return controls(track, row.Word)(gtx)
		}
		return controls(track, u.shortField("settings:review-points:"+string(rule), s.points[rule], 48),
			u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "points").Layout, row.Word)(gtx)
	}
	out := TableRow{ID: id, Find: id + ":fold", Cells: []string{rule.Label(), uiview.UpperFirst(rule.Matches())}, CellW: map[int]layout.Widget{2: level}, Caution: row.Caution, Line: row.Line}
	if points := "settings:review-points:" + string(rule); u.Settings.bad[points] != "" {
		out.LineW = u.problemLine(points)
	}
	return out
}

func (u *SettingsView) openSpaceReviewFromSettings() {
	sp, ok := u.State().Space(u.State().ActiveSpaceID)
	if !ok {
		return
	}
	u.StackDialog(func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabReview) })
}
