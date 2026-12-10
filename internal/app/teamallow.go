package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const changeParamTeamAllow = "team_allow"

type teamAllowArgs struct {
	Space string   `json:"space"`
	Keys  []string `json:"keys"`
	Why   string   `json:"why"`
}

func (a *App) teamAllowRows(sc toolScope, raw json.RawMessage) ([]core.ApprovalItem, error) {
	var args teamAllowArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %w", err)
	}
	if strings.TrimSpace(args.Why) == "" {
		return nil, errors.New("why is required: the fact that led to it, shown under the row")
	}
	ref := args.Space
	if ref == "" {
		if own, _, _, ok := a.State.Pane(sc.pane); ok {
			ref = string(own.ID)
		}
	}
	sp, err := a.settingSpace(sc, ref)
	if err != nil {
		return nil, err
	}
	keys := args.Keys
	if len(keys) == 0 {
		for _, c := range sp.Team.Asking() {
			keys = append(keys, c.Key)
		}
		if len(keys) == 0 {
			return nil, fmt.Errorf("nothing of %s's .bento/space.yml waits for the user's Allow: agents start with the team's values", sp.Name)
		}
	}
	var rows []core.ApprovalItem
	for _, key := range keys {
		row, err := a.teamAllowRow(sp, key, args.Why)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (a *App) teamAllowRow(sp core.Space, key, why string) (core.ApprovalItem, error) {
	i := slices.IndexFunc(sp.Team.Waiting, func(c core.TeamChange) bool { return c.Key == key })
	if i < 0 {
		return core.ApprovalItem{}, fmt.Errorf("%s's %s doesn't wait for the user's Allow: agents start with the team's value (get_settings)", sp.Name, key)
	}
	c := sp.Team.Waiting[i]
	ch := core.SettingChange{Key: key, SpaceID: sp.ID, SpaceName: sp.Name, Side: core.SideTeam, Label: c.Label, Why: why,
		Old: c.Was, Value: c.Now, OldLabel: shown(c.Was), ValueLabel: shown(c.Now)}
	if r, ok := spacesettings.Find(key); ok {
		ch.OldLabel, ch.ValueLabel = r.ValueLabel(c.Was), r.ValueLabel(c.Now)
		ch.Effect = r.EffectOf(c.Was, c.Now).Line()
		if ch.Label == "" {
			ch.Label = spacesettings.Name(key)
		}
	}
	ch.Direction = a.SpaceSettings(sp.Path).Direction(key, c.Was, c.Now).String()
	ch = withLets(ch, sp.Sandbox.Type)
	row := settingRow(ch)
	row.Params[changeParamTeamAllow] = "true"
	row.Editable = nil
	row.Title = "Allow the team's " + ch.Label + ": " + shown(ch.OldLabel) + " → " + shown(ch.ValueLabel)
	from := "not committed"
	if c.From.Hash != "" {
		from = "from " + cutHash(c.From.Hash) + " " + c.From.Subject
		if c.From.By != "" {
			from += " by " + c.From.By
		}
	}
	row.Detail = sp.Name + " · .bento/space.yml, " + from + " · " + ch.Direction + " · " + ch.Effect +
		" · every agent of " + sp.Name + " gets it from its next start, until you change it in " + sp.Name + "'s Settings"
	if c.Script {
		row.Detail += " · a script on your Mac: this allows its exact text"
	}
	return row, nil
}

func cutHash(h string) string {
	if len(h) > 9 {
		return h[:9]
	}
	return h
}

func (a *App) executeTeamAllow(it core.ApprovalItem, done rowDone, run func(...core.Command)) {
	sp, ok := a.State.Space(core.ID(it.Param(core.ChangeParamSpace)))
	if !ok {
		done.onErr(errors.New("the space is gone"))
		return
	}
	key := it.Param(core.ChangeParamKey)
	i := slices.IndexFunc(sp.Team.Waiting, func(c core.TeamChange) bool { return c.Key == key })
	if i < 0 {
		done.onErr(fmt.Errorf("%s no longer waits: it was allowed or the team took it back", key))
		return
	}
	if sp.Team.Waiting[i].Now != it.Param(core.ChangeParamValue) {
		done.onErr(fmt.Errorf("the team changed %s again since: stage it again to see the new value", key))
		return
	}
	run(core.AllowTeamChanges{SpaceID: sp.ID, Keys: []string{key}})
}
