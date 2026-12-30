package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spaceicon"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

func (a *App) ownFolderArg(ctx context.Context, caller concierge.Caller, raw json.RawMessage) error {
	var args struct {
		Path string `json:"path"`
	}
	if err := decode(raw, &args); err != nil {
		return err
	}
	var refused error
	err := a.onLoop(ctx, func() {
		sp, _, _, ok := a.State.Pane(caller.ID)
		if !ok {
			refused = errNotAnAgent
			return
		}
		want := filepath.Clean(expandPath(a.Files, sp.Path))
		if filepath.Clean(expandPath(a.Files, strings.TrimSpace(args.Path))) != want {
			refused = fmt.Errorf("check_folder reads your own space's folder: path %s", sp.Path)
		}
	})
	if err != nil {
		return err
	}
	return refused
}

func (a *App) configureTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	switch t.Name {
	case "check_folder":
		if caller.Agent() {
			if err := a.ownFolderArg(ctx, caller, raw); err != nil {
				return nil, err
			}
		}
		return a.checkFolder(ctx, caller, raw)
	case "check_mac":
		return a.checkMac(ctx, caller)
	case "request_folder_read":
		return a.requestFolderRead(ctx, caller, t, raw)
	case "propose_space":
		return a.proposeSpace(ctx, caller, t, raw)
	case "commit":
		return a.teamCommitTool(ctx, caller, t, raw)
	}
	var out any
	var err error
	var draft *draftRows
	if t.Name == "get_settings" {
		if draft, err = a.readDraftRows(ctx, caller, raw); err != nil {
			return nil, err
		}
	}
	if t.Name == "propose_settings" && strings.Contains(string(raw), spacesettings.GitHubWritesKey) {
		a.readEveryOwnRepos(ctx)
	}
	if lerr := a.onLoop(ctx, func() {
		now := a.configureNow()
		switch t.Name {
		case "get_settings":
			out, err = a.getSettings(caller, raw, draft)
		case "propose_settings":
			out, err = a.proposeSettings(now, caller, t, raw)
		case "get_history":
			out, err = a.getHistory(now, caller, raw)
		case "list_accounts":
			if words, on := a.ownSignInWords(caller); on {
				out = words
				break
			}
			out = a.configureAccounts()
		case "list_mcp_servers":
			out, err = a.spaceServers(caller, raw)
		case "propose_permission":
			out, err = a.proposePermission(now, caller, t, raw)
		case "list_grants":
			out, err = a.listGrants(caller, raw)
		case "revoke_grant":
			out, err = a.revokeGrantTool(now, caller, t, raw)
		default:
			err = fmt.Errorf("unknown tool %s", t.Name)
		}
	}); lerr != nil {
		return nil, lerr
	}
	return out, err
}

func (a *App) configureNow() time.Time {
	if a.Clock != nil {
		return a.Clock()
	}
	return a.now()
}

type settingItem struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
	Space string `json:"space"`
	Side  string `json:"side"`
	Why   string `json:"why"`
}

func valueWord(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

var listRows = []string{"sandbox.except", "sandbox.ports", "sandbox.extras", "sandbox.built-inside", "packages", "review.patterns", "review.disabled"}

func spaceText(key string, v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any, map[string]any:
		b, _ := json.Marshal(v)
		return string(b)
	}
	s := strings.TrimSpace(valueWord(v))
	if s == "" {
		return ""
	}
	if slices.Contains(listRows, key) && !strings.HasPrefix(s, "[") {
		var parts []string
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p != "" {
				b, _ := json.Marshal(p)
				parts = append(parts, string(b))
			}
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	if n, ok := sizeIn(key, s); ok {
		return n
	}
	if strings.HasPrefix(key, "tools.") || key == "account" {
		if node, err := spacefile.ParseValue(s); err != nil || node == nil || node.Tag != "!!str" {
			b, _ := json.Marshal(s)
			return string(b)
		}
	}
	if _, err := spacefile.ParseValue(s); err != nil {
		b, _ := json.Marshal(s)
		return string(b)
	}
	return s
}

func sizeIn(key, s string) (string, bool) {
	unit := 0.0
	switch {
	case strings.HasSuffix(key, "-mb"):
		unit = 1
	case strings.HasSuffix(key, "-gb"):
		unit = 1.0 / 1024
	default:
		return "", false
	}
	t := strings.ToLower(strings.ReplaceAll(s, " ", ""))
	mult := 0.0
	switch {
	case strings.HasSuffix(t, "gb"):
		mult, t = 1024*unit, strings.TrimSuffix(t, "gb")
	case strings.HasSuffix(t, "mb"):
		mult, t = unit, strings.TrimSuffix(t, "mb")
	default:
		return "", false
	}
	n, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return "", false
	}
	return strconv.FormatFloat(n*mult, 'f', -1, 64), true
}

func outOfReach(key string, space bool) error {
	u, ok := appsettings.Refused(key)
	if !ok || space && u.HandOnly {
		return nil
	}
	if u.HandOnly {
		return fmt.Errorf("%s is the user's own, by hand: %s Show them where: Settings › %s", key, u.Why, u.Page)
	}
	return fmt.Errorf("%s is out of your reach: %s Say so, and that they change it in Settings › %s", key, u.Why, u.Page)
}

func (a *App) settingChange(sc toolScope, it settingItem, hasValue bool) (core.SettingChange, error) {
	key, err := canonicalKey(it.Key)
	if err != nil {
		return core.SettingChange{}, err
	}
	if key != "" && outOfReach(key, strings.TrimSpace(it.Space) != "") == nil && strings.TrimSpace(it.Why) == "" {
		return core.SettingChange{}, fmt.Errorf("%s: why is required: the user's words or the fact behind the change, shown under the row", key)
	}
	return a.judgeSetting(sc, it, hasValue)
}

func (a *App) judgeSetting(sc toolScope, it settingItem, hasValue bool) (core.SettingChange, error) {
	key, err := canonicalKey(it.Key)
	if err != nil {
		return core.SettingChange{}, err
	}
	why := strings.TrimSpace(it.Why)
	if key == "" {
		return core.SettingChange{}, errors.New("key is required: a key get_settings returns")
	}
	if err := outOfReach(key, strings.TrimSpace(it.Space) != ""); err != nil {
		return core.SettingChange{}, err
	}
	side := strings.TrimSpace(it.Side)
	if side != "" && side != "you" && side != "team" && side != string(core.SideMac) {
		return core.SettingChange{}, fmt.Errorf("%s: side is you or team, not %q", key, side)
	}
	if strings.TrimSpace(it.Space) == "" {
		ch, err := a.appChange(key, side, it.Value, hasValue, why)
		if r, _ := appsettings.Find(key); err == nil && agentCaller(sc) && r.Reach == appsettings.EverySpace {
			ch.Reach = core.ReachEvery
		}
		return ch, err
	}
	sp, err := a.settingSpace(sc, it.Space)
	if err != nil {
		return core.SettingChange{}, err
	}
	if name, ok := strings.CutPrefix(key, "tools."); ok && hasValue && strings.TrimSpace(valueWord(it.Value)) != "" {
		if err := toolsCantStart(sp, map[string]string{name: valueWord(it.Value)}, nil); err != nil {
			return core.SettingChange{}, err
		}
	}
	ch, err := a.spaceChange(sp, key, cmp.Or(side, "you"), it.Value, hasValue, why)
	if err == nil && a.outsideItsSpace(sc, sp.ID) {
		ch.Reach = core.ReachOutside
	}
	return ch, err
}

func agentCaller(sc toolScope) bool {
	return sc.pane != "" && sc.pane != core.CallerConcierge
}

func (a *App) outsideItsSpace(sc toolScope, space core.ID) bool {
	if !agentCaller(sc) {
		return false
	}
	own, _, _, ok := a.State.Pane(sc.pane)
	return ok && own.ID != space
}

func (a *App) settingsSpace(sc toolScope, ref string) (core.Space, string, error) {
	sp, err := a.findKnownSpace(sc, ref)
	if err != nil {
		return sp, "", err
	}
	if sc.allows(sp.ID) {
		return sp, "", nil
	}
	if !sc.sees(sp.ID) {
		return core.Space{}, "", cantSee(sp)
	}
	return sp, fmt.Sprintf("%s is another of the user's spaces: to change one of its settings, propose_settings with space %q, on your card marked outside your space", sp.Name, sp.Name), nil
}

func (a *App) settingSpace(sc toolScope, ref string) (core.Space, error) {
	if sc.space == "" {
		return a.findSpace(sc, ref)
	}
	sp, err := a.findKnownSpace(sc, ref)
	if err != nil {
		return core.Space{}, err
	}
	if !sc.sees(sp.ID) {
		return core.Space{}, fmt.Errorf("%w. Its settings you propose only where you see what is in progress: say so, and that the user changes them in %s Settings", cantSee(sp), sp.Name)
	}
	return sp, nil
}

func (a *App) appChange(key, side string, value any, hasValue bool, why string) (core.SettingChange, error) {
	r, ok := appsettings.Find(key)
	if !ok {
		if _, space := spacesettings.Find(key); space {
			return core.SettingChange{}, fmt.Errorf("%s is a space's setting: pass space (list_spaces names them)", key)
		}
		return core.SettingChange{}, fmt.Errorf("no setting %q on This Mac: use the keys get_settings returns", key)
	}
	if side == "team" {
		return core.SettingChange{}, fmt.Errorf("%s is a This Mac setting: it has no team side; omit side", key)
	}
	takes := ""
	if vals := r.ValuesOn(a.State, key); len(vals) > 0 {
		takes = "; it takes: " + strings.Join(vals, ", ")
	} else if r.Type == appsettings.Number {
		takes = fmt.Sprintf("; it takes a number from %s to %s", fmtNum(r.Min), fmtNum(r.Max))
	}
	if !hasValue {
		return core.SettingChange{}, fmt.Errorf("%s: value is required%s", key, takes)
	}
	v := valueWord(value)
	if _, err := r.Set(a.State, key, v); err != nil {
		return core.SettingChange{}, fmt.Errorf("%s: %v%s", key, err, takes)
	}
	old := r.Get(a.State, key)
	if strings.TrimSpace(old) == v {
		return core.SettingChange{}, fmt.Errorf("%s is %s already: nothing to change", key, cmp.Or(v, `""`))
	}
	ch := withLets(core.SettingChange{
		Key: key, Value: v, Old: old, ValueLabel: r.ValueLabel(v), OldLabel: r.ValueLabel(old),
		Label: appsettings.NameOn(a.State, key), Direction: appsettings.DirectionOn(a.State, key, old, v).String(), Effect: r.Effect.Line(), Why: why,
	}, core.SandboxNone)
	if strings.HasPrefix(key, core.AccountNameKeyPrefix) {
		ch.Lets = appsettings.RenameWords(a.State, key, old, v)
	}
	return ch, nil
}

func fmtNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func canonicalKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", nil
	}
	parts := spacefile.SplitPath(key)
	whole := spacefile.JoinPath(parts...)
	if _, ok := spacesettings.Find(whole); ok {
		return whole, nil
	}
	if _, ok := appsettings.Find(whole); ok {
		return whole, nil
	}
	var named []string
	for _, r := range spacesettings.Rows {
		rp := spacefile.SplitPath(r.Key)
		n := len(rp) - 1
		if rp[n] != "*" || len(parts) <= len(rp) || !spacefile.MatchPath(spacefile.JoinPath(rp[:n]...), spacefile.JoinPath(parts[:n]...)) {
			continue
		}
		name := spacefile.JoinPath(append(slices.Clone(parts[:n]), strings.Join(parts[n:], "."))...)
		if f := parts[len(parts)-1]; slices.Contains(valueFields[r.Key], f) {
			of := spacefile.JoinPath(append(slices.Clone(parts[:n]), strings.Join(parts[n:len(parts)-1], "."))...)
			return "", fmt.Errorf("%s: %s is a field of a value, which goes whole on its own key: %s with value {%s: …}. A name that ends in .%s is written in quotes: %s", key, f, of, f, f, name)
		}
		named = append(named, name)
	}
	switch len(named) {
	case 0:
		return whole, nil
	case 1:
		return named[0], nil
	}
	return "", fmt.Errorf("%s could be %s: write the name in quotes, as the key you mean", key, strings.Join(named, " or "))
}

var valueFields = map[string][]string{
	"sandbox.folders.*":    {"at", "read-only"},
	"sandbox.secrets.*":    {"run", "env", "keychain", "from-file", "file", "for", "required", "signin", "then"},
	"sandbox.services.*":   {"run", "health", "secrets"},
	"sandbox.caches.*":     {"path", "volume", "start", "env"},
	"sandbox.env.*":        {"from-mac"},
	"sandbox.image.args.*": {"run", "every"},
	"accounts.*":           {"for", "kind", "key", "gateway", "gets"},
}

func (a *App) spaceChange(sp core.Space, key, side string, value any, hasValue bool, why string) (core.SettingChange, error) {
	r, ok := spacesettings.Find(key)
	if !ok {
		if _, app := appsettings.Find(key); app {
			return core.SettingChange{}, fmt.Errorf("%s is a This Mac setting, not %s's: omit space", key, sp.Name)
		}
		if group, ok := spacesettings.Find(key + ".x"); ok && group.Key == key+".*" {
			return core.SettingChange{}, fmt.Errorf("%s is one row per name: %s.<name> (%s), one item each, with its value", key, key, group.HelpForAgent())
		}
		return core.SettingChange{}, fmt.Errorf("no setting %q in %s: use the keys get_settings returns for it", key, sp.Name)
	}
	if side == string(core.SideMac) && r.Files != spacesettings.InMac {
		return core.SettingChange{}, fmt.Errorf("%s: side is you or team, not %q", key, side)
	}
	if r.Files == spacesettings.InMac {
		if spacesettings.Proposable(key) {
			return a.macChange(sp, r, key, side, value, hasValue, why)
		}
		hint := "the user changes it on " + sp.Name + "'s " + r.Page() + " page"
		switch key {
		case "mac.server-reviews":
			hint = "a server waiting for review is propose_permission's use"
		case "mac.script-consent":
			hint = "a script's own row is " + spacesettings.ScriptKeyPrefix + "<kind> (get_settings lists the space's)"
		}
		return core.SettingChange{}, fmt.Errorf("%s is kept by bento on this Mac, not in a file: %s", key, hint)
	}
	if side == string(core.SideTeam) && r.Files&spacesettings.InTeam == 0 {
		return core.SettingChange{}, fmt.Errorf("%s is the user's own, never the team's: omit side", key)
	}
	ch := core.SettingChange{Key: key, SpaceID: sp.ID, SpaceName: sp.Name, Side: core.ChangeSide(side), Label: spacesettings.Name(key), Why: why}
	set := a.SpaceSettings(sp.Path)
	team, you := set.Sides()
	if key == editsKey && allowEnded(sp) && spacefile.SameValue(you[key], string(core.EditsAllow)) {
		you = maps.Clone(you)
		you[key] = "ask"
	}
	teamText, onTeam := team[key]
	yourText, yours := you[key]
	old := ""
	switch {
	case yours:
		old = yourText
	case onTeam:
		old = teamText
	}
	if side == "team" {
		old = ""
		if onTeam {
			old = teamText
		}
	}
	ch.Old, ch.OldLabel = old, r.ValueLabel(old)
	if strings.HasPrefix(r.Key, "sandbox.secrets.") {
		if hasValue && valueWord(value) != "" {
			return core.SettingChange{}, errors.New("never send a secret's value: send the key alone; the user pastes the value on the card")
		}
		ch.Secret, ch.Direction, ch.Effect = true, core.DirectionLooser, r.Effect.Line()
		ch.Value, ch.ValueLabel = "", "pasted by the user on the card"
		return withLets(ch, sp.Sandbox.Type), nil
	}
	if !hasValue {
		takes := ""
		if vals := r.Values(); len(vals) > 0 {
			takes = "; it takes: " + strings.Join(vals, ", ")
		}
		return core.SettingChange{}, fmt.Errorf("%s: value is required%s (\"\" takes it out of the file)", key, takes)
	}
	text := spaceText(key, value)
	if why := r.Takes(text); why != "" {
		return core.SettingChange{}, fmt.Errorf("%s: %s", key, why)
	}
	if r.Key == "sandbox.folders.*" && text != "" {
		parts := spacefile.SplitPath(key)
		if p := spacefile.FolderProblem(parts[len(parts)-1], text); p != "" {
			return core.SettingChange{}, fmt.Errorf("%s: %s", key, p)
		}
	}
	if key == "account" && text != "" {
		if _, ok := a.accountByName(sp.ID, valueWord(value)); !ok {
			return core.SettingChange{}, fmt.Errorf("no account %q: list_accounts names them", valueWord(value))
		}
	}
	mine := you
	if side == "team" {
		mine = team
	}
	if cur, ok := mine[key]; ok && spacefile.SameValue(cur, text) || !ok && text == "" {
		return core.SettingChange{}, fmt.Errorf("%s's %s is %s on side %s already: nothing to change", sp.Name, key, cmp.Or(text, "not set"), side)
	}
	ch.Value, ch.ValueLabel = text, r.ValueLabel(text)
	after := text
	switch {
	case side == "you" && text == "" && onTeam:
		after = teamText
		ch.After, ch.ValueLabel = teamText, r.ValueLabel(teamText)+" (the team's)"
	case side == "team" && yours:
		ch.Yours = yourText
	}
	ch.Direction = set.Direction(key, old, after).String()
	ch.Effect = r.EffectOf(old, after).Line()
	return withLets(ch, sp.Sandbox.Type), nil
}

func (a *App) macChange(sp core.Space, r spacesettings.Row, key, side string, value any, hasValue bool, why string) (core.SettingChange, error) {
	if side == "team" {
		return core.SettingChange{}, fmt.Errorf("%s is kept by bento on this Mac: it has no team side; omit side", key)
	}
	if !hasValue {
		takes := ""
		if vals := r.Values(); len(vals) > 0 {
			takes = "; it takes: " + strings.Join(vals, ", ")
		}
		return core.SettingChange{}, fmt.Errorf("%s: value is required%s", key, takes)
	}
	scripts := a.SpaceSettings(sp.Path).File.Scripts()
	old, ok := spacesettings.MacText(a.State, sp, scripts, key)
	if !ok {
		return core.SettingChange{}, fmt.Errorf("no setting %q in %s: get_settings lists its scripts' rows", key, sp.Name)
	}
	text := strings.TrimSpace(spaceText(key, value))
	if _, err := spacesettings.MacCommand(a.State, sp, scripts, key, text); err != nil {
		if spacefile.SameValue(old, text) {
			return core.SettingChange{}, fmt.Errorf("%s's %s is %s already: nothing to change", sp.Name, key, cmp.Or(text, "not set"))
		}
		return core.SettingChange{}, err
	}
	if spacefile.SameValue(old, text) {
		return core.SettingChange{}, fmt.Errorf("%s's %s is %s already: nothing to change", sp.Name, key, cmp.Or(text, "not set"))
	}
	ch := core.SettingChange{Key: key, SpaceID: sp.ID, SpaceName: sp.Name, Side: core.SideMac, Label: spacesettings.Name(key), Why: why,
		Old: old, OldLabel: r.ValueLabel(old), Value: text, ValueLabel: r.ValueLabel(text),
		Direction: r.Direction(old, text).String(), Effect: r.Effect.Line()}
	if key == core.RepoTrustKey {
		ch.Lets = repoTrustLets(sp.Name, text)
	}
	return ch, nil
}

func repoTrustLets(space, value string) string {
	if value == core.RepoTrustTrusted {
		return oswords.Say(core.RepoTrustLine(space) + " " + core.RepoTrustRisk)
	}
	return "What " + space + "'s space.yml sets now stays allowed; its next change that loosens waits for you."
}

func (a *App) judgeCommand(caller core.ID, ch core.SettingChange, call []core.SettingChange) (core.SettingChange, bool) {
	if ch.Key != "agent.command" || ch.ThisMac() {
		return ch, false
	}
	var runs []spacesettings.RunsIn
	add := func(o core.SettingChange) {
		if o.Key == runsInKey && o.SpaceID == ch.SpaceID {
			runs = append(runs, spacesettings.RunsIn{Team: o.Side == core.SideTeam, Text: o.Value})
		}
	}
	if card, ok := a.State.ProposalOf(caller); ok {
		for _, it := range slices.Concat(card.Items, card.Next) {
			if o, ok := core.SettingChangeOf(it); ok && !it.Off {
				add(o)
			}
		}
	}
	for _, o := range call {
		add(o)
	}
	sp, ok := a.State.Space(ch.SpaceID)
	if len(runs) == 0 || !ok {
		return ch, false
	}
	ch.Direction = a.SpaceSettings(sp.Path).DirectionWith(ch.Key, ch.Old, ch.InEffect(), runs).String()
	return withLets(ch, sp.Sandbox.Type), true
}

func (a *App) accountByName(space core.ID, name string) (core.Account, bool) {
	for _, kind := range []core.AgentKind{core.AgentClaude, core.AgentCodex} {
		if acc, ok := a.State.AccountNamed(space, kind, name); ok {
			return acc, true
		}
	}
	return core.Account{}, false
}

func (a *App) atOnce(ch core.SettingChange) bool {
	if sp, ok := a.State.Space(ch.SpaceID); ok && spacesettings.WakesAllow(sp, ch) {
		return false
	}
	return loosensNothing(ch) && !a.State.Settings.Concierge.AskFirst()
}

func settingWhere(ch core.SettingChange) string {
	if ch.ThisMac() {
		return "This Mac › " + ch.Label
	}
	if ch.Key == core.RepoTrustKey {
		return "Settings › " + ch.SpaceName + " › Overview › Repository"
	}
	page := "Sandbox"
	if r, ok := spacesettings.Find(ch.Key); ok {
		page = r.Page()
	}
	return ch.SpaceName + " › " + page + " › " + ch.Label + " (" + ch.Side.Tag() + ")"
}

func shown(v string) string { return cmp.Or(strings.TrimSpace(v), "not set") }

func afterWords(ch core.SettingChange) string {
	if ch.After != "" {
		return ch.ValueLabel + ", yours taken out of space.local.yml"
	}
	return shown(ch.Value)
}

func yoursStays(ch core.SettingChange) string {
	if ch.Yours == "" {
		return ""
	}
	label := ch.Yours
	if r, ok := spacesettings.Find(ch.Key); ok {
		label = r.ValueLabel(ch.Yours)
	}
	return "yours (" + label + ") stays in effect for you: this changes what teammates get"
}

func settingRow(ch core.SettingChange) core.ApprovalItem {
	row := core.ApprovalItem{Kind: core.KindChangeSetting, Ref: core.SettingChangeRef(ch.SpaceID, ch.Side, ch.Key), Params: ch.Params()}
	row.Title = ch.Label + ": " + cmp.Or(ch.OldLabel, shown(ch.Old)) + " → " + cmp.Or(ch.ValueLabel, shown(ch.Value))
	where := "This Mac"
	if !ch.ThisMac() {
		where = ch.SpaceName + " · " + ch.Side.Tag()
	}
	row.Detail = where + " · " + ch.Direction + " · " + ch.Effect
	if y := yoursStays(ch); y != "" {
		row.Detail += " · " + y
	}
	if ch.Secret {
		row.Problem = core.SecretWaits
		return row
	}
	row.Editable = []string{core.ChangeParamValue}
	return row
}

func (a *App) writeSettingChange(now time.Time, ch core.SettingChange) error {
	if ch.Secret {
		return errors.New("the secret's value wasn't pasted: nothing was written")
	}
	if ch.ThisMac() {
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			return fmt.Errorf("no setting %q on This Mac", ch.Key)
		}
		cmd, err := r.Set(a.State, ch.Key, ch.Value)
		if err != nil {
			return err
		}
		return a.Dispatch(now, cmd)
	}
	sp, ok := a.State.Space(ch.SpaceID)
	if !ok {
		return errors.New("the space is gone")
	}
	if ch.Side == core.SideMac {
		scripts := a.SpaceSettings(sp.Path).File.Scripts()
		cmd, err := spacesettings.MacCommand(a.State, sp, scripts, ch.Key, ch.Value)
		if err != nil {
			return err
		}
		if w, ok := cmd.(core.SetGitHubWritesAll); ok {
			w.Own = ch.OwnRepos()
			cmd = w
		}
		if err := a.Dispatch(now, cmd); err != nil {
			return err
		}
		sp, _ = a.State.Space(ch.SpaceID)
		if got, _ := spacesettings.MacText(a.State, sp, scripts, ch.Key); !spacefile.SameValue(got, ch.Value) {
			return fmt.Errorf("couldn't set %s of %s", ch.Key, sp.Name)
		}
		return nil
	}
	if why := sandbox.AllowWhy(sp.Sandbox); allowsEdits(ch) && why != "" {
		return errors.New(oswords.Say(why))
	}
	team := ch.Side == core.SideTeam
	var cmd core.Command = core.WriteSpaceSetting{SpaceID: sp.ID, Key: ch.Key, Text: ch.Value, Team: team}
	if strings.TrimSpace(ch.Value) == "" {
		cmd = core.RemoveSpaceSetting{SpaceID: sp.ID, Key: ch.Key, Team: team}
	}
	if err := a.Dispatch(now, cmd); err != nil {
		return err
	}
	after := readSides(a.Files, sp.Path)
	got, file := after.you[ch.Key], spacefile.Mine.Rel()
	if team {
		got, file = after.team[ch.Key], spacefile.Project.Rel()
	}
	if !spacefile.SameValue(got, ch.Value) {
		return fmt.Errorf("couldn't write %s into %s's %s", ch.Key, sp.Name, file)
	}
	if team {
		a.consentToApprovedScript(now, sp, ch)
	}
	return nil
}

func (a *App) consentToApprovedScript(now time.Time, sp core.Space, ch core.SettingChange) {
	parts := spacefile.SplitPath(ch.Key)
	if len(parts) != 2 || parts[0] != "accounts" {
		return
	}
	acc, err := spacefile.ParseAccount(parts[1], ch.Value)
	if err != nil || acc.Way != core.WayScript {
		return
	}
	a.apply(now, core.AllowScripts{Repo: sp.Repo(), Scripts: []core.Script{{Kind: core.ScriptAccountKey, Name: acc.Name, Key: ch.Key, Text: acc.Value}}})
}

func (a *App) proposeSettings(now time.Time, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if len(args.Items) == 0 {
		return nil, errors.New("items is empty: one item per setting, each with key, value and why")
	}
	sc := a.scopeOf(caller.ID)
	var changes []core.SettingChange
	for i, b := range args.Items {
		var it settingItem
		var has map[string]json.RawMessage
		if err := json.Unmarshal(b, &it); err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		_ = json.Unmarshal(b, &has)
		_, hasValue := has["value"]
		ch, err := a.settingChange(sc, it, hasValue)
		if err != nil {
			if len(args.Items) > 1 {
				return nil, fmt.Errorf("item %d: %w; nothing was changed or staged", i+1, err)
			}
			return nil, err
		}
		changes = append(changes, ch)
	}
	slices.SortStableFunc(changes, func(x, y core.SettingChange) int { return cmp.Compare(btoi(allowsEdits(x)), btoi(allowsEdits(y))) })
	for i := range changes {
		if changes[i].Key == spacesettings.GitHubWritesKey {
			changes[i].Own = strings.Join(a.owned.of(changes[i].SpaceID), ",")
		}
	}
	withSandbox := map[int]bool{}
	for i, ch := range changes {
		changes[i], withSandbox[i] = a.judgeCommand(caller.ID, ch, changes)
		edits, err := a.judgeEdits(caller.ID, changes[i], changes)
		if err != nil {
			return nil, err
		}
		changes[i] = edits
	}
	stage := make([]bool, len(changes))
	staged := map[string]bool{}
	runsIn := a.spacesWhoseRunsInWaits(caller.ID, changes)
	for i, ch := range changes {
		if stage[i] = caller.Agent() || withSandbox[i] || runsIn[ch.SpaceID] || !a.atOnce(ch); stage[i] {
			staged[string(ch.SpaceID)+"\x00"+ch.Key] = true
		}
	}
	var rows []core.ApprovalItem
	for i, ch := range changes {
		stage[i] = stage[i] || staged[string(ch.SpaceID)+"\x00"+ch.Key]
		if stage[i] {
			row := settingRow(ch)
			a.ownRepoFacts(&row, ch)
			a.waitForEditsTick(caller.ID, &row, ch, changes)
			rows = append(rows, row)
		}
	}
	if len(rows) > 0 {
		if _, err := a.stageBuilt(now, caller, t, rows); err != nil {
			return nil, err
		}
	}
	var lines []string
	var made []core.ID
	blocks := map[core.ID]string{}
	for i, ch := range changes {
		if stage[i] {
			continue
		}
		before := a.lastChangeID(ch)
		restore := a.actAs(changeBy{by: core.SetByConciergeAtOnce, why: ch.Why})
		err := a.writeSettingChange(now, ch)
		restore()
		if err != nil {
			lines = append(lines, "failed: "+settingWhere(ch)+": "+err.Error())
			continue
		}
		if out := a.changeOut(ch, before); out != nil {
			id := core.ID(out[core.ChangeOutHistory])
			made = append(made, id)
			if b := a.atOnceBlocks(ch); b != "" {
				blocks[id] = b
			}
		}
		lines = append(lines, fmt.Sprintf("done at once: %s: %s → %s (%s); the user has Undo and History for it", settingWhere(ch), shown(ch.Old), afterWords(ch), ch.Direction))
	}
	if len(made) > 0 {
		a.apply(now, core.NoteChangesAtOnce{IDs: made, Blocks: blocks})
	}
	if len(rows) == 0 {
		return strings.Join(lines, "\n"), nil
	}
	team := ""
	for _, row := range rows {
		ch, _ := core.SettingChangeOf(row)
		ref := a.stagedRef(caller.ID, row.Ref)
		note := "it loosens: staged for the user's approval"
		if ch.Lets != "" {
			note = "it loosens: " + strings.TrimSuffix(ch.Lets, ".") + "; staged for the user's approval"
		}
		switch {
		case allowsEdits(ch):
			note = "a row of its own the user ticks: say it is there, unticked, and never ask them to tick it; it loosens: " + strings.TrimSuffix(ch.Lets, ".") + "; staged for the user's approval"
		case ch.Secret:
			note = "a secret: the card has an empty field the user pastes the value into (Keychain); never ask for it in the chat"
		case strings.HasPrefix(ch.Key, "keymap.shortcuts."):
			note = "a shortcut always asks: a key the user types, bound to an action that approves, pushes or deletes, would act unasked; staged for the user's approval"
		case strings.HasPrefix(ch.Key, core.AccountNameKeyPrefix):
			note = "a rename always asks: a space's files pick an account by its name; " + ch.Lets + "; staged for the user's approval"
		case strings.HasPrefix(ch.Key, core.BetaKeyPrefix) && !ch.Looser():
			note = "a Beta switch always asks: staged for the user's approval"
		case strings.HasPrefix(ch.Key, core.BetaKeyPrefix):
			note = "a Beta switch always asks; it loosens: " + ch.Lets + "; staged for the user's approval"
		case strings.HasPrefix(ch.Key, core.DefaultAccountKeyPrefix):
			note = "the account new agents start on always asks: it decides whose plan or money they spend; " + appsettings.DefaultAccountWords(ch.Key, ch.Value) +
				" (move_to_account moves agents running now, each on its own card); staged for the user's approval"
		case ch.Side == core.SideTeam:
			note = "for the team: not the team's until committed"
			if y := yoursStays(ch); y != "" {
				note += "; " + y
			}
			team = ch.SpaceName
		case !ch.Looser() && ch.Key == runsInKey:
			note = "where a space's agents run always waits for the user's approval, with every setting of the space sent with it"
		case !ch.Looser() && runsIn[ch.SpaceID]:
			note = "staged with where the space's agents run: one card, all or nothing"
		case !ch.Looser():
			note = "staged for the user's approval"
		}
		if ch.Looser() && ch.Lets != "" && !strings.Contains(note, strings.TrimSuffix(ch.Lets, ".")) {
			note += "; it loosens: " + ch.Lets
		}
		if slices.Contains(listRows, ch.Key) && strings.TrimSpace(ch.Value) != "" {
			if gone := spacesettings.ListGone(ch.Old, ch.Value); len(gone) > 0 {
				note += "; it drops " + strings.Join(gone, ", ") + ": a list is written whole, so name what stays too"
			}
		}
		switch ch.Reach {
		case core.ReachOutside:
			note += "; outside your space: the card marks it so for the user"
		case core.ReachEvery:
			note += "; it reaches every space: the card marks it so for the user"
		}
		after := cmp.Or(ch.Value, ch.ValueLabel)
		if ch.After != "" {
			after = afterWords(ch)
		}
		lines = append(lines, fmt.Sprintf("%s staged: %s: %s → %s; %s; %s", ref, settingWhere(ch), shown(ch.Old), after, ch.Direction, note))
	}
	if team != "" {
		lines = append(lines, "Next: commit (space "+team+", a message), then request_approval with this row and the commit's, in that order")
	} else {
		lines = append(lines, "when everything for this request is staged, call request_approval with every row, in the order they run")
	}
	lines = append(lines, strings.TrimSpace(a.cardButton(caller.ID)))
	return strings.Join(lines, "\n"), nil
}

const runsInKey = "sandbox.runs-in"

func (a *App) spacesWhoseRunsInWaits(caller core.ID, call []core.SettingChange) map[core.ID]bool {
	out := map[core.ID]bool{}
	add := func(ch core.SettingChange) {
		if ch.Key == runsInKey && !ch.ThisMac() {
			out[ch.SpaceID] = true
		}
	}
	if card, ok := a.State.ProposalOf(caller); ok {
		for _, it := range slices.Concat(card.Items, card.Next) {
			if ch, ok := core.SettingChangeOf(it); ok && !it.Off {
				add(ch)
			}
		}
	}
	for _, ch := range call {
		add(ch)
	}
	return out
}

func (a *App) stagedRef(caller core.ID, ref string) string {
	card, ok := a.State.ProposalOf(caller)
	if !ok {
		return ref
	}
	for _, list := range [][]core.ApprovalItem{card.Next, card.Items} {
		for _, it := range list {
			if it.Ref == ref {
				return it.CallerRef()
			}
		}
	}
	return ref
}

func (a *App) cardButton(caller core.ID) string {
	card, ok := a.State.ProposalOf(caller)
	if !ok || !card.Open() {
		return ""
	}
	if card.Revising() {
		card.Items = card.Next
	}
	words := fmt.Sprintf(" The card's button reads %q.", card.ActionLabel())
	if caller == core.CallerConcierge {
		if card.ReadsFolders() {
			words += stepWriteRead
		} else {
			words += stepWrite
		}
	}
	return oswords.Say(words)
}

func (a *App) unlistedRows(caller core.ID, rows []string) []string {
	card, ok := a.State.ProposalOf(caller)
	if !ok || len(rows) == 0 {
		return nil
	}
	held := card.Items
	switch {
	case card.Revising():
		held = card.Next
	case card.Waiting:
		return nil
	}
	var out []string
	for _, it := range held {
		if it.Kind != core.KindChangeSetting && !core.ProposesSpace(it) && !it.TeamCommit() || it.ByUser {
			continue
		}
		if !slices.Contains(rows, it.CallerRef()) {
			out = append(out, it.CallerRef())
		}
	}
	return out
}

type settingRowOut struct {
	Key         string             `json:"key"`
	Label       string             `json:"label"`
	Page        string             `json:"page"`
	Value       string             `json:"value"`
	ValueLabel  string             `json:"value_label,omitempty"`
	Source      string             `json:"source,omitempty"`
	TeamValue   string             `json:"team_value,omitempty"`
	TeamWaits   string             `json:"team_waits,omitempty"`
	Type        string             `json:"type,omitempty"`
	Values      []settingChoiceOut `json:"values,omitempty"`
	Range       []float64          `json:"range,omitempty"`
	Direction   string             `json:"direction,omitempty"`
	Reach       string             `json:"reach,omitempty"`
	Help        string             `json:"help,omitempty"`
	DoesntApply string             `json:"doesnt_apply,omitempty"`
	Applies     string             `json:"applies,omitempty"`
	NotWith     map[string]string  `json:"not_with,omitempty"`
	Changeable  *bool              `json:"changeable,omitempty"`
	Name        string             `json:"name,omitempty"`
	Now         string             `json:"now,omitempty"`
	Suggested   string             `json:"suggested,omitempty"`
}

func iconSuggested(s *core.State, sp core.Space) string {
	names := make([]string, len(s.Spaces))
	for i := range s.Spaces {
		names[i] = s.Spaces[i].Name
	}
	icons, from := spaceicon.Suggest(sp.Name, names)
	if len(icons) == 0 {
		return "none for this name: any Phosphor icon's name (phosphoricons.com), auto (the space's letters here) or letters"
	}
	auto := "auto draws the letters (no word of the name is sure)"
	if g := spaceicon.Guess(sp.Name, names); g != "" {
		auto = "auto draws " + g
	}
	return strings.Join(icons, ", ") + " (for " + strings.Join(from, ", ") + "); " + auto
}

var rowHelpKeys = []struct{ written, action string }{
	{"⇧⌘F", "editor.findInFiles"},
	{"⌘B", "editor.gotoDeclaration"},
}

func (a *App) saidRow(o settingRowOut) settingRowOut {
	for _, k := range rowHelpKeys {
		if strings.Contains(o.Help, k.written) {
			o.Help = strings.ReplaceAll(o.Help, k.written, a.State.KeyOf(k.action))
		}
	}
	for _, s := range []*string{&o.Label, &o.Page, &o.ValueLabel, &o.Source, &o.TeamWaits, &o.Direction, &o.Reach, &o.Help, &o.DoesntApply, &o.Applies, &o.Name} {
		*s = oswords.Say(*s)
	}
	if len(o.Values) > 0 {
		o.Values = slices.Clone(o.Values)
		for i := range o.Values {
			o.Values[i].Label = oswords.Say(o.Values[i].Label)
		}
	}
	if len(o.NotWith) > 0 {
		o.NotWith = maps.Clone(o.NotWith)
		for k, why := range o.NotWith {
			o.NotWith[k] = oswords.Say(why)
		}
	}
	return o
}

func withTeamWaits(o settingRowOut, waits []core.TeamChange) settingRowOut {
	for _, c := range waits {
		if c.Key != o.Key {
			continue
		}
		from := "not committed"
		if c.From.Hash != "" {
			from = "commit " + cutHash(c.From.Hash) + " " + c.From.Subject
		}
		state := "waits for the user's Allow: propose it with apply_team_changes"
		if c.Kept {
			state = "kept out by the user's Keep Mine: apply_team_changes proposes it again"
		}
		o.TeamWaits = shown(c.Now) + " (" + from + ") " + state + "; agents start with value until then"
	}
	return o
}

func withApplies(o settingRowOut, t core.SandboxType, git, full bool) settingRowOut {
	o.DoesntApply = spacesettings.DoesntApply(o.Key, t, git)
	if o.Key == "sandbox.network" {
		o = networkOut(o, t, full)
	}
	if !full {
		return o
	}
	o.Applies = spacesettings.AppliesWords(o.Key)
	for st, why := range spacesettings.NotIn(o.Key) {
		if o.NotWith == nil {
			o.NotWith = map[string]string{}
		}
		o.NotWith[runsWord(st)] = why
	}
	return o
}

type settingChoiceOut struct {
	Value   string `json:"value"`
	Label   string `json:"label,omitempty"`
	FromNow string `json:"from_now,omitempty"`
	Does    string `json:"does,omitempty"`
}

func networkOut(o settingRowOut, t core.SandboxType, full bool) settingRowOut {
	if t == core.SandboxNone {
		return o
	}
	if m, ok := spacefile.NetworkOf(o.Value); !ok || m == core.NetUnset {
		o.ValueLabel = sandbox.NetworkName(t.PresetNetwork()) + ", " + t.Name() + "'s preset"
	}
	if !full {
		return o
	}
	for i, c := range o.Values {
		if m, ok := spacefile.NetworkOf(c.Value); ok {
			run := sandbox.NetworkRun(t, m)
			o.Values[i].Does = strings.Join(slices.DeleteFunc([]string{run.Line, run.LocalFixed, run.Warn}, func(s string) bool { return s == "" }), " ")
		}
	}
	o.Help += " With none set, the space runs its kind's preset (" + t.Name() + ": " + sandbox.NetworkName(t.PresetNetwork()) + "): leave it unless the user asked for another; each value's does says what it does where the space runs. A value that isn't one of the words: " + sandbox.OlderBentoLine
	return o
}

func directionWord(d spacesettings.Direction) string {
	switch d {
	case spacesettings.Looser:
		return "loosens"
	case spacesettings.Tighter:
		return "tightens"
	}
	return "neutral"
}

var typeWords = map[appsettings.Type]string{appsettings.Switch: "switch", appsettings.OneOf: "choice", appsettings.Number: "number",
	appsettings.Text: "text", appsettings.File: "file", appsettings.Shortcut: "shortcut"}

func (a *App) appRowOut(r appsettings.Row, key string, fresh *core.State, full bool) settingRowOut {
	v := r.Get(a.State, key)
	label := r.Label
	if r.Group != "" {
		label = r.Group + " › " + label
	}
	o := settingRowOut{Key: key, Label: label, Page: r.Page, Value: v, Source: "This Mac"}
	if r.Get(fresh, key) == v {
		o.Source = "Default"
	}
	if l := r.ValueLabel(v); l != v {
		o.ValueLabel = l
	}
	if v == "" {
		o.ValueLabel = "the default"
	}
	if key == appsettings.ComputerAwakeKey && a.State.ComputerAwake.Known {
		o.Now = a.State.ComputerAwakeForAgents(a.now())
	}
	if !full {
		return o
	}
	o.Type, o.Reach, o.Help = typeWords[r.Type], r.Effect.Line(), r.HelpForAgent()
	for _, c := range r.ValuesOn(a.State, key) {
		o.Values = append(o.Values, settingChoiceOut{Value: c, Label: r.ValueLabel(c), FromNow: directionWord(r.Direction(v, c))})
	}
	switch r.Type {
	case appsettings.Number:
		o.Range = []float64{r.Min, r.Max}
		o.Direction = directionWord(r.Direction(v, fmtNum(r.Min)))
	case appsettings.Switch, appsettings.OneOf:
		o.Direction = "each value says which way it goes from now (from_now)"
	case appsettings.File:
		o.Direction = "a file loosens (bento opens it); none (\"\") tightens"
	default:
		o.Direction = directionWord(r.Direction(v, v+" x"))
	}
	return o
}

func spaceRowOut(set *spacesettings.Space, v spacesettings.Value, full bool) settingRowOut {
	r := v.Row
	o := settingRowOut{Key: v.Key, Label: spacesettings.Name(v.Key), Page: r.Page(), Value: v.Text, Source: v.Source.Tag(), TeamValue: v.Team}
	if l := r.ValueLabel(v.Text); l != strings.TrimSpace(v.Text) {
		o.ValueLabel = l
	}
	if strings.HasPrefix(r.Key, "sandbox.secrets.") {
		o.Value, o.ValueLabel = "(a secret: its value is never shown)", ""
	}
	if !full {
		return o
	}
	o.Reach, o.Help = r.Effect.Line(), r.HelpForAgent()
	cur := v.Text
	if v.Source == spacesettings.Default {
		cur = ""
	}
	for _, c := range r.Choices() {
		o.Values = append(o.Values, settingChoiceOut{Value: c.Value, Label: c.Label, FromNow: directionWord(set.Direction(v.Key, cur, c.Value))})
	}
	switch {
	case r.Key == "mac.github-reads":
		o.Direction = `the whole matrix, its rows in order (the first naming a repository decides): [{repo: "owner/name", code: yes, issues: no}, {repo: "owner/*", ...}, {repo: "*", ...}]; areas ` + githubAreaWords() + ` take yes, ask or no; a read where it asked, or asking where it was no, loosens`
	case strings.HasPrefix(r.Key, spacesettings.ScriptKeyPrefix):
		o.Direction = "takes asks only (Stop Allowing, Ask Again): the user allows a script at its own prompt, which shows its text"
	case len(o.Values) > 0:
		o.Direction = "values listed from the tightest to the loosest; from_now says which way each goes"
	case strings.HasPrefix(r.Key, "sandbox.secrets."):
		o.Direction = "adding a secret loosens"
	case r.Key == "agent.command":
		o.Direction = "plain claude, codex or opencode are neutral; any other command (a wrapper, a flag, a path) loosens and waits for the user, in a sandbox too"
	case r.Script():
		o.Direction = "any new or changed value loosens: it runs on the Mac; removing it tightens"
	case r.Direction("[a, b]", "[a]") == spacesettings.Tighter:
		o.Direction = "adding loosens, removing tightens"
	default:
		o.Direction = directionWord(r.Direction("a", "b"))
	}
	switch {
	case spacesettings.Proposable(r.Key) || strings.HasPrefix(r.Key, spacesettings.ScriptKeyPrefix):
		o.Direction += "; kept by bento on this Mac for the space, not in a file: omit side"
	case r.Files == spacesettings.InMac:
		o.Direction += "; kept by bento on this Mac: the user changes it on the space's page"
	}
	return o
}

func githubAreaWords() string {
	var out []string
	for _, a := range core.GitHubAreas {
		out = append(out, string(a))
	}
	return strings.Join(out, ", ")
}

func mustRow(key string) string {
	r, _ := spacesettings.Find(key)
	return r.Key
}

func templateOut(r spacesettings.Row) settingRowOut {
	key := strings.Replace(r.Key, "*", "<name>", 1)
	key = strings.Replace(key, "*", "<tool>", 1)
	if r.Key == "sandbox.secrets.*" {
		key = "sandbox.secrets.<NAME>"
	}
	o := settingRowOut{Key: key, Label: r.Label, Page: r.Page(), Reach: r.Effect.Line(), Help: r.HelpForAgent(), Source: "Default"}
	if strings.HasSuffix(r.Key, "*") {
		prefix := strings.TrimSuffix(r.Key, "*")
		o.Name = "write the name after " + prefix + " as it is; one with a dot may be quoted, as Settings writes it: " + prefix + "\"<name>\""
		if r.Key == "sandbox.folders.*" {
			o.Name = "write the folder of the Mac after sandbox.folders., the narrowest the work needs (sandbox.folders.~/data/reports, not ~/data); the value is where it shows inside: its own path (~/data/reports) for the same place, writable, or {at: /inside, read-only: true}"
		}
		if r.Key == "tools.*" {
			o.Name = "the tool's name in mise's registry, where most command-line tools are by their own name (tools.terraform: latest); npm:<package> needs tools.node too; the value is its version (latest, 24, 24.11)"
		}
	}
	switch {
	case strings.HasPrefix(r.Key, "sandbox.secrets."):
		o.Direction = "adding a secret loosens; send its key with no value"
	case r.Script():
		o.Direction = "any new or changed value loosens: it runs on the Mac"
	default:
		o.Direction = directionWord(r.Direction("", "a"))
	}
	return o
}

func matchWords(terms []string, hay string) int {
	hay = strings.ToLower(hay)
	n := 0
	for _, t := range terms {
		if strings.Contains(hay, t) {
			n++
		}
	}
	return n
}

func queryTerms(q string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return r == ' ' || r == ',' || r == '/' || r == '.' || r == '_' || r == '-'
	}) {
		if len(f) > 2 {
			out = append(out, f)
		}
	}
	return out
}

func (a *App) getSettings(caller concierge.Caller, raw json.RawMessage, draft *draftRows) (any, error) {
	var args struct {
		Space  string   `json:"space"`
		Query  string   `json:"query"`
		Keys   []string `json:"keys"`
		Folder string   `json:"folder"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	terms := queryTerms(args.Query)
	want := map[string]bool{}
	for _, k := range args.Keys {
		if c, err := canonicalKey(k); err == nil && c != "" {
			k = c
		}
		want[strings.TrimSpace(k)] = true
	}
	filtered := len(terms) > 0 || len(want) > 0
	type ranked struct {
		out   settingRowOut
		score int
	}
	var rows []ranked
	found := map[string]bool{}
	take := func(o settingRowOut, hay string) {
		if len(want) > 0 {
			if !want[o.Key] {
				return
			}
			found[o.Key] = true
			rows = append(rows, ranked{o, 1})
			return
		}
		score := 1
		if len(terms) > 0 {
			var vals []string
			for _, c := range o.Values {
				vals = append(vals, c.Value, c.Label)
			}
			if score = matchWords(terms, strings.Join(append(vals, hay, o.Key, o.Label, o.Page, o.Help, o.Value, o.ValueLabel), " ")); score == 0 {
				return
			}
		}
		rows = append(rows, ranked{o, score})
	}
	scope := "This Mac"
	elsewhereNote := ""
	var waits []core.TeamChange
	if draft != nil && strings.TrimSpace(args.Space) != "" {
		return nil, errors.New("give space or folder, not both: space for a space's rows, folder for a folder that is no space yet")
	}
	if draft != nil {
		if sp, ok := a.State.SpaceAtFolder(draft.root, a.expand); ok {
			return nil, fmt.Errorf("%s is a space already: pass space %q for its rows", draft.typed, sp.Name)
		}
		scope = "a new space at " + draft.typed + ", as New Space would make it (runs " + runsWord(draft.runs) + "); nothing is made until the user approves propose_space"
		if draft.missing {
			scope += "; " + core.FolderMissing(draft.typed) + " yet: propose_space creates it, empty, without git"
		}
		for _, v := range draft.set.Values {
			if spacesettings.Proposable(v.Key) || strings.HasPrefix(v.Key, spacesettings.ScriptKeyPrefix) || strings.Contains(v.Key, "*") {
				if strings.Contains(v.Key, "*") && (!filtered || len(terms) > 0) {
					take(withApplies(templateOut(v.Row), draft.runs, draft.git, filtered), v.Row.Key)
				}
				continue
			}
			take(withApplies(spaceRowOut(draft.set, v, filtered), draft.runs, draft.git, filtered), "")
		}
	} else if strings.TrimSpace(args.Space) == "" {
		fresh := core.NewState()
		for _, r := range appsettings.Rows {
			if strings.Contains(r.Key, "*") {
				keys := slices.Collect(maps.Keys(appsettings.Values(a.State)))
				if r.Key == appsettings.CodeHostKindKey("*") {
					keys = a.codeHostKeys(keys, want)
				}
				for _, k := range keys {
					if r2, ok := appsettings.Find(k); ok && r2.Key == r.Key && (want[k] || len(terms) > 0) {
						o := a.appRowOut(r, k, fresh, filtered)
						if r.Key == appsettings.CodeHostKindKey("*") {
							o = a.codeHostOut(o, k)
						}
						take(o, r.Was)
					}
				}
				if r.Key == appsettings.CodeHostKindKey("*") && len(terms) > 0 {
					o := a.appRowOut(r, appsettings.CodeHostKindKey("<host>"), fresh, true)
					o.Value, o.ValueLabel, o.Source = "", "", "Default"
					o.Name = "write the server's bare host name after code_hosts.kind. (code_hosts.kind.git.corp.internal)"
					take(o, r.Was)
				}
				continue
			}
			take(a.appRowOut(r, r.Key, fresh, filtered), r.Was)
		}
		for _, o := range a.conciergeRowsOut() {
			take(o, "")
		}
	} else {
		sc := a.scopeOf(caller.ID)
		sp, other, err := a.settingsSpace(sc, args.Space)
		if err != nil {
			return nil, err
		}
		scope, elsewhereNote = sp.Name, other
		waits = sp.Team.Waiting
		set := a.SpaceSettings(sp.Path)
		scripts := set.File.Scripts()
		for _, v := range set.Values {
			if spacesettings.Proposable(v.Key) || strings.HasPrefix(v.Key, spacesettings.ScriptKeyPrefix) {
				if strings.HasPrefix(v.Key, spacesettings.ScriptKeyPrefix) {
					for _, sc := range scripts {
						k := core.ScriptKey(sc.Kind, sc.Name)
						if text, ok := spacesettings.MacText(a.State, sp, scripts, k); ok && v.Row.Key == mustRow(k) {
							take(withApplies(spaceRowOut(set, spacesettings.Value{Key: k, Row: v.Row, Text: text, Source: spacesettings.ThisMac}, filtered), sp.Sandbox.Type, !sp.NoGit, filtered), "")
						}
					}
					continue
				}
				if text, ok := spacesettings.MacText(a.State, sp, scripts, v.Key); ok {
					v.Text, v.Source = text, spacesettings.ThisMac
				}
			}
			if strings.Contains(v.Key, "*") {
				if !filtered || len(terms) > 0 {
					take(withApplies(templateOut(v.Row), sp.Sandbox.Type, !sp.NoGit, filtered), v.Row.Key)
				}
				continue
			}
			ended := v.Key == editsKey && allowEnded(sp)
			if ended {
				v.Text = "ask"
			}
			o := withApplies(spaceRowOut(set, v, filtered), sp.Sandbox.Type, !sp.NoGit, filtered)
			if ended && filtered && sandbox.AllowWhy(sp.Sandbox) == "" {
				o.Help = sandbox.AllowLeftWords(*sp.AllowGiven, sp.Sandbox.Type) + " " + o.Help
			}
			if v.Key == "icon" && filtered {
				o.Suggested = iconSuggested(a.State, sp)
			}
			take(o, "")
		}
		for k := range want {
			if found[k] {
				continue
			}
			if r, ok := spacesettings.Find(k); ok && strings.Contains(r.Key, "*") {
				take(withApplies(spaceRowOut(set, spacesettings.Value{Key: k, Row: r, Text: r.Default}, true), sp.Sandbox.Type, !sp.NoGit, true), "")
			}
		}
	}
	best := 0
	for _, r := range rows {
		best = max(best, r.score)
	}
	out := []settingRowOut{}
	for _, r := range rows {
		if r.score == best {
			out = append(out, a.saidRow(withTeamWaits(r.out, waits)))
		}
	}
	answer := map[string]any{"scope": oswords.Say(scope), "rows": out}
	var everywhere []everywhereRuleOut
	var signIns []signInOut
	named := func(prefixes ...string) bool {
		if len(want) == 0 {
			return true
		}
		for k := range want {
			for _, p := range prefixes {
				if strings.HasPrefix(k, p) {
					found[k] = true
					return true
				}
			}
		}
		return false
	}
	if draft == nil && strings.TrimSpace(args.Space) == "" {
		if named("permissions.everywhere") {
			if everywhere = a.everywhereRulesOut(terms); len(everywhere) > 0 {
				answer["everywhere_rules"] = everywhere
			}
		}
		if named("github.sign_in", "gitlab.") {
			if signIns = a.signInsOut(terms); len(signIns) > 0 {
				answer["sign_ins"] = signIns
			}
		}
	}
	if !filtered {
		answer["note"] = "every row in short: pass keys or words (query) for a row's values, which way each goes and what a change reaches"
	}
	var unknown []string
	for k := range want {
		if !found[k] {
			unknown = append(unknown, k)
		}
	}
	slices.Sort(unknown)
	if len(unknown) > 0 {
		answer["unknown"] = unknown
		var why []string
		for _, k := range unknown {
			if err := outOfReach(k, strings.TrimSpace(args.Space) != ""); err != nil {
				why = append(why, err.Error())
			}
		}
		answer["note"] = strings.Join(append(why, "no such keys here: use the keys get_settings returns; words (query) find them"), "\n")
	}
	if len(terms) > 0 && len(out) == 0 && len(everywhere) == 0 && len(signIns) == 0 {
		answer["note"] = "no row has these words: try words of what the setting does (a folder, an address, a tool, a command), or get_settings without query lists every row in short; if no row does it, say so"
	}
	if len(terms) > 0 && strings.TrimSpace(args.Space) != "" {
		if mac := macRowsFitting(terms, best); len(mac) > 0 {
			line := "This Mac's rows have these words too (omit space for them): " + strings.Join(mac, ", ")
			if n, ok := answer["note"].(string); ok {
				line = n + "\n" + line
			}
			answer["note"] = line
		}
	}
	if len(terms) > 0 {
		var parts []string
		for _, u := range appsettings.Unreached {
			if u.Read {
				continue
			}
			if n := matchWords(terms, u.Key+" "+u.Page+" "+u.Why); n > 0 && n >= best {
				parts = append(parts, unreachedWords(u))
			}
		}
		if len(parts) > 0 {
			if n, ok := answer["note"].(string); ok {
				parts = append([]string{n}, parts...)
			}
			answer["note"] = strings.Join(parts, "\n")
		}
	}
	if elsewhereNote != "" {
		if n, ok := answer["note"].(string); ok {
			elsewhereNote = n + "\n" + elsewhereNote
		}
		answer["note"] = elsewhereNote
	}
	if n, ok := answer["note"].(string); ok {
		answer["note"] = oswords.Say(n)
	}
	return answer, nil
}

func (a *App) codeHostKeys(keys []string, want map[string]bool) []string {
	seen := map[string]bool{}
	for _, k := range keys {
		seen[k] = true
	}
	for _, h := range a.codeHostNames() {
		seen[appsettings.CodeHostKindKey(h)] = true
	}
	for k := range want {
		if r, ok := appsettings.Find(k); ok && r.Key == appsettings.CodeHostKindKey("*") {
			seen[k] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

func (a *App) codeHostOut(o settingRowOut, key string) settingRowOut {
	if o.Value != "" {
		return o
	}
	host := strings.TrimPrefix(key, strings.TrimSuffix(appsettings.CodeHostKindKey("*"), "*"))
	st := a.hostState(host)
	what := "not known yet"
	if st.Kind.Known() {
		what = core.ForgeKind(st.Kind).Label()
	}
	switch {
	case st.Source == HostSourceCLI && st.Kind == forge.KindGitLab:
		what += " (glab's config names it)"
	case st.Source == HostSourceCLI:
		what += " (gh's config names it)"
	case st.Source == HostSourceDetected:
		what += " (its server said so)"
	case st.Probing:
		what += ": Bento is asking the server now"
	case st.ProbeErr != "":
		what += ": " + st.ProbeErr
	}
	o.ValueLabel = "Detected by Bento: " + what
	return o
}

func macRowsFitting(terms []string, best int) []string {
	var out []string
	for _, r := range appsettings.Rows {
		if strings.Contains(r.Key, "*") {
			continue
		}
		if n := matchWords(terms, r.Key+" "+r.Page+" "+r.Was+" "+r.Label+" "+r.HelpForAgent()); n == len(terms) && n >= best {
			out = append(out, r.Key+" ("+appsettings.Name(r.Key)+")")
			if len(out) == 3 {
				break
			}
		}
	}
	return out
}

func unreachedWords(u appsettings.Unreachable) string {
	if u.HandOnly {
		return "Settings › " + u.Page + " is the user's own, by hand: " + u.Why
	}
	return "Settings › " + u.Page + " is out of your reach: " + u.Why + " Say so, and that the user changes it there"
}

type historyOut struct {
	ID          string `json:"id"`
	When        string `json:"when"`
	At          string `json:"at"`
	Space       string `json:"space,omitempty"`
	Key         string `json:"key"`
	Label       string `json:"label,omitempty"`
	Side        string `json:"side,omitempty"`
	Before      string `json:"before"`
	BeforeLabel string `json:"before_label,omitempty"`
	After       string `json:"after"`
	AfterLabel  string `json:"after_label,omitempty"`
	Who         string `json:"who"`
	Why         string `json:"why,omitempty"`
	ByHand      string `json:"by_hand,omitempty"`
}

func whoWords(c core.SettingsChange, reader concierge.Caller) string {
	if reader.Agent() {
		switch c.By {
		case core.SetByConcierge:
			return "the Concierge, on the user's approval"
		case core.SetByConciergeAtOnce:
			return "the Concierge, at once: it loosened nothing"
		case core.SetByYouInProposal:
			return "the user, in the Concierge's proposal"
		}
	}
	return conciergeWhoWords(c)
}

func conciergeWhoWords(c core.SettingsChange) string {
	switch c.By {
	case core.SetByHand:
		return "the user, by hand"
	case core.SetByYou:
		if c.On != "" {
			return "the user, " + c.On
		}
		return "the user"
	case core.SetByTyping:
		return "the user, typed in the title bar's field"
	case core.SetByConcierge:
		return "you (the Concierge), on the user's approval"
	case core.SetByConciergeAtOnce:
		return "you (the Concierge), at once: it loosened nothing"
	case core.SetByAgent:
		return cmp.Or(c.Agent, "an agent") + ", on the user's approval"
	case core.SetByAgentAtOnce:
		return cmp.Or(c.Agent, "an agent") + ", at once: its space or its tab allowed it"
	case core.SetByTeam:
		w := "the team, in a commit"
		if c.From.By != "" {
			w = "the team: " + c.From.By
			if c.From.Hash != "" {
				w += " in " + c.From.Hash
			}
		}
		return w
	case core.SetByItself:
		if core.IsRemEnvServerKey(c.Key) {
			return "bento itself: it updated its server there first"
		}
		return "the tool itself: a newer release, as its updates setting says"
	case core.SetByUndo:
		return "the user, with Undo This of " + string(c.Undoes)
	case core.SetByUpdate:
		return "bento's update: a default that moved"
	case core.SetByYouInProposal:
		if c.Added {
			return "the user, in your proposal: they added this row to it"
		}
		return "the user, in your proposal: they chose this where you proposed " + shown(c.Proposed)
	}
	return string(c.By)
}

func whenWords(now, t time.Time) string {
	t, now = t.Local(), now.Local()
	day := func(x time.Time) time.Time { y, m, d := x.Date(); return time.Date(y, m, d, 0, 0, 0, 0, x.Location()) }
	switch day(now).Sub(day(t)) {
	case 0:
		return "today " + t.Format("15:04")
	case 24 * time.Hour:
		return "yesterday " + t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

func sinceOf(now time.Time, s string) (time.Time, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	now = now.Local()
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch s {
	case "":
		return time.Time{}, nil
	case "today":
		return midnight, nil
	case "yesterday":
		return midnight.AddDate(0, 0, -1), nil
	}
	if n, unit, ok := strings.Cut(s, " "); ok {
		if k, err := strconv.Atoi(n); err == nil && strings.HasPrefix(unit, "day") {
			return midnight.AddDate(0, 0, -k), nil
		}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, now.Location()); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("since %q: say today, yesterday, \"3 days\" or a date (2026-10-30)", s)
}

func (a *App) getHistory(now time.Time, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Space string `json:"space"`
		Key   string `json:"key"`
		Since string `json:"since"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sc := a.scopeOf(caller.ID)
	q := core.HistoryQuery{Key: strings.TrimSpace(args.Key)}
	elsewhereNote := ""
	if s := strings.TrimSpace(args.Space); s != "" && !core.NamesThisMac(s) {
		sp, other, err := a.settingsSpace(sc, s)
		if err != nil {
			return nil, err
		}
		q.Space, elsewhereNote = sp.ID, other
	} else if s != "" {
		q.ThisMac = true
	}
	since, err := sinceOf(now, args.Since)
	if err != nil {
		return nil, err
	}
	q.Since = since
	out := []historyOut{}
	for _, c := range a.State.SettingsChanges(q) {
		if !c.ThisMac() && !sc.sees(c.SpaceID) {
			continue
		}
		out = append(out, historyOut{ID: string(c.ID), When: whenWords(now, c.At), At: c.At.Format(time.RFC3339), Space: c.SpaceName, Key: c.Key, Label: c.Label,
			Side: c.Side.Tag(), Before: c.Before, BeforeLabel: c.BeforeLabel, After: c.After, AfterLabel: c.AfterLabel, Who: whoWords(c, caller), Why: c.Why})
		if u, ok := appsettings.Refused(c.Key); ok && !u.HandOnly {
			out[len(out)-1].ByHand = "changed by the user alone, in Settings › " + u.Page + ": no tool proposes it"
		}
	}
	note := "before and after are the values to propose (\"\" is not set: propose \"\" to take it out of the file), but for a change with by_hand; the labels are Settings' words for them"
	if elsewhereNote != "" {
		note += "\n" + elsewhereNote
	}
	return map[string]any{"changes": out, "note": note}, nil
}

func runsWord(t core.SandboxType) string { return core.RunsWord(t) }

func sandboxOfRuns(runs string) (core.SandboxType, bool) {
	switch runs {
	case "on_your_mac":
		return core.SandboxNone, true
	case "mac_sandbox":
		return core.SandboxMac, true
	case "docker":
		return core.SandboxDocker, true
	case "private_vm":
		return core.SandboxVM, true
	}
	return "", false
}

func (a *App) spaceAccountWords(sp core.Space) string {
	for _, kind := range []core.AgentKind{core.AgentClaude, core.AgentCodex} {
		if acc, _, ok := a.State.SpaceAccount(sp.ID, kind); ok {
			return acc.Name
		}
	}
	if def, ok := a.State.DefaultAccount(core.AgentClaude); ok {
		return "bento's default · " + def.Name
	}
	return "bento's default"
}

func (a *App) configureAccounts() any {
	type accountOut struct {
		Name       string        `json:"name"`
		Provider   string        `json:"provider"`
		Default    bool          `json:"default"`
		DefaultFor []string      `json:"default_for,omitempty"`
		SignedIn   []signedInOut `json:"signed_in,omitempty"`
	}
	defaultFor := a.State.ProviderDefaultKeys()
	out := []accountOut{}
	for _, kind := range core.BuiltInAgents {
		def, _ := a.State.DefaultAccount(kind)
		for _, acc := range a.State.MacAccounts(kind) {
			o := accountOut{Name: acc.Name, Provider: kind.Display(), Default: acc.ID == def.ID, DefaultFor: defaultFor[acc.ID], SignedIn: a.signedInListed(acc)}
			out = append(out, o)
		}
	}
	own := core.OwnSignInRow()
	out = append(out, accountOut{Name: own.Name, Provider: own.Agent.Display(), DefaultFor: defaultFor[own.ID]})
	return map[string]any{"accounts": out, "note": "default_for: the keys of the providers whose models " + own.Agent.Display() + " runs on that account by default; propose_settings at that key sets it, to an account's name or \"" + own.Name + "\""}
}

func isLink(s string) bool {
	_, link := forge.PlaceTyped(s)
	return link
}

func placeTyped(s string) string {
	place, _ := forge.PlaceTyped(s)
	return strings.TrimRight(place, "/")
}

func (a *App) onDisk(dir string) bool {
	_, err := a.Files.Stat(dir)
	return err == nil
}

func (a *App) cloneDest(link string) (dest, repo string, err error) {
	r, err := a.githubRemote(link)
	if err != nil {
		return "", "", fmt.Errorf("%s: not a git link bento can clone: %w", link, err)
	}
	st := a.State.Settings.Clone
	return st.PathFor(st.Name, r.Owner, r.Name), r.Owner + "/" + r.Name, nil
}

func filepathBase(p string) string { return filepath.Base(strings.TrimRight(p, "/")) }

func (a *App) ownRepoFacts(row *core.ApprovalItem, ch core.SettingChange) {
	if ch.Key != spacesettings.GitHubWritesKey {
		return
	}
	rows, err := spacesettings.ParseGitHubWrites(ch.Value)
	sp, ok := a.State.Space(ch.SpaceID)
	if err != nil || !ok {
		return
	}
	own := a.owned.entries(sp.ID)
	for _, r := range rows {
		if !slices.Contains(slices.Collect(maps.Values(r.Writes)), core.GrantYes) {
			continue
		}
		text := r.Repo + " · no remote of " + sp.Name + "'s checkout"
		if i := slices.IndexFunc(own, func(o ownedRepo) bool { return strings.EqualFold(o.Name, r.Repo) }); i >= 0 {
			text = r.Repo + " · remote " + own[i].Remote + " of " + sp.Name + "'s checkout"
		}
		warn := !sp.KnowsRepo(r.Repo)
		if warn {
			text += ", added since bento first read " + sp.Name + ": not a repository it knew as the space's"
		}
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOwnRepo, Text: text, Warn: warn})
	}
}
