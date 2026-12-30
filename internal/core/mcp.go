package core

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
)

type MCPThrough string

const (
	ThroughBento MCPThrough = "bento"
	ThroughAgent MCPThrough = "agent"
)

type MCPHold string

const (
	HoldDefault MCPHold = ""
	HoldYes     MCPHold = "yes"
	HoldNo      MCPHold = "no"
)

type MCPServerSetting struct {
	Through MCPThrough `json:"through,omitempty"`
	Hold    MCPHold    `json:"hold,omitempty"`
}

type MCPSettings struct {
	Mac     MCPThrough                  `json:"-"`
	MacKeep []string                    `json:"-"`
	Through MCPThrough                  `json:"through,omitempty"`
	NoHold  bool                        `json:"noHold,omitempty"`
	Servers map[string]MCPServerSetting `json:"servers,omitempty"`
	Rules   []MCPToolRule               `json:"rules,omitempty"`
}

func (m MCPSettings) ThroughFor(server string) MCPThrough {
	t, _ := m.throughAt(server)
	return t
}

func (m MCPSettings) MacSays(server string) bool {
	_, mac := m.throughAt(server)
	return mac
}

func (m MCPSettings) throughAt(server string) (MCPThrough, bool) {
	if s, ok := m.Servers[server]; ok && s.Through != "" {
		return s.Through, false
	}
	if m.Through != "" {
		return m.Through, false
	}
	if m.Mac == ThroughAgent && !slices.Contains(m.MacKeep, server) {
		return ThroughAgent, true
	}
	return ThroughBento, true
}

func (m MCPSettings) OnMac(app MCPSettingsApp) MCPSettings {
	m.Mac, m.MacKeep = app.Through, slices.Clone(app.Keep)
	return m
}

func (m MCPSettings) HoldsWrites(server string, yours bool) bool {
	if len(m.Rules) == 0 {
		switch m.Servers[server].Hold {
		case HoldYes:
			return true
		case HoldNo:
			return false
		}
		return !m.NoHold
	}
	src := settingsSource{m: &m}
	for _, mark := range []MCPMark{MarkNone, MarkDestructive} {
		if resolve(src, PermissionCall{Server: server, Mark: mark, Yours: yours}).Rule != MCPRuleRuns {
			return true
		}
	}
	for _, r := range m.Rules {
		if r.Server == server && r.Tool != "" && r.Rule != MCPRuleRuns && r.Rule != MCPRuleMark {
			return true
		}
	}
	return false
}

func (m MCPSettings) Equal(o MCPSettings) bool {
	return m.Through == o.Through && m.NoHold == o.NoHold && maps.Equal(m.Servers, o.Servers) && slices.Equal(m.Rules, o.Rules)
}

func CheckMCP(m MCPSettings) error {
	ok := func(t MCPThrough) bool { return t == "" || t == ThroughBento || t == ThroughAgent }
	if !ok(m.Through) {
		return ValidationError{"mcp.through is bento or agent, not " + string(m.Through)}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Servers)) {
		s := m.Servers[name]
		if strings.TrimSpace(name) == "" {
			return ValidationError{"a server under mcp.servers has no name"}
		}
		if !ok(s.Through) {
			return ValidationError{"mcp.servers." + name + " is bento or agent, not " + string(s.Through)}
		}
		switch s.Hold {
		case HoldDefault, HoldYes, HoldNo:
		default:
			return ValidationError{"mcp.servers." + name + ".hold-writes is yes or no, not " + string(s.Hold)}
		}
	}
	return nil
}

type SetSpaceMCP struct {
	SpaceID ID
	MCP     MCPSettings
	Mine    []string
}

type SpaceMCPChanged struct{ SpaceID ID }

type SaveSpaceMCP struct {
	SpaceID ID
	MCP     MCPSettings
	Keys    []string
	Project bool
}

type SpaceMCPSaveRequested struct {
	SpaceID ID
	Path    string
	MCP     MCPSettings
	Keys    []string
	Project bool
}

func (SaveSpaceMCP) isCommand()        {}
func (SpaceMCPSaveRequested) isEvent() {}

func (a *applier) applyMCP(cmd Command) error {
	switch c := cmd.(type) {
	case SetSpaceMCP:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if err := CheckMCP(c.MCP); err != nil {
			return err
		}
		mine := slices.Clone(c.Mine)
		slices.Sort(mine)
		if sp.MCP.Equal(c.MCP) && slices.Equal(sp.MCPMine, mine) {
			a.same = true
			return nil
		}
		sp.MCP, sp.MCPMine = c.MCP, mine
		a.emit(SpaceMCPChanged{SpaceID: sp.ID})
		return nil
	case SaveSpaceMCP:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if err := CheckMCP(c.MCP); err != nil {
			return err
		}
		if len(c.Keys) == 0 {
			return nil
		}
		a.emit(SpaceMCPSaveRequested{SpaceID: sp.ID, Path: sp.Path, MCP: c.MCP, Keys: slices.Clone(c.Keys), Project: c.Project})
		return nil
	case RequestMCPServer:
		if strings.TrimSpace(c.Name) == "" {
			return ValidationError{"which server?"}
		}
		for i, r := range a.s.MCP.Requests {
			if r.Caller == c.Caller && r.Name == c.Name {
				a.s.MCP.Requests[i].Why, a.s.MCP.Requests[i].Hash = c.Why, c.Hash
				a.emit(MCPChanged{})
				return nil
			}
		}
		a.s.MCP.Requests = append(a.s.MCP.Requests, MCPRequest{ID: a.newRuntimeID("mcpreq"), Caller: c.Caller, SpaceID: c.SpaceID, WorktreeID: c.WorktreeID, MCPDefinition: MCPDefinition{Name: c.Name, Hash: c.Hash}, Why: c.Why, At: c.At})
		a.emit(MCPChanged{})
		return nil
	case DecideMCPServer:
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		consent := MCPConsent{SpaceID: c.SpaceID, MCPDefinition: MCPDefinition{Name: c.Name, Hash: c.Hash}, Use: c.Scope != MCPNever, At: c.At}
		switch c.Scope {
		case MCPForTask:
			if c.WorktreeID == "" {
				return ValidationError{"only for this task needs the task's worktree"}
			}
			consent.WorktreeID = c.WorktreeID
		case MCPForSpace, MCPNever:
		default:
			return ValidationError{"unknown scope " + string(c.Scope)}
		}
		if c.AllTools && c.Scope != MCPForSpace {
			return ValidationError{"every tool of a server is allowed with the space's answer only"}
		}
		if sp := a.s.space(c.SpaceID); sp != nil {
			a.made(reviewChange(*sp, a.s.MCP.Consents, consent))
		}
		defs := []MCPDefinition{consent.MCPDefinition}
		if c.Scope == MCPNever {
			for _, x := range a.s.MCP.Consents {
				if x.SpaceID == consent.SpaceID && x.Name == consent.Name && !slices.Contains(defs, x.MCPDefinition) {
					defs = append(defs, x.MCPDefinition)
				}
			}
		}
		a.s.MCP.Consents = slices.DeleteFunc(a.s.MCP.Consents, func(x MCPConsent) bool {
			return x.SpaceID == consent.SpaceID && slices.Contains(defs, x.MCPDefinition) &&
				(x.WorktreeID == consent.WorktreeID || consent.WorktreeID == "")
		})
		for _, d := range defs {
			each := consent
			each.MCPDefinition = d
			a.s.MCP.Consents = append(a.s.MCP.Consents, each)
		}
		a.s.MCP.Later = slices.DeleteFunc(a.s.MCP.Later, func(l MCPLater) bool {
			return l.SpaceID == c.SpaceID && slices.Contains(defs, l.MCPDefinition)
		})
		a.s.MCP.Requests = slices.DeleteFunc(a.s.MCP.Requests, func(r MCPRequest) bool {
			asked := slices.Contains(defs, r.MCPDefinition) || r.Hash == "" && r.Name == c.Name
			answered := r.SpaceID == c.SpaceID && asked && (c.Scope != MCPForTask || r.WorktreeID == c.WorktreeID)
			if answered && consent.Use {
				a.s.MCP.Allowed = append(a.s.MCP.Allowed, MCPAllowed{Caller: r.Caller, Name: r.Name, At: c.At})
			}
			return answered
		})
		a.emit(MCPChanged{})
		a.emit(MCPServerDecided{SpaceID: c.SpaceID, Name: c.Name, Use: consent.Use})
		if c.AllTools {
			a.allowAllTools(a.s.space(c.SpaceID), c.Name, c.Where, c.At)
		}
		return nil
	case PutMCPServersAside:
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		for _, x := range c.Servers {
			a.s.MCP.Later = slices.DeleteFunc(a.s.MCP.Later, func(l MCPLater) bool { return l.SpaceID == c.SpaceID && l.MCPDefinition == x })
			a.s.MCP.Later = append(a.s.MCP.Later, MCPLater{SpaceID: c.SpaceID, MCPDefinition: x, At: c.At})
		}
		a.emit(MCPChanged{})
		return nil
	case AskMCPSignIn:
		if i := slices.IndexFunc(a.s.MCP.SignIns, func(w MCPSignIn) bool { return w.Caller == c.Caller && w.URL == c.URL }); i >= 0 {
			if w := &a.s.MCP.SignIns[i]; w.CallGone || w.Again != c.Again {
				w.CallGone, w.Tool, w.Again = false, c.Tool, c.Again
				a.emit(MCPChanged{})
			}
			return nil
		}
		a.s.MCP.SignIns = append(a.s.MCP.SignIns, MCPSignIn{Caller: c.Caller, Server: c.Server, URL: c.URL, At: c.At, Tool: c.Tool, Again: c.Again})
		a.emit(MCPChanged{})
		return nil
	case MCPSignedIn:
		n := len(a.s.MCP.SignIns)
		a.s.MCP.SignIns = slices.DeleteFunc(a.s.MCP.SignIns, func(w MCPSignIn) bool { return w.URL == c.URL })
		if len(a.s.MCP.SignIns) != n {
			a.emit(MCPChanged{})
		}
		return nil
	case DismissMCPSignIn:
		var dismissed MCPSignIn
		a.s.MCP.SignIns = slices.DeleteFunc(a.s.MCP.SignIns, func(w MCPSignIn) bool {
			if w.Caller == c.Caller && w.URL == c.URL {
				dismissed = w
				return true
			}
			return false
		})
		a.emit(MCPChanged{})
		a.emit(MCPSignInDismissed{Caller: c.Caller, URL: c.URL, SignIn: dismissed})
		return nil
	case SetPaneMCP:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		p.MCP = slices.Clone(c.Uses)
		a.setPaneMCPPlan(p, c.Uses, c.Kept)
		a.emit(PaneChanged{p.ID})
		return nil
	case SetPaneCommand:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		p.Started, p.Wrapped, p.Bento = slices.Clone(c.Lines), c.Wrapped, c.Bento
		a.emit(PaneChanged{p.ID})
		return nil
	case SetMCPThrough:
		if c.Through != "" && c.Through != ThroughBento && c.Through != ThroughAgent {
			return ValidationError{"MCP servers go through bento or each agent on its own, not " + string(c.Through)}
		}
		t := c.Through
		if t == ThroughBento {
			t = ""
		}
		keep := slices.Clone(c.Keep)
		slices.Sort(keep)
		keep = slices.Compact(keep)
		if t == a.s.Settings.MCP.Through && slices.Equal(keep, a.s.Settings.MCP.Keep) {
			return nil
		}
		a.s.Settings.MCP.Through, a.s.Settings.MCP.Keep = t, keep
		a.emit(SettingsChanged{})
		a.emit(MacMCPChanged{})
		return nil
	case SetMCPKeyCommand:
		url := strings.TrimSpace(c.URL)
		if url == "" {
			return ValidationError{"which server?"}
		}
		if strings.TrimSpace(c.Command) == "" {
			delete(a.s.Settings.MCP.KeyCommands, url)
		} else {
			if a.s.Settings.MCP.KeyCommands == nil {
				a.s.Settings.MCP.KeyCommands = map[string]string{}
			}
			a.s.Settings.MCP.KeyCommands[url] = strings.TrimSpace(c.Command)
		}
		a.emit(SettingsChanged{})
		return nil
	case ForgetMCPCaller:
		a.s.MCP.Requests = slices.DeleteFunc(a.s.MCP.Requests, func(r MCPRequest) bool { return r.Caller == c.Caller })
		a.s.MCP.Allowed = slices.DeleteFunc(a.s.MCP.Allowed, func(r MCPAllowed) bool { return r.Caller == c.Caller })
		a.s.MCP.SignIns = slices.DeleteFunc(a.s.MCP.SignIns, func(w MCPSignIn) bool { return w.Caller == c.Caller })
		for _, b := range slices.Clone(a.s.MCP.Browsers) {
			if b.Caller == c.Caller {
				_ = a.applyBrowser(EndBrowserOpen{ID: b.ID})
			}
		}
		a.s.MCP.GitHubReads = slices.DeleteFunc(a.s.MCP.GitHubReads, func(r GitHubRead) bool { return r.Caller == c.Caller })
		a.endMCPAsks(c.Caller, "")
		a.emit(MCPChanged{})
		return nil
	}
	if err := a.applyGitHubGrants(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyChangeRules(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyGrants(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyMCPAsk(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyBrowser(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	if err := a.applyLate(cmd); !errors.Is(err, ErrUnknownCommand) {
		return err
	}
	return ErrUnknownCommand
}

type MCPSettingsApp struct {
	Through     MCPThrough        `json:"through,omitempty"`
	Keep        []string          `json:"keep,omitempty"`
	KeyCommands map[string]string `json:"keyCommands,omitempty"`
}

func (RequestMCPServer) isCommand()   {}
func (DecideMCPServer) isCommand()    {}
func (PutMCPServersAside) isCommand() {}
func (AskMCPSignIn) isCommand()       {}
func (MCPSignedIn) isCommand()        {}
func (DismissMCPSignIn) isCommand()   {}
func (SetPaneMCP) isCommand()         {}
func (SetMCPKeyCommand) isCommand()   {}
func (ForgetMCPCaller) isCommand()    {}
func (SetMCPThrough) isCommand()      {}
func (MacMCPChanged) isEvent()        {}

func (MCPChanged) isEvent()         {}
func (MCPServerDecided) isEvent()   {}
func (MCPSignInDismissed) isEvent() {}

func (SetSpaceMCP) isCommand()   {}
func (SpaceMCPChanged) isEvent() {}

type MCPServerUse struct {
	Name    string
	Hash    string
	Host    string
	Source  string
	Route   string
	Hold    string
	Why     string
	URL     string
	Command string
	Sends   string
	File    string
}

type MCPState struct {
	Consents    []MCPConsent   `json:"consents,omitempty"`
	Later       []MCPLater     `json:"later,omitempty"`
	Requests    []MCPRequest   `json:"-"`
	SignIns     []MCPSignIn    `json:"signIns,omitempty"`
	Browsers    []BrowserAsk   `json:"-"`
	Allowed     []MCPAllowed   `json:"-"`
	GitHubReads []GitHubRead   `json:"githubReads,omitempty"`
	Concierge   []GitHubGrant  `json:"-"`
	Passes      []GitHubPass   `json:"-"`
	Rules       []MCPToolRule  `json:"rules,omitempty"`
	Notes       []RuleNote     `json:"notes,omitempty"`
	Asks        []MCPAsk       `json:"-"`
	Asked       []MCPAskedTool `json:"asked,omitempty"`
}

type MCPConsent struct {
	SpaceID    ID `json:"spaceId"`
	WorktreeID ID `json:"worktreeId,omitempty"`
	MCPDefinition
	Use bool      `json:"use"`
	At  time.Time `json:"at"`
}

type MCPLater struct {
	SpaceID ID `json:"spaceId"`
	MCPDefinition
	At time.Time `json:"at"`
}

func (s *State) MCPPutAside(space ID, name, hash string) bool {
	def := MCPDefinition{Name: name, Hash: hash}
	return slices.ContainsFunc(s.MCP.Later, func(l MCPLater) bool { return l.SpaceID == space && l.MCPDefinition == def })
}

func (s *State) MCPConsented(space, worktree ID, name, hash string) (decided, use bool) {
	return ConsentOf(s.MCP.Consents, space, worktree, name, hash)
}

func ConsentOf(consents []MCPConsent, space, worktree ID, name, hash string) (decided, use bool) {
	def := MCPDefinition{Name: name, Hash: hash}
	for _, task := range []bool{true, false} {
		for _, c := range consents {
			if c.SpaceID != space || c.MCPDefinition != def || (c.WorktreeID != "") != task {
				continue
			}
			if task && c.WorktreeID != worktree {
				continue
			}
			return true, c.Use
		}
	}
	return false, false
}

type MCPRequest struct {
	ID         ID
	Caller     ID
	SpaceID    ID
	WorktreeID ID
	MCPDefinition
	Why string
	At  time.Time
}

type MCPAllowed struct {
	Caller ID
	Name   string
	At     time.Time
}

type MCPSignIn struct {
	Caller   ID        `json:"caller"`
	Server   string    `json:"server"`
	URL      string    `json:"url"`
	At       time.Time `json:"at"`
	Tool     string    `json:"tool,omitempty"`
	CallGone bool      `json:"callGone,omitempty"`
	Again    bool      `json:"again,omitempty"`
}

type MCPScope string

const (
	MCPForSpace MCPScope = "space"
	MCPForTask  MCPScope = "task"
	MCPNever    MCPScope = "never"
)

type RequestMCPServer struct {
	Caller     ID
	SpaceID    ID
	WorktreeID ID
	Name       string
	Hash       string
	Why        string
	At         time.Time
}

type DecideMCPServer struct {
	SpaceID    ID
	WorktreeID ID
	Name       string
	Hash       string
	Scope      MCPScope
	AllTools   bool
	Where      string
	At         time.Time
}

type PutMCPServersAside struct {
	SpaceID ID
	Servers []MCPDefinition
	At      time.Time
}

type MCPDefinition struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
}

type AskMCPSignIn struct {
	Caller ID
	Server string
	URL    string
	At     time.Time
	Tool   string
	Again  bool
}

type MCPSignedIn struct{ URL string }

type DismissMCPSignIn struct {
	Caller ID
	URL    string
}

type SetPaneMCP struct {
	PaneID ID
	Uses   []MCPServerUse
	Kept   bool
}

type SetMCPKeyCommand struct {
	URL     string
	Command string
}

type SetMCPThrough struct {
	Through MCPThrough
	Keep    []string
}

type MacMCPChanged struct{}

type ForgetMCPCaller struct{ Caller ID }

type MCPChanged struct{}

type MCPServerDecided struct {
	SpaceID ID
	Name    string
	Use     bool
}

type MCPSignInDismissed struct {
	Caller ID
	URL    string
	SignIn MCPSignIn
}

func (a *applier) allowAllTools(sp *Space, server, where string, at time.Time) {
	var rules, was []MCPToolRule
	lay := func(place MCPToolRule) {
		before := place
		for _, r := range sp.MCP.Rules {
			if r.same(place) && r.Kept == KeptMine && !r.Hold {
				before.Rule = r.Rule
			}
		}
		was = append(was, before)
		place.Rule = MCPRuleRuns
		rules = append(rules, place)
	}
	for _, g := range MCPGroups {
		lay(MCPToolRule{Server: server, Group: g})
	}
	var tools []string
	for _, r := range sp.MCP.Rules {
		if r.Server == server && r.Tool != "" && !slices.Contains(tools, r.Tool) {
			tools = append(tools, r.Tool)
		}
	}
	for _, tool := range tools {
		place := MCPToolRule{Server: server, Tool: tool}
		if by, _, found := pickRule(sp.MCP.Rules, place); found && (by.Rule == MCPRuleAsks || by.Problem != "") {
			lay(place)
		}
	}
	if where == "" {
		where = "on " + server + "'s ask"
	}
	a.setSpaceRules(sp, rules, KeptMine, where, at)
	a.emit(SpaceRulesSaveRequested{SpaceID: sp.ID, Path: sp.Path, Rules: slices.Clone(rules)})
	a.emit(MCPChanged{})
	page := PermissionsPage(sp.Name)
	_ = a.apply(AddNotice{Notice: Notice{
		Title: MCPServerWords(server) + "'s tools run without asking in " + sp.Name,
		Body:  "every agent there, now and later, until you revoke it in " + page,
		Info:  true, Until: at.Add(AnswerUndoFor),
		Open: OpenPermissions{SpaceID: sp.ID, Server: server}, OpenLabel: page, OpenInBody: true,
		Actions: []NoticeAction{{Label: "Undo", Cmd: SaveSpaceRules{SpaceID: sp.ID, Rules: was, Where: where, At: at}, Plain: true}},
	}})
}
