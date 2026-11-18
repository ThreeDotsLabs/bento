package ui

import (
	"path"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const spaceConfigTTL = 2 * time.Second

type cachedSpaceConfig struct {
	cfg  spaceconfig.Config
	at   time.Time
	read chan spaceconfig.Config
}

func (u *UI) activeSpaceConfig(now time.Time) (core.Space, spaceconfig.Config) {
	sp, ok := u.state.Space(u.state.ActiveSpaceID)
	if !ok {
		return sp, spaceconfig.Config{}
	}
	return sp, u.SpaceConfigOf(sp, now)
}

func (u *UI) forgetSpaceConfig() {
	for k, c := range u.spaceCfgCache {
		c.at, c.read = time.Time{}, nil
		u.spaceCfgCache[k] = c
	}
}

func (u *UI) RuleMenu(gtx layout.Context, rule review.Rule, rest ...menus.MenuItem) []menus.MenuItem {
	sp, cfg := u.activeSpaceConfig(gtx.Now)
	personal := settingsview.ReviewConfig(u.state.Settings.Review)
	cur := personal.Rule(rule)
	if o, ok := cfg.Review.Rules[string(rule)]; ok && !u.ruleScopeAll {
		cur = review.Config{Rules: map[review.Rule]review.RuleSetting{rule: {Effect: review.Effect(o.Effect), Points: o.Points}}}.Rule(rule)
	}
	points := cur.Points
	if cur.Effect != review.EffectLower {
		points = review.LowerPoints(rule)
	}
	set := func(e review.Effect) func() {
		return func() {
			p := 0
			if e == review.EffectLower {
				p = points
			}
			if u.ruleScopeAll {
				u.sink.Push(core.SetReviewRule{Rule: string(rule), Effect: string(e), Points: p})
				return
			}
			u.sink.Push(core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewSetRule, Rule: string(rule), Effect: string(e), Points: p})
			u.forgetSpaceConfig()
		}
	}
	items := []menus.MenuItem{
		{Id: "rule-head", Label: rule.Label(), Disabled: true},
		{Id: "rule-fold", Label: codeview.CheckMark(cur.Effect == review.EffectFold) + "Fold", Action: set(review.EffectFold)},
		{Id: "rule-lower", Label: codeview.CheckMark(cur.Effect == review.EffectLower) + "Lower", Hint: uiview.Signed(points), Action: set(review.EffectLower)},
		{Id: "rule-off", Label: codeview.CheckMark(cur.Effect == review.EffectOff) + "Off", Action: set(review.EffectOff)},
		menus.Separator(),
		{Id: "rule-scope-head", Label: "Apply To", Disabled: true},
		{Id: "rule-scope-space", Label: codeview.CheckMark(!u.ruleScopeAll) + "This Space (only me)", Action: func() { u.ruleScopeAll = false }},
		{Id: "rule-scope-all", Label: codeview.CheckMark(u.ruleScopeAll) + "All Spaces", Action: func() { u.ruleScopeAll = true }},
		menus.Separator(),
		{Id: "rule-settings", Label: "Review Rules…", Action: u.OpenReviewSettings},
	}
	if len(rest) > 0 {
		items = append(append(items, menus.Separator()), rest...)
	}
	return items
}

func (u *UI) OpenReviewSettings() {
	u.OpenSettingsOn(uiview.PageReview, "rules")
}

func (u *UI) AlwaysReview(p string) {
	if _, ok := u.state.Space(u.state.ActiveSpaceID); !ok {
		return
	}
	sp, table, _ := u.reviewSetup()
	edits := []core.EditSpaceReview{{Op: core.ReviewAddPattern, Glob: "!" + p, Is: string(review.IsAlways)}}
	u.pushReviewEdits(sp, table, edits, path.Base(p)+" is always reviewed", "!"+p+" · only me")
}
