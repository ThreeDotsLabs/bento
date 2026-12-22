package core

import (
	"encoding/json"
	"slices"
	"strings"
)

const KindChangeSetting ApprovalKind = "change_setting"

const (
	ChangeParamKey        = "key"
	ChangeParamSpace      = "space"
	ChangeParamSpaceName  = "space_name"
	ChangeParamSide       = "side"
	ChangeParamValue      = "value"
	ChangeParamOld        = "old"
	ChangeParamValueLabel = "value_label"
	ChangeParamOldLabel   = "old_label"
	ChangeParamLabel      = "label"
	ChangeParamDirection  = "direction"
	ChangeParamEffect     = "effect"
	ChangeParamWhy        = "why"
	ChangeParamSecret     = "secret"
	ChangeParamAfter      = "after"
	ChangeParamYours      = "yours_value"
	ChangeParamLets       = "lets"
	ChangeParamLetsShort  = "lets_short"
	ChangeParamOwn        = "own"
)

const (
	ParamReach     = "reach"
	ReachOutside   = "outside"
	ReachEvery     = "every"
	ReachWorktree  = "worktree"
	ParamReachName = "reach_name"
)

func ReachWords(reach string) string {
	switch reach {
	case ReachOutside:
		return "outside its space"
	case ReachEvery:
		return "every space"
	case ReachWorktree:
		return "not its worktree"
	}
	return ""
}

const (
	DirectionNeutral = "neutral"
	DirectionTighter = "tighter"
	DirectionLooser  = "looser"
)

type SettingChange struct {
	Key                  string
	SpaceID              ID
	SpaceName            string
	Side                 ChangeSide
	Value                string
	Old                  string
	ValueLabel, OldLabel string
	Label                string
	Direction            string
	Effect               string
	Why                  string
	Secret               bool
	After, Yours         string
	Lets, LetsShort      string
	Reach                string
	Own                  string
}

func (c SettingChange) InEffect() string {
	if c.After != "" {
		return c.After
	}
	return c.Value
}

func (c SettingChange) ThisMac() bool { return c.SpaceID == "" }

func (c SettingChange) Looser() bool {
	return c.Direction != DirectionNeutral && c.Direction != DirectionTighter
}

func (c SettingChange) Params() map[string]string {
	p := map[string]string{
		ChangeParamKey: c.Key, ChangeParamValue: c.Value, ChangeParamOld: c.Old,
		ChangeParamValueLabel: c.ValueLabel, ChangeParamOldLabel: c.OldLabel, ChangeParamLabel: c.Label,
		ChangeParamDirection: c.Direction, ChangeParamEffect: c.Effect, ChangeParamWhy: c.Why,
		ChangeParamLets: c.Lets, ChangeParamLetsShort: c.LetsShort,
	}
	if c.SpaceID != "" {
		p[ChangeParamSpace], p[ChangeParamSpaceName], p[ChangeParamSide] = string(c.SpaceID), c.SpaceName, string(c.Side)
	}
	if c.Secret {
		p[ChangeParamSecret] = "true"
	}
	if c.After != "" {
		p[ChangeParamAfter] = c.After
	}
	if c.Yours != "" {
		p[ChangeParamYours] = c.Yours
	}
	if c.Reach != "" {
		p[ParamReach] = c.Reach
	}
	if c.Own != "" {
		p[ChangeParamOwn] = c.Own
	}
	return p
}

func SettingChangeOf(it ApprovalItem) (SettingChange, bool) {
	if it.Kind != KindChangeSetting {
		return SettingChange{}, false
	}
	p := it.Param
	return SettingChange{
		Key: p(ChangeParamKey), SpaceID: ID(p(ChangeParamSpace)), SpaceName: p(ChangeParamSpaceName), Side: ChangeSide(p(ChangeParamSide)),
		Value: p(ChangeParamValue), Old: p(ChangeParamOld), ValueLabel: p(ChangeParamValueLabel), OldLabel: p(ChangeParamOldLabel),
		Label: p(ChangeParamLabel), Direction: p(ChangeParamDirection), Effect: p(ChangeParamEffect), Why: p(ChangeParamWhy),
		Secret: p(ChangeParamSecret) == "true", After: p(ChangeParamAfter), Yours: p(ChangeParamYours),
		Lets: p(ChangeParamLets), LetsShort: p(ChangeParamLetsShort), Reach: p(ParamReach),
		Own: p(ChangeParamOwn),
	}, true
}

func SettingChangeRef(space ID, side ChangeSide, key string) string {
	return "setting:" + string(space) + ":" + string(side) + ":" + key
}

func (c ApprovalCard) SettingChanges() []SettingChange {
	var out []SettingChange
	for _, it := range c.Items {
		if ch, ok := SettingChangeOf(it); ok && !it.Off {
			out = append(out, ch)
		}
	}
	return slices.Clip(out)
}

const (
	UseParamRuns     = "runs"
	UseParamAccount  = "account"
	UseParamSettings = "settings"
	UseParamWhy      = "why"
)

func NewSpaceSettings(it ApprovalItem) []SettingChange {
	var out []SettingChange
	if it.Kind != KindUseSpace || it.Param(UseParamSettings) == "" {
		return nil
	}
	if json.Unmarshal([]byte(it.Param(UseParamSettings)), &out) != nil {
		return nil
	}
	return out
}

func (c SettingChange) WidensNewSpace() bool {
	return c.Looser() && c.Key != "packages" && !strings.HasPrefix(c.Key, "tools.")
}

func ProposesSpace(it ApprovalItem) bool {
	return it.Kind == KindUseSpace && it.Param(UseParamRuns) != ""
}

func (c SettingChange) OwnRepos() []string {
	if c.Own == "" {
		return nil
	}
	return strings.Split(c.Own, ",")
}
