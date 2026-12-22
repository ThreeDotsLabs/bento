package core

import (
	"slices"
	"strings"
	"time"
)

const HistoryKeep = 90 * 24 * time.Hour

type SettingsChangeKind string

const (
	ChangeOfSetting    SettingsChangeKind = "setting"
	ChangeOfSpace      SettingsChangeKind = "space"
	ChangeOfPermission SettingsChangeKind = "permission"
)

type SetBy string

const (
	SetByHand            SetBy = "hand"
	SetByTyping          SetBy = "typed"
	SetByConcierge       SetBy = "concierge"
	SetByConciergeAtOnce SetBy = "concierge-at-once"
	SetByAgent           SetBy = "agent"
	SetByTeam            SetBy = "team"
	SetByItself          SetBy = "itself"
	SetByUndo            SetBy = "undo"
	SetByYouInProposal   SetBy = "you-in-proposal"
	SetByUpdate          SetBy = "update"
	SetByYou             SetBy = "you"
	SetByAgentAsked      SetBy = "agent-asked"
	SetByAgentTool       SetBy = "agent-tool"
	SetByAgentAtOnce     SetBy = "agent-at-once"
)

const remEnvServerKey = "remenv.server."

func RemEnvServerKey(id ID) string { return remEnvServerKey + string(id) }

func IsRemEnvServerKey(key string) bool { return strings.HasPrefix(key, remEnvServerKey) }

type ChangeSide string

const (
	SideTeam ChangeSide = "team"
	SideYou  ChangeSide = "you"
	SideMac  ChangeSide = "mac"
)

func (s ChangeSide) Tag() string {
	switch s {
	case SideTeam:
		return "Team"
	case SideYou:
		return "You"
	case SideMac:
		return "This Mac"
	}
	return ""
}

const (
	SpaceKeyFolder = "space"
	SpaceKeyName   = "space.name"
)

type SettingsChange struct {
	ID            ID                 `json:"id"`
	At            time.Time          `json:"at"`
	Kind          SettingsChangeKind `json:"kind"`
	SpaceID       ID                 `json:"spaceId,omitempty"`
	SpaceName     string             `json:"spaceName,omitempty"`
	Key           string             `json:"key"`
	Label         string             `json:"label,omitempty"`
	Side          ChangeSide         `json:"side,omitempty"`
	Before        string             `json:"before,omitempty"`
	After         string             `json:"after,omitempty"`
	BeforeLabel   string             `json:"beforeLabel,omitempty"`
	AfterLabel    string             `json:"afterLabel,omitempty"`
	By            SetBy              `json:"by"`
	Agent         string             `json:"agent,omitempty"`
	Pane          ID                 `json:"pane,omitempty"`
	Why           string             `json:"why,omitempty"`
	From          TeamCommit         `json:"from,omitzero"`
	Undoes        ID                 `json:"undoes,omitempty"`
	Proposed      string             `json:"proposed,omitempty"`
	ProposedLabel string             `json:"proposedLabel,omitempty"`
	Added         bool               `json:"added,omitempty"`
	On            string             `json:"on,omitempty"`
	Grant         *GrantRef          `json:"grant,omitempty"`
	Shell         *ShellGrant        `json:"shell,omitempty"`
}

func (c SettingsChange) ThisMac() bool { return c.SpaceID == "" }

func (c SettingsChange) row() [3]string {
	return [3]string{string(c.SpaceID), c.Key, string(c.Side)}
}

func (c SettingsChange) UndoWhy() string {
	switch {
	case c.Grant != nil || c.Shell != nil:
		return ""
	case IsForwardKey(c.Key):
		return ""
	case c.Kind == ChangeOfSpace && c.Key == SpaceKeyName:
		return ""
	case c.Kind == ChangeOfSpace && c.Before == "":
		return "a space added is closed from its menu: Close Space"
	case c.Kind == ChangeOfSpace:
		return "a space closed is added again with New Space"
	case c.ThisMac() && c.Kind == ChangeOfPermission:
		return "a rule for every space is changed in Settings › Permissions"
	case strings.HasPrefix(c.Key, "concierge."):
		return "Settings › Concierge is changed there, by hand"
	case c.Key == AgentToolsKey:
		return "it is the switch on the space's Agent page"
	case c.Key == NewWorktreesOnKey:
		return "it is New worktrees on, on the space's Overview page"
	case c.Key == SandboxGrantKey(GrantCommand) || c.Key == SandboxGrantKey(GrantMount):
		return "Allow on This Mac's answer is taken back on the space's Runs on your Mac page, and given where it asks"
	case strings.HasPrefix(c.Key, "mac.sandbox-grants."):
		return "a sandbox value allowed is taken back on the space's Sandbox page"
	case strings.HasPrefix(c.Key, "mac.scripts."):
		return "a script's Always is changed on the space's Runs on your Mac page"
	case strings.HasPrefix(c.Key, "mac.team-kept."):
		return "a Don't Allow or a Revoke is taken back with Allow… on the space's Overview"
	case strings.HasPrefix(c.Key, "mac.team-undone."):
		return "what waits again is answered on the space's Overview"
	case c.Key == RepoTrustKey:
		return "it is the Repository row on the space's Overview: Trust… or Revoke"
	case strings.HasPrefix(c.Key, "github.grants."):
		return "it is changed in the space's MCP and permissions › github"
	case IsAgentSettingsKey(c.Key):
		return "it is the agent program's own file: set it back there, or with its /model or /config"
	case IsRemEnvServerKey(c.Key):
		return "bento doesn't put an older server back: an update of its server isn't undone"
	case c.By == SetByItself:
		return ""
	case c.Side == SideMac:
		return "it is changed on the space's MCP and permissions page"
	}
	return ""
}

type RecordSettingsChanges struct {
	Changes []SettingsChange
}

type UndoSettingsChange struct{ ID ID }

type NoteSettingsCommitted struct {
	IDs    []ID
	Commit TeamCommit
}

type SettingsChangeMade struct{ Change SettingsChange }

type SettingsHistoryChanged struct{}

type SettingsChangeUndoRequested struct{ Change SettingsChange }

func (RecordSettingsChanges) isCommand()     {}
func (UndoSettingsChange) isCommand()        {}
func (NoteSettingsCommitted) isCommand()     {}
func (SettingsChangeMade) isEvent()          {}
func (SettingsHistoryChanged) isEvent()      {}
func (SettingsChangeUndoRequested) isEvent() {}

func (a *applier) applySettingsHistory(cmd Command) error {
	switch c := cmd.(type) {
	case RecordSettingsChanges:
		if len(c.Changes) == 0 {
			return nil
		}
		for _, ch := range c.Changes {
			if ch.At.IsZero() {
				ch.At = a.now
			}
			if a.joinHandChange(ch) {
				continue
			}
			ch.ID = a.s.newID("chg")
			a.s.SettingsHistory = append(a.s.SettingsHistory, ch)
			if ch.endsAtQuit() && ch.After == "" {
				if a.s.TakenBackThisRun == nil {
					a.s.TakenBackThisRun = map[ID]bool{}
				}
				a.s.TakenBackThisRun[ch.ID] = true
			}
		}
		a.s.PruneSettingsHistory(a.now)
		a.markChangedSince(c.Changes)
		a.historyChanged()
		return nil
	case NoteSettingsCommitted:
		for i := range a.s.SettingsHistory {
			if slices.Contains(c.IDs, a.s.SettingsHistory[i].ID) {
				a.s.SettingsHistory[i].From = c.Commit
			}
		}
		a.historyChanged()
		return nil
	case UndoSettingsChange:
		ch, ok := a.s.SettingsChangeByID(c.ID)
		if !ok {
			return ValidationError{"that change is no longer in History"}
		}
		if why := a.s.SettingsUndoWhy(ch); why != "" {
			return ValidationError{"Can't undo this change: " + why}
		}
		if ch.SpaceID != "" && a.s.space(ch.SpaceID) == nil {
			return ValidationError{"the space " + ch.SpaceName + " isn't open any more"}
		}
		a.emit(SettingsChangeUndoRequested{Change: ch})
		return nil
	}
	return ErrUnknownCommand
}

const HistoryJoin = 3 * time.Second

func (a *applier) joinHandChange(ch SettingsChange) bool {
	if ch.By != SetByHand || ch.From.Hash != "" {
		return false
	}
	i := -1
	for j := len(a.s.SettingsHistory) - 1; j >= 0; j-- {
		if a.s.SettingsHistory[j].row() == ch.row() && a.s.SettingsHistory[j].Kind == ch.Kind {
			i = j
			break
		}
	}
	if i < 0 {
		return false
	}
	last := &a.s.SettingsHistory[i]
	if last.By != SetByHand || last.From.Hash != "" || last.After != ch.Before || ch.At.Sub(last.At) > HistoryJoin || ch.At.Before(last.At) {
		return false
	}
	if last.Before == ch.After {
		a.s.SettingsHistory = slices.Delete(a.s.SettingsHistory, i, i+1)
		return true
	}
	last.After, last.AfterLabel, last.At = ch.After, ch.AfterLabel, ch.At
	return true
}

func (a *applier) historyChanged() {
	a.s.SettingsHistoryRev++
	a.emit(SettingsHistoryChanged{})
}

func (a *applier) made(ch SettingsChange) {
	a.emit(SettingsChangeMade{Change: ch})
}

func (s *State) PruneSettingsHistory(now time.Time) {
	cut := now.Add(-HistoryKeep)
	if !slices.ContainsFunc(s.SettingsHistory, func(c SettingsChange) bool { return c.At.Before(cut) }) {
		return
	}
	newest := map[[3]string]int{}
	for i, c := range s.SettingsHistory {
		if j, ok := newest[c.row()]; !ok || !c.At.Before(s.SettingsHistory[j].At) {
			newest[c.row()] = i
		}
	}
	kept := s.SettingsHistory[:0:0]
	for i, c := range s.SettingsHistory {
		lasts := newest[c.row()] == i && c.Grant == nil && c.Shell == nil
		if !c.At.Before(cut) || lasts {
			kept = append(kept, c)
		}
	}
	s.SettingsHistory = kept
}

type HistoryQuery struct {
	Space   ID
	ThisMac bool
	Key     string
	Since   time.Time
}

func (s *State) SettingsChanges(q HistoryQuery) []SettingsChange {
	var out []SettingsChange
	for i := len(s.SettingsHistory) - 1; i >= 0; i-- {
		c := s.SettingsHistory[i]
		switch {
		case q.Space != "" && c.SpaceID != q.Space,
			q.ThisMac && !c.ThisMac(),
			q.Key != "" && c.Key != q.Key,
			!q.Since.IsZero() && c.At.Before(q.Since):
			continue
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(x, y SettingsChange) int { return y.At.Compare(x.At) })
	return out
}

func (s *State) LastSettingsChange(space ID, key string) (SettingsChange, bool) {
	q := HistoryQuery{Space: space, ThisMac: space == "", Key: key}
	if got := s.SettingsChanges(q); len(got) > 0 {
		return got[0], true
	}
	return SettingsChange{}, false
}

func (s *State) LaterChange(c SettingsChange) (SettingsChange, bool) {
	for i := len(s.SettingsHistory) - 1; i >= 0; i-- {
		o := s.SettingsHistory[i]
		if o.row() != c.row() || o.Kind != c.Kind {
			continue
		}
		if o.ID == c.ID || !o.At.After(c.At) {
			return SettingsChange{}, false
		}
		return o, true
	}
	return SettingsChange{}, false
}

func (s *State) SettingsChangeByID(id ID) (SettingsChange, bool) {
	i := slices.IndexFunc(s.SettingsHistory, func(c SettingsChange) bool { return c.ID == id })
	if i < 0 {
		return SettingsChange{}, false
	}
	return s.SettingsHistory[i], true
}

func spaceChange(sp Space, key, before, after string) SettingsChange {
	label := "Space"
	if key == SpaceKeyName {
		label = "Name"
	}
	return SettingsChange{Kind: ChangeOfSpace, SpaceID: sp.ID, SpaceName: sp.Name, Key: key, Label: label,
		Before: before, After: after, BeforeLabel: before, AfterLabel: after}
}

func SpaceRowKind(key string) SettingsChangeKind {
	if strings.HasPrefix(key, "mcp.") || strings.HasPrefix(key, "mac.") {
		return ChangeOfPermission
	}
	return ChangeOfSetting
}

func teamChanges(sp Space, changes []TeamChange) []SettingsChange {
	out := make([]SettingsChange, 0, len(changes))
	for _, tc := range changes {
		out = append(out, SettingsChange{Kind: SpaceRowKind(tc.Key), SpaceID: sp.ID, SpaceName: sp.Name, Key: tc.Key, Label: tc.Label,
			Side: SideTeam, Before: tc.Was, After: tc.Now, BeforeLabel: tc.Was, AfterLabel: tc.Now, By: SetByTeam, From: tc.From})
	}
	return out
}

const (
	AgentToolsKey     = "mac.agent-tools"
	NewWorktreesOnKey = "mac.new-worktrees-on"
)

func SandboxGrantKey(k GrantKind) string { return "mac.sandbox-grants." + string(k) }

func ScriptKey(kind ScriptKind, name string) string {
	if name != "" {
		return "mac.scripts." + string(kind) + "." + name
	}
	return "mac.scripts." + string(kind)
}

func TeamKeptKey(key string) string { return "mac.team-kept." + key }

func TeamUndoneKey(key string) string { return "mac.team-undone." + key }

func GitHubGrantKey(repo string, area GitHubArea) string {
	return "github.grants." + repo + "." + string(area)
}

func macChange(sp Space, key, label, before, after string) SettingsChange {
	return SettingsChange{Kind: ChangeOfPermission, SpaceID: sp.ID, SpaceName: sp.Name, Key: key, Label: label, Side: SideMac,
		Before: before, After: after, BeforeLabel: before, AfterLabel: after}
}

func onOff(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}

const (
	scriptAsks = "asks"
	scriptRuns = "runs without asking"
)

func (a *applier) scriptChange(repo string, kind ScriptKind, name, before, after string) {
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		if sp.Repo() != repo {
			continue
		}
		label := "Runs on your Mac › " + kind.Label()
		if name != "" {
			label += " " + name
		}
		a.made(macChange(*sp, ScriptKey(kind, name), label, before, after))
	}
}

func gitHubGrantChanges(sp Space, was, now []GitHubGrantRow) []SettingsChange {
	answer := func(rows []GitHubGrantRow, repo string, area GitHubArea) GrantAnswer {
		for _, r := range rows {
			if r.Repo == repo {
				return r.Areas[area]
			}
		}
		return GrantAsk
	}
	write := func(rows []GitHubGrantRow, repo string, area GitHubArea) GrantAnswer {
		for _, r := range rows {
			if r.Repo == repo {
				return r.Writes[area]
			}
		}
		return GrantAsk
	}
	words := func(a GrantAnswer) string {
		switch a {
		case GrantYes:
			return "reads without asking"
		case GrantNo:
			return "never"
		}
		return "asks"
	}
	var repos []string
	for _, rows := range [][]GitHubGrantRow{was, now} {
		for _, r := range rows {
			if !slices.Contains(repos, r.Repo) {
				repos = append(repos, r.Repo)
			}
		}
	}
	var out []SettingsChange
	for _, repo := range repos {
		for _, area := range []GitHubArea{AreaCode, AreaIssues, AreaPullRequests, AreaCI, AreaSecurity, AreaDiscussions} {
			b, n := answer(was, repo, area), answer(now, repo, area)
			if b == n {
				continue
			}
			ch := macChange(sp, GitHubGrantKey(repo, area), "GitHub › "+repo+" › "+area.Label(), words(b), words(n))
			ch.Before, ch.After = string(b), string(n)
			out = append(out, ch)
		}
		for _, area := range GitHubWriteAreas {
			b, n := write(was, repo, area), write(now, repo, area)
			if b == n {
				continue
			}
			ch := macChange(sp, GitHubWriteKey(repo, area), "GitHub › "+repo+" › "+area.Label()+" › Write", writeWords(b), writeWords(n))
			ch.Before, ch.After = string(b), string(n)
			out = append(out, ch)
		}
	}
	return out
}

func GitHubWriteKey(repo string, area GitHubArea) string {
	return "github.writes." + repo + "." + string(area)
}

func writeWords(a GrantAnswer) string {
	switch a {
	case GrantYes:
		return "without asking"
	case GrantNo:
		return "off"
	}
	return "on its card"
}

func EverywhereRuleKey(r MCPToolRule) string {
	place := r.Tool
	if place == "" {
		place = string(r.Group)
	}
	return "permissions.everywhere." + r.Server + "." + place
}

func everywhereChange(r MCPToolRule, was MCPRule) SettingsChange {
	place := r.Tool
	if place == "" {
		place = r.Group.Label()
	}
	return SettingsChange{Kind: ChangeOfPermission, Key: EverywhereRuleKey(r), Label: "Every space: " + r.Server + " › " + place,
		Before: string(was), After: string(r.Rule), BeforeLabel: ruleLabel(was), AfterLabel: ruleLabel(r.Rule)}
}

func ruleLabel(r MCPRule) string {
	if r == MCPRuleMark {
		return ""
	}
	return r.Level()
}

func ServerReviewKey(name string) string { return "mac.server-reviews." + name }

func reviewValue(c MCPConsent) (value, label string) {
	switch {
	case !c.Use:
		return "never", "never in this space"
	case c.WorktreeID != "":
		return "task", "allowed for a task"
	}
	return "space", "allowed in this space"
}

func reviewChange(sp Space, consents []MCPConsent, c MCPConsent) SettingsChange {
	ch := SettingsChange{Kind: ChangeOfPermission, SpaceID: sp.ID, SpaceName: sp.Name, Key: ServerReviewKey(c.Name),
		Label: "Server " + c.Name, Side: SideMac}
	if i := slices.IndexFunc(consents, func(x MCPConsent) bool {
		return x.SpaceID == c.SpaceID && x.MCPDefinition == c.MCPDefinition && (x.WorktreeID == c.WorktreeID || x.WorktreeID == "")
	}); i >= 0 {
		ch.Before, ch.BeforeLabel = reviewValue(consents[i])
	}
	ch.After, ch.AfterLabel = reviewValue(c)
	return ch
}
