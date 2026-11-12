package ui

import (
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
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
	return sp, u.spaceConfigOf(sp, now)
}

func (u *UI) forgetSpaceConfig() {
	for k, c := range u.spaceCfgCache {
		c.at, c.read = time.Time{}, nil
		u.spaceCfgCache[k] = c
	}
}

func (u *UI) ruleMenu(gtx layout.Context, rule review.Rule, rest ...menuItem) []menuItem {
	sp, cfg := u.activeSpaceConfig(gtx.Now)
	personal := reviewConfig(u.state.Settings.Review)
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
	items := []menuItem{
		{id: "rule-head", label: rule.Label(), disabled: true},
		{id: "rule-fold", label: checkMark(cur.Effect == review.EffectFold) + "Fold", action: set(review.EffectFold)},
		{id: "rule-lower", label: checkMark(cur.Effect == review.EffectLower) + "Lower", hint: signed(points), action: set(review.EffectLower)},
		{id: "rule-off", label: checkMark(cur.Effect == review.EffectOff) + "Off", action: set(review.EffectOff)},
		separator(),
		{id: "rule-scope-head", label: "Apply To", disabled: true},
		{id: "rule-scope-space", label: checkMark(!u.ruleScopeAll) + "This Space (only me)", action: func() { u.ruleScopeAll = false }},
		{id: "rule-scope-all", label: checkMark(u.ruleScopeAll) + "All Spaces", action: func() { u.ruleScopeAll = true }},
		separator(),
		{id: "rule-settings", label: "Review Rules…", action: u.openReviewSettings},
	}
	if len(rest) > 0 {
		items = append(append(items, separator()), rest...)
	}
	return items
}

func (u *UI) openReviewSettings() {
	u.openSettingsOn(pageReview, "rules")
}

func (u *UI) alwaysReview(p string) {
	sp, ok := u.state.Space(u.state.ActiveSpaceID)
	if !ok {
		return
	}
	u.sink.Push(core.EditSpaceReview{SpaceID: sp.ID, Op: core.ReviewAddPattern, Glob: "!" + p, Is: string(review.IsAlways)})
	u.forgetSpaceConfig()
}
