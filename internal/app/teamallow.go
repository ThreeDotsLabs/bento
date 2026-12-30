package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const changeParamTeamAllow = core.ChangeParamTeamAllow

const changeParamTeamSet = "team_set"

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
	set := teamSet(sp.Team)
	if len(set) == 0 {
		return nil, fmt.Errorf("nothing of %s's .bento/space.yml waits for the user's Allow: agents start with the values in use", sp.Name)
	}
	if len(args.Keys) > 0 {
		if err := wholeSet(sp, set, args.Keys); err != nil {
			return nil, err
		}
	}
	who := ""
	if own, wt, _, ok := a.State.Pane(sc.pane); ok && own.ID == sp.ID {
		if main, ok := own.MainCheckout(); ok && main.ID == wt.ID {
			who = a.callerName(sc.pane)
		}
	}
	return TeamAllowRows(a.State, sp, args.Why, who)
}

func TeamAllowRows(s *core.State, sp core.Space, why, who string) ([]core.ApprovalItem, error) {
	var rows []core.ApprovalItem
	set := teamSet(sp.Team)
	uncommitted := 0
	for _, c := range set {
		if c.From.Hash == "" {
			uncommitted++
		}
	}
	said := false
	for _, c := range set {
		row, err := teamAllowRowIn(s, sp, c.Key, why)
		if err != nil {
			return nil, err
		}
		if who != "" && c.From.Hash == "" {
			row.Detail += " · not committed, in the main checkout " + who + " works in: it may have written this change"
			if !said {
				row.Params[core.ChangeParamTeamWrote] = core.TeamAllowWrote(who, uncommitted)
				said = true
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func teamSet(t core.TeamSettings) []core.TeamChange {
	if asking := t.Asking(); len(asking) > 0 {
		return asking
	}
	return t.Waiting
}

func teamSetKeys(t core.TeamSettings, set []core.TeamChange) []string {
	if len(t.Asking()) > 0 {
		return nil
	}
	var keys []string
	for _, c := range set {
		keys = append(keys, c.Key)
	}
	return keys
}

func teamShownHash(set []core.TeamChange) string {
	h := sha256.Sum256([]byte(strings.Join(core.TeamShown(set), "\n")))
	return hex.EncodeToString(h[:8])
}

func wholeSet(sp core.Space, set []core.TeamChange, keys []string) error {
	var all []string
	for _, c := range set {
		all = append(all, c.Key)
	}
	for _, k := range keys {
		if !slices.Contains(all, k) {
			return fmt.Errorf("%s's %s doesn't wait for the user's Allow: what waits is %s (get_space_config)", sp.Name, k, strings.Join(all, ", "))
		}
	}
	if len(slices.Compact(slices.Sorted(slices.Values(keys)))) < len(all) {
		return fmt.Errorf("one Allow answers all of %s's space.yml, as its prompt in Settings › %s › Overview does: omit keys to propose the %d rows that wait (%s). To leave one thing out, the user sets that row for Only me", sp.Name, sp.Name, len(all), strings.Join(all, ", "))
	}
	return nil
}

func (a *App) teamAllowRow(sp core.Space, key, why string) (core.ApprovalItem, error) {
	return teamAllowRowIn(a.State, sp, key, why)
}

func teamAllowRowIn(s *core.State, sp core.Space, key, why string) (core.ApprovalItem, error) {
	set := teamSet(sp.Team)
	i := slices.IndexFunc(set, func(c core.TeamChange) bool { return c.Key == key })
	if i < 0 {
		return core.ApprovalItem{}, fmt.Errorf("%s's %s doesn't wait for the user's Allow: agents start with the value in use (get_space_config)", sp.Name, key)
	}
	c := set[i]
	sb := spacesettings.PromptSandbox(set, sp.Sandbox.Type)
	ch := core.SettingChange{Key: key, SpaceID: sp.ID, SpaceName: sp.Name, Side: core.SideTeam, Label: said.Marked(c.Label), Why: why,
		Old: c.Was, Value: c.Now, OldLabel: shown(c.Was), ValueLabel: spacesettings.PromptValue(c.Now)}
	if c.Was != "" {
		ch.OldLabel = spacesettings.PromptValue(c.Was)
	}
	if r, ok := spacesettings.Find(key); ok {
		ch.Effect = r.EffectOf(c.Was, c.Now).Line()
		if ch.Label == "" {
			ch.Label = spacesettings.Name(key)
		}
	}
	ch.Direction = core.DirectionLooser
	ch.Lets = oswords.Say(spacesettings.PromptSubIn(sp, set, c, sb, newWorktreesOnIn(s, sp)))
	row := settingRow(ch)
	row.Params[changeParamTeamAllow] = "true"
	row.Params[changeParamTeamSet] = teamShownHash(set)
	group := oswords.Say(spacesettings.PromptGroupTitle(spacesettings.PromptGroupOf(key, c.Now, sb), sp.Name, sb))
	row.Params[core.ChangeParamTeamTitle] = oswords.Say(spacesettings.PromptTitle(sp.Name, set, sb))
	row.Params[core.ChangeParamTeamGroup] = group
	row.Editable = nil
	row.Title = "Allow " + ch.Label + ": " + ch.ValueLabel
	from := "not committed"
	if c.From.Hash != "" {
		from = "from " + cutHash(c.From.Hash) + " " + c.From.Subject
		if c.From.By != "" {
			from += " by " + c.From.By
		}
	}
	row.Detail = group + " · " + ch.Lets +
		" · " + sp.Name + "'s .bento/space.yml, " + from +
		" · one Allow for all " + plural(len(set), "row", "rows") + " of it, as its prompt: every agent of " + sp.Name + " gets these values from its next start, until space.yml changes one"
	if c.Script {
		row.Detail += " · a script on your Mac: this allows its exact text"
	}
	return row, nil
}

func (a *App) newWorktreesOn(sp core.Space) string { return newWorktreesOnIn(a.State, sp) }

func newWorktreesOnIn(s *core.State, sp core.Space) string {
	if h, ok := s.RemEnv(sp.NewWorktreesOn); ok {
		return h.Name
	}
	return ""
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
	set := teamSet(sp.Team)
	if !slices.ContainsFunc(set, func(c core.TeamChange) bool { return c.Key == key }) {
		if a.setAllowedOnCard(it.ID, sp.ID) {
			done(rowResult{Note: "allowed with the rest of " + sp.Name + "'s space.yml"})
			return
		}
		done.onErr(fmt.Errorf("%s no longer waits: it was answered, or space.yml took it back", key))
		return
	}
	if it.Param(changeParamTeamSet) != teamShownHash(set) {
		done(rowResult{Err: fmt.Errorf("%s's space.yml changed since your card showed it: nothing was allowed", sp.Name), NoRetry: true,
			RetryWhy: "the card shows what it said before", StageAgain: "apply_team_changes again: the card then shows what it says now"})
		return
	}
	if card, ok := a.applyingCardOf(it.ID); ok {
		c, _ := a.State.Card(card)
		on := map[string]bool{}
		for _, o := range c.Items {
			if o.Kind == core.KindChangeSetting && o.Param(changeParamTeamAllow) == "true" && o.Param(core.ChangeParamSpace) == string(sp.ID) && !o.Off {
				on[o.Param(core.ChangeParamKey)] = true
			}
		}
		for _, w := range set {
			if !on[w.Key] {
				done.onErr(fmt.Errorf("one Allow answers all of %s's space.yml: %s was left out, so nothing was allowed. Approve every row of it, or answer in Settings › %s › Overview", sp.Name, w.Key, sp.Name))
				return
			}
		}
	}
	run(core.AllowTeamChanges{SpaceID: sp.ID, Keys: teamSetKeys(sp.Team, set), Shown: core.TeamShown(set)})
}

func (a *App) setAllowedOnCard(itemID, space core.ID) bool {
	id, ok := a.applyingCardOf(itemID)
	if !ok {
		return false
	}
	card, _ := a.State.Card(id)
	for _, o := range card.Items {
		if o.ID == itemID {
			return false
		}
		if o.Kind == core.KindChangeSetting && o.Param(changeParamTeamAllow) == "true" && o.Param(core.ChangeParamSpace) == string(space) && o.Result == core.ResultDone {
			return true
		}
	}
	return false
}
