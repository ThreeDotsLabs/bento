package core

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

type MCPRule string

const (
	MCPRuleMark MCPRule = ""
	MCPRuleAsks MCPRule = "asks"
	MCPRuleRuns MCPRule = "runs"
	MCPRuleOff  MCPRule = "off"
)

const mcpRuleThrough = "through"

func (r *MCPRule) UnmarshalJSON(b []byte) error {
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v == mcpRuleThrough {
		v = string(MCPRuleRuns)
	}
	*r = MCPRule(v)
	return nil
}

func (r MCPRule) Word() string {
	switch r {
	case MCPRuleOff:
		return "Off"
	case MCPRuleAsks:
		return "Asks"
	case MCPRuleRuns:
		return "Runs"
	}
	return "As marked"
}

func (r MCPRule) Level() string {
	switch r {
	case MCPRuleOff:
		return "Off"
	case MCPRuleAsks:
		return "Ask"
	case MCPRuleRuns:
		return "Allow"
	}
	return "As marked"
}

func ParseMCPRule(s string) (MCPRule, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "off":
		return MCPRuleOff, true
	case "asks":
		return MCPRuleAsks, true
	case "runs":
		return MCPRuleRuns, true
	}
	return MCPRuleMark, false
}

type MCPGroup string

const (
	GroupReadOnly    MCPGroup = "read-only"
	GroupNotMarked   MCPGroup = "not-marked"
	GroupDestructive MCPGroup = "destructive"
)

var MCPGroups = []MCPGroup{GroupReadOnly, GroupNotMarked, GroupDestructive}

func (g MCPGroup) Label() string {
	switch g {
	case GroupReadOnly:
		return "Reads"
	case GroupNotMarked:
		return "Changes"
	case GroupDestructive:
		return "Deletes"
	}
	return string(g)
}

func (g MCPGroup) words(server string) string {
	who := server + "'s tools"
	if server == "" {
		who = "every server's tools"
	}
	switch g {
	case GroupReadOnly:
		return who + " marked as only reading"
	case GroupNotMarked:
		return who + " not marked as only reading"
	case GroupDestructive:
		return who + " marked destructive"
	}
	return who
}

type MCPMark string

const (
	MarkUnknown     MCPMark = ""
	MarkReadOnly    MCPMark = "read-only"
	MarkNone        MCPMark = "no mark"
	MarkDestructive MCPMark = "destructive"
)

func MarkOf(words string) MCPMark {
	switch MCPMark(words) {
	case MarkReadOnly, MarkNone, MarkDestructive:
		return MCPMark(words)
	}
	return MarkUnknown
}

func (m MCPMark) Group() MCPGroup {
	switch m {
	case MarkReadOnly:
		return GroupReadOnly
	case MarkDestructive:
		return GroupDestructive
	}
	return GroupNotMarked
}

type RuleKept string

const (
	KeptDefault  RuleKept = ""
	KeptProject  RuleKept = "project"
	KeptMine     RuleKept = "only me"
	KeptSettings RuleKept = "settings"
	KeptBefore   RuleKept = "before"
)

func (k RuleKept) File() string {
	switch k {
	case KeptProject:
		return "space.yml"
	case KeptMine:
		return "space.local.yml"
	case KeptSettings:
		return "Settings › Permissions"
	case KeptBefore:
		return "bento's state on this Mac"
	}
	return "bento's default"
}

type MCPToolRule struct {
	SpaceID ID        `json:"spaceId,omitempty"`
	Server  string    `json:"server,omitempty"`
	Tool    string    `json:"tool,omitempty"`
	Group   MCPGroup  `json:"group,omitempty"`
	Rule    MCPRule   `json:"rule"`
	At      time.Time `json:"at,omitzero"`
	Kept    RuleKept  `json:"kept,omitempty"`
	Line    int       `json:"line,omitempty"`
	Problem string    `json:"problem,omitempty"`
	Raw     string    `json:"raw,omitempty"`
	Hold    bool      `json:"hold,omitempty"`
}

func (r MCPToolRule) same(o MCPToolRule) bool {
	return r.Server == o.Server && r.Tool == o.Tool && (r.Tool != "" || r.Group == o.Group)
}

func (r MCPToolRule) Place() string {
	if r.Tool != "" {
		return MCPServerWords(r.Server) + " · " + r.Tool
	}
	return r.Group.words(MCPServerWords(r.Server))
}

type RuleNote struct {
	SpaceID ID        `json:"spaceId,omitempty"`
	Server  string    `json:"server"`
	Tool    string    `json:"tool,omitempty"`
	Group   MCPGroup  `json:"group,omitempty"`
	Where   string    `json:"where"`
	At      time.Time `json:"at"`
	Rule    MCPRule   `json:"rule,omitempty"`
	Kept    RuleKept  `json:"kept,omitempty"`
}

type PermissionSettings struct {
	Tools  []MCPToolRule `json:"tools,omitempty"`
	GitHub []GitHubGrant `json:"github,omitempty"`
}

type PaneGrant struct {
	Server string       `json:"server,omitempty"`
	Tool   string       `json:"tool,omitempty"`
	Read   *GitHubGrant `json:"read,omitempty"`
	At     time.Time    `json:"at"`
	Where  string       `json:"where,omitempty"`
	Show   bool         `json:"show,omitempty"`
	Change *ChangeGrant `json:"change,omitempty"`
}

func (g PaneGrant) coversTool(server, tool string) bool {
	return g.Read == nil && !g.Show && g.Change == nil && g.Server == server && g.Tool == tool
}

type RuleLevel int

const (
	LevelDefault RuleLevel = iota
	LevelTool
	LevelServerGroup
	LevelEverywhere
	LevelSpaceGroup
)

type PermissionCall struct {
	Caller    ID
	SpaceID   ID
	Server    string
	Tool      string
	Mark      MCPMark
	Yours     bool
	Tightened bool
}

type Permission struct {
	Rule    MCPRule
	Level   RuleLevel
	By      MCPToolRule
	Over    *MCPToolRule
	Counted bool
	Grant   *PaneGrant
	Note    *RuleNote
	Why     string
}

func (p Permission) Runs() bool {
	return p.Rule == MCPRuleRuns || p.Rule == MCPRuleAsks && p.Grant != nil
}

func (p Permission) Off() bool { return p.Rule == MCPRuleOff }

type permSource interface {
	permSpace(id ID) (name string, m *MCPSettings)
	permEverywhere() []MCPToolRule
	permBefore(space ID) []MCPToolRule
	permPane(caller ID) (space ID, grants []PaneGrant, ok bool)
	permNote(space ID, r MCPToolRule) *RuleNote
}

func (s *State) Permission(c PermissionCall) Permission { return resolve(s, c) }

func (s *State) permSpace(id ID) (string, *MCPSettings) {
	if sp := s.space(id); sp != nil {
		return sp.Name, &sp.MCP
	}
	return "", nil
}

func (s *State) permEverywhere() []MCPToolRule { return s.Settings.Permissions.Tools }

func (s *State) permBefore(space ID) []MCPToolRule {
	var out []MCPToolRule
	for _, r := range s.MCP.Rules {
		if r.SpaceID == space {
			r.Kept = KeptBefore
			out = append(out, r)
		}
	}
	return out
}

func (s *State) permPane(caller ID) (ID, []PaneGrant, bool) {
	if caller == CallerConcierge {
		return "", s.Concierge.Grants, true
	}
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			for k := range s.Spaces[i].Worktrees[j].Tabs {
				t := &s.Spaces[i].Worktrees[j].Tabs[k]
				for j := range t.Panes {
					p := &t.Panes[j]
					if p.ID == caller {
						return s.Spaces[i].ID, p.Grants, true
					}
				}
			}
		}
	}
	return "", nil, false
}

func (s *State) permNote(space ID, r MCPToolRule) *RuleNote {
	return noteOf(s.MCP.Notes, space, r)
}

func noteOf(notes []RuleNote, space ID, r MCPToolRule) *RuleNote {
	for i := range notes {
		n := &notes[i]
		if n.SpaceID != space || n.Server != r.Server || n.Tool != r.Tool || r.Tool == "" && n.Group != r.Group {
			continue
		}
		if n.Rule != MCPRuleMark && n.Rule != r.Rule || n.Kept != KeptDefault && n.Kept != r.Kept {
			continue
		}
		return n
	}
	return nil
}

type settingsSource struct{ m *MCPSettings }

func (s settingsSource) permSpace(ID) (string, *MCPSettings) { return "", s.m }
func (settingsSource) permEverywhere() []MCPToolRule         { return nil }
func (settingsSource) permBefore(ID) []MCPToolRule           { return nil }
func (settingsSource) permPane(ID) (ID, []PaneGrant, bool)   { return "", nil, false }
func (settingsSource) permNote(ID, MCPToolRule) *RuleNote    { return nil }

type PermBook struct {
	spaces     map[ID]permSpace
	everywhere []MCPToolRule
	before     []MCPToolRule
	panes      map[ID]permPane
	notes      []RuleNote
}

type permSpace struct {
	name string
	mcp  MCPSettings
}

type permPane struct {
	space  ID
	grants []PaneGrant
}

func (s *State) sessionToolGrants(caller ID) *[]PaneGrant {
	if caller == CallerConcierge {
		return &s.Concierge.Grants
	}
	if p := s.pane(caller); p != nil {
		return &p.Grants
	}
	return nil
}

func (s *State) PermBook() PermBook {
	b := PermBook{spaces: map[ID]permSpace{}, panes: map[ID]permPane{},
		everywhere: slices.Clone(s.Settings.Permissions.Tools), before: slices.Clone(s.MCP.Rules), notes: slices.Clone(s.MCP.Notes)}
	b.panes[CallerConcierge] = permPane{grants: slices.Clone(s.Concierge.Grants)}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		m := sp.MCP
		m.Rules = slices.Clone(m.Rules)
		b.spaces[sp.ID] = permSpace{name: sp.Name, mcp: m}
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.Kind == PaneAgent {
						b.panes[p.ID] = permPane{space: sp.ID, grants: slices.Clone(p.Grants)}
					}
				}
			}
		}
	}
	return b
}

func (b PermBook) Resolve(c PermissionCall) Permission { return resolve(b, c) }

func (b PermBook) permSpace(id ID) (string, *MCPSettings) {
	sp, ok := b.spaces[id]
	if !ok {
		return "", nil
	}
	return sp.name, &sp.mcp
}

func (b PermBook) permEverywhere() []MCPToolRule { return b.everywhere }

func (b PermBook) permBefore(space ID) []MCPToolRule {
	var out []MCPToolRule
	for _, r := range b.before {
		if r.SpaceID == space {
			r.Kept = KeptBefore
			out = append(out, r)
		}
	}
	return out
}

func (b PermBook) permPane(caller ID) (ID, []PaneGrant, bool) {
	p, ok := b.panes[caller]
	return p.space, p.grants, ok
}

func (b PermBook) permNote(space ID, r MCPToolRule) *RuleNote { return noteOf(b.notes, space, r) }

func resolve(src permSource, c PermissionCall) Permission {
	space := c.SpaceID
	grants := []PaneGrant(nil)
	if s, g, ok := src.permPane(c.Caller); ok {
		grants = g
		if space == "" {
			space = s
		}
	}
	name, m := src.permSpace(space)
	var spaceRules []MCPToolRule
	if m != nil {
		spaceRules = m.Rules
	}
	group := c.Mark.Group()
	p := Permission{}
	found := false
	pick := func(level RuleLevel, rules []MCPToolRule, at MCPToolRule) bool {
		r, over, ok := pickRule(rules, at)
		if !ok {
			return false
		}
		p.Level, p.By, p.Over, found = level, r, over, true
		return true
	}
	if c.Tool != "" {
		at := MCPToolRule{Server: c.Server, Tool: c.Tool}
		if !pick(LevelTool, spaceRules, at) {
			pick(LevelTool, src.permBefore(space), at)
		}
	}
	if !found {
		pick(LevelServerGroup, spaceRules, MCPToolRule{Server: c.Server, Group: group})
	}
	if !found && c.Tool != "" {
		pick(LevelEverywhere, src.permEverywhere(), MCPToolRule{Server: c.Server, Tool: c.Tool})
	}
	if !found {
		pick(LevelEverywhere, src.permEverywhere(), MCPToolRule{Server: c.Server, Group: group})
	}
	if !found {
		pick(LevelSpaceGroup, spaceRules, MCPToolRule{Group: group})
	}
	if !found {
		p.Rule, p.Level = MCPRuleAsks, LevelDefault
		if c.Mark == MarkReadOnly {
			p.Rule = MCPRuleRuns
		}
	} else {
		p.Rule = p.By.Rule
		if p.By.Problem != "" {
			p.Rule = MCPRuleAsks
		}
		note := space
		if p.Level == LevelEverywhere {
			note = ""
		}
		p.Note = src.permNote(note, p.By)
	}
	if p.Rule == MCPRuleRuns && p.By.Kept == KeptProject && c.Yours {
		p.Rule, p.Counted = MCPRuleAsks, true
	}
	if p.Rule == MCPRuleAsks {
		for i := range grants {
			if grants[i].coversTool(c.Server, c.Tool) {
				p.Grant = &grants[i]
				break
			}
		}
	}
	p.Why = permWhy(c, p, name)
	return p
}

func pickRule(rules []MCPToolRule, at MCPToolRule) (MCPToolRule, *MCPToolRule, bool) {
	var mine, project, other *MCPToolRule
	for i := range rules {
		r := &rules[i]
		if !r.same(at) || r.Rule == MCPRuleMark {
			continue
		}
		switch r.Kept {
		case KeptMine:
			mine = pickHold(mine, r)
		case KeptProject:
			project = pickHold(project, r)
		default:
			other = pickHold(other, r)
		}
	}
	switch {
	case mine != nil:
		var over *MCPToolRule
		if project != nil && project.Rule != mine.Rule {
			o := *project
			over = &o
		}
		return *mine, over, true
	case project != nil:
		return *project, nil, true
	case other != nil:
		return *other, nil, true
	}
	return MCPToolRule{}, nil, false
}

func pickHold(had, r *MCPToolRule) *MCPToolRule {
	if had == nil || had.Hold && !r.Hold {
		return r
	}
	return had
}

func permWhy(c PermissionCall, p Permission, space string) string {
	server, tool := MCPServerWords(c.Server), c.Tool
	if tool == "" {
		tool = p.By.Group.words(server)
	}
	where := "in " + space
	if space == "" {
		where = "here"
	}
	switch {
	case p.Counted:
		return p.By.Kept.File() + " says Runs, but a project's file can't let your own servers' tools run: it counts as Asks"
	case p.By.Problem != "":
		return p.By.Kept.File() + " line " + itoa(p.By.Line) + " isn't a rule (" + p.By.Problem + "): it counts as Asks"
	case p.Rule == MCPRuleOff && p.Level == LevelEverywhere:
		return "the user turned " + p.By.Place() + " off everywhere, in Settings › Permissions"
	case p.Rule == MCPRuleOff:
		return "the user turned " + p.By.Place() + " off " + where + ", in " + PermissionsPage(space)
	case p.Rule == MCPRuleAsks && p.Grant != nil:
		return "the user allowed " + tool + " for this session"
	case p.Level == LevelEverywhere:
		return "Settings › Permissions says " + p.By.Place() + " " + strings.ToLower(p.Rule.Word()) + " everywhere"
	case p.Level != LevelDefault && p.By.Hold:
		if p.Rule == MCPRuleRuns {
			return p.By.Kept.File() + " says hold-writes: no: " + p.By.Place() + " run without asking"
		}
		return p.By.Kept.File() + " says hold-writes: yes: " + p.By.Place() + " ask"
	case p.Level != LevelDefault:
		return space + "'s rule in " + p.By.Kept.File() + " says " + p.By.Place() + " " + strings.ToLower(p.Rule.Word())
	case c.Tightened:
		return server + " marked " + tool + " read-only before and marks it as writing now"
	case c.Mark == MarkReadOnly:
		return server + " marks " + tool + " read-only"
	case c.Mark == MarkDestructive:
		return server + " marks " + tool + " destructive"
	case c.Mark == MarkUnknown && c.Tool != "":
		return "bento never saw " + server + " list " + tool + ": nothing says it only reads"
	}
	return server + " doesn't mark " + tool + " read-only"
}

func (s *State) ServerOff(space ID, server string, yours bool) bool {
	return serverOff(s, space, server, yours)
}

func (b PermBook) ServerOff(space ID, server string, yours bool) bool {
	return serverOff(b, space, server, yours)
}

func serverOff(src permSource, space ID, server string, yours bool) bool {
	if server == "" {
		return false
	}
	for _, g := range MCPGroups {
		mark := MarkNone
		switch g {
		case GroupReadOnly:
			mark = MarkReadOnly
		case GroupDestructive:
			mark = MarkDestructive
		}
		if !resolve(src, PermissionCall{SpaceID: space, Server: server, Mark: mark, Yours: yours}).Off() {
			return false
		}
	}
	_, m := src.permSpace(space)
	var rules []MCPToolRule
	if m != nil {
		rules = m.Rules
	}
	rules = append(append(slices.Clone(rules), src.permBefore(space)...), src.permEverywhere()...)
	for _, r := range rules {
		if r.Server == server && r.Tool != "" && !resolve(src, PermissionCall{SpaceID: space, Server: server, Tool: r.Tool, Yours: yours, Mark: MarkUnknown}).Off() {
			return false
		}
	}
	return true
}

func (s *State) OffTools(space ID, server string, yours bool) []string {
	return offTools(s, space, server, yours)
}

func (b PermBook) OffTools(space ID, server string, yours bool) []string {
	return offTools(b, space, server, yours)
}

func offTools(src permSource, space ID, server string, yours bool) []string {
	_, m := src.permSpace(space)
	var rules []MCPToolRule
	if m != nil {
		rules = m.Rules
	}
	var out []string
	for _, r := range append(append(slices.Clone(rules), src.permBefore(space)...), src.permEverywhere()...) {
		if r.Server != server || r.Tool == "" || slices.Contains(out, r.Tool) {
			continue
		}
		if resolve(src, PermissionCall{SpaceID: space, Server: server, Tool: r.Tool, Yours: yours, Mark: MarkUnknown}).Off() {
			out = append(out, r.Tool)
		}
	}
	slices.Sort(out)
	return out
}

func (s *State) ToolRuleOf(space ID, server, tool string) MCPToolRule {
	return s.RuleAt(space, MCPToolRule{Server: server, Tool: tool})
}

func (s *State) RuleAt(space ID, at MCPToolRule) MCPToolRule {
	at = MCPToolRule{Server: at.Server, Tool: at.Tool, Group: at.Group}
	if at.Tool != "" {
		at.Group = ""
	}
	var rules []MCPToolRule
	if sp := s.space(space); sp != nil {
		rules = sp.MCP.Rules
	}
	if r, _, ok := pickRule(rules, at); ok {
		return r
	}
	if r, _, ok := pickRule(s.permBefore(space), at); ok {
		return r
	}
	return at
}

type StagedPermissions struct {
	s      *State
	space  ID
	m      MCPSettings
	before []MCPToolRule
	staged []MCPToolRule
}

func (s *State) Staged(space ID, rules []MCPToolRule, project bool) *StagedPermissions {
	st := &StagedPermissions{s: s, space: space, staged: slices.Clone(rules)}
	if sp := s.space(space); sp != nil {
		st.m = sp.MCP
	}
	kept := KeptMine
	if project {
		kept = KeptProject
	}
	st.m.Rules, st.before = slices.Clone(st.m.Rules), s.permBefore(space)
	for _, r := range rules {
		st.m.Rules = layRule(st.m.Rules, r, kept, time.Time{})
		st.before = slices.DeleteFunc(st.before, func(x MCPToolRule) bool { return x.same(r) })
	}
	return st
}

func (st *StagedPermissions) Permission(c PermissionCall) Permission { return resolve(st, c) }

func (st *StagedPermissions) ServerOff(server string, yours bool) bool {
	return serverOff(st, st.space, server, yours)
}

func (st *StagedPermissions) Rules() []MCPToolRule { return st.m.Rules }

func (st *StagedPermissions) permSpace(id ID) (string, *MCPSettings) {
	name, m := st.s.permSpace(id)
	if id == st.space && m != nil {
		return name, &st.m
	}
	return name, m
}

func (st *StagedPermissions) permEverywhere() []MCPToolRule { return st.s.permEverywhere() }

func (st *StagedPermissions) permBefore(space ID) []MCPToolRule {
	if space == st.space {
		return st.before
	}
	return st.s.permBefore(space)
}

func (st *StagedPermissions) permPane(caller ID) (ID, []PaneGrant, bool) {
	return st.s.permPane(caller)
}

func (st *StagedPermissions) permNote(space ID, r MCPToolRule) *RuleNote {
	if space == st.space && slices.ContainsFunc(st.staged, func(x MCPToolRule) bool { return x.same(r) }) {
		return nil
	}
	return st.s.permNote(space, r)
}

func layRule(rules []MCPToolRule, r MCPToolRule, kept RuleKept, at time.Time) []MCPToolRule {
	r.SpaceID, r.Kept, r.Line, r.Problem, r.Hold = "", kept, 0, "", false
	if r.At.IsZero() {
		r.At = at
	}
	rules = slices.DeleteFunc(rules, func(x MCPToolRule) bool {
		return x.same(r) && !x.Hold && (x.Kept == kept || kept == KeptProject && x.Kept == KeptMine)
	})
	if r.Rule == MCPRuleMark {
		return rules
	}
	return append(rules, r)
}

func (b PermBook) SpaceName(id ID) string { return b.spaces[id].name }

func (b PermBook) AllRun(space ID, server string, yours bool) bool {
	for _, mark := range []MCPMark{MarkReadOnly, MarkNone, MarkDestructive} {
		if !resolve(b, PermissionCall{SpaceID: space, Server: server, Mark: mark, Yours: yours}).Runs() {
			return false
		}
	}
	_, m := b.permSpace(space)
	var rules []MCPToolRule
	if m != nil {
		rules = m.Rules
	}
	for _, r := range append(append(slices.Clone(rules), b.permBefore(space)...), b.everywhere...) {
		if r.Server == server && r.Tool != "" && resolve(b, PermissionCall{SpaceID: space, Server: server, Tool: r.Tool, Yours: yours, Mark: MarkUnknown}).Rule != MCPRuleRuns {
			return false
		}
	}
	return true
}

func (b PermBook) RuledServers(space ID) []string {
	_, m := b.permSpace(space)
	var rules []MCPToolRule
	if m != nil {
		rules = m.Rules
	}
	var out []string
	for _, r := range append(append(slices.Clone(rules), b.permBefore(space)...), b.everywhere...) {
		if r.Server != "" && !slices.Contains(out, r.Server) {
			out = append(out, r.Server)
		}
	}
	slices.Sort(out)
	return out
}
