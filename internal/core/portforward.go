package core

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forward"
)

type PortForward struct {
	Port    int    `json:"port"`
	Address string `json:"address,omitempty"`
	MacPort int    `json:"macPort,omitempty"`
	Stopped bool   `json:"stopped,omitempty"`
}

type LastForward struct {
	Port    int `json:"port"`
	MacPort int `json:"macPort"`
}

type SavePortForward struct {
	PaneID  ID
	Port    int
	Address string
	MacPort int
}

type StopPortForward struct {
	PaneID ID
	Port   int
}

type AddForwardRule struct {
	SpaceID ID
	Port    int
	By      SetBy
	Agent   string
	On      string
}

type RemoveForwardRule struct {
	SpaceID ID
	Port    int
	By      SetBy
	Agent   string
	On      string
}

type SetForwardRules struct {
	SpaceID ID
	Ports   []int
}

func (SavePortForward) isCommand()   {}
func (StopPortForward) isCommand()   {}
func (AddForwardRule) isCommand()    {}
func (RemoveForwardRule) isCommand() {}
func (SetForwardRules) isCommand()   {}

type ForwardRulesChanged struct {
	SpaceID ID
	Added   []int
}

const ForwardRulesKey = "mac.always-forward"

const (
	forwardRulePrefix = "forward.rule."
	forwardPanePrefix = "forward.pane."
)

func ForwardRuleKey(port int) string { return forwardRulePrefix + strconv.Itoa(port) }

func ForwardPaneKey(pane ID, port int) string {
	return forwardPanePrefix + string(pane) + "." + strconv.Itoa(port)
}

func IsForwardKey(key string) bool {
	return strings.HasPrefix(key, forwardRulePrefix) || strings.HasPrefix(key, forwardPanePrefix)
}

func ParseForwardKey(key string) (pane ID, port int, ok bool) {
	if rest, found := strings.CutPrefix(key, forwardRulePrefix); found {
		n, err := strconv.Atoi(rest)
		return "", n, err == nil
	}
	rest, found := strings.CutPrefix(key, forwardPanePrefix)
	i := strings.LastIndex(rest, ".")
	if !found || i <= 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(rest[i+1:])
	return ID(rest[:i]), n, err == nil
}

const forwardNone = "none"

func (s *State) ForwardChange(pane ID, port int, before, after string) SettingsChange {
	sp, _, _, _ := s.Pane(pane)
	whose := s.PaneAgentName(pane) + "'s sandbox in " + s.paneWorktreeName(pane)
	label := forward.HistoryForwarded(port, whose)
	if after == "" {
		label = forward.HistoryStopped(port, whose)
	}
	return SettingsChange{Kind: ChangeOfPermission, SpaceID: sp.ID, SpaceName: sp.Name, Key: ForwardPaneKey(pane, port), Label: label, Side: SideMac,
		Before: before, After: after, BeforeLabel: forwardWords(before), AfterLabel: forwardWords(after)}
}

func forwardRuleChange(sp Space, port int, added bool) SettingsChange {
	at := forward.AddressWords(forward.Localhost, port)
	before, after := at, ""
	if added {
		before, after = "", at
	}
	return SettingsChange{Kind: ChangeOfPermission, SpaceID: sp.ID, SpaceName: sp.Name, Key: ForwardRuleKey(port), Label: forward.HistoryRule(port, sp.Name), Side: SideMac,
		Before: before, After: after, BeforeLabel: forwardWords(before), AfterLabel: forwardWords(after)}
}

func forwardWords(at string) string {
	if at == "" {
		return forwardNone
	}
	return at
}

func (s *State) paneWorktreeName(pane ID) string {
	if _, wt, _, ok := s.Pane(pane); ok {
		return wt.DisplayName()
	}
	return "another tab"
}

func ForwardRulesText(ports []int) string {
	if len(ports) == 0 {
		return ""
	}
	parts := make([]string, len(ports))
	for i, p := range ports {
		parts[i] = strconv.Itoa(p)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func (ForwardRulesChanged) isEvent() {}

func (p Pane) Forward(port int) (PortForward, bool) {
	for _, f := range p.Forwards {
		if f.Port == port {
			return f, true
		}
	}
	return PortForward{}, false
}

func (s *State) PaneAgentWords(pane ID) string {
	_, wt, _, ok := s.Pane(pane)
	if !ok {
		return "another tab"
	}
	return s.PaneAgentName(pane) + " in " + wt.DisplayName()
}

func (s *State) PaneAgentName(pane ID) string {
	if ag, ok := s.AgentForPane(pane); ok && ag.Name != "" {
		return ag.Name
	}
	return string(AgentClaude)
}

func (sp Space) AlwaysForwards(port int) bool {
	return slices.Contains(sp.AlwaysForward, port)
}

func (sp Space) ListsPort(port int) (SandboxPort, bool) {
	for _, p := range sp.Sandbox.Ports {
		if p.Port == port {
			return p, true
		}
	}
	return SandboxPort{}, false
}

func (sp Space) LastForwardOf(port int) int {
	for _, l := range sp.LastForwards {
		if l.Port == port {
			return l.MacPort
		}
	}
	return 0
}

func validPort(n int) bool { return n >= 1 && n <= 65535 }

func (a *applier) applyPortForward(cmd Command) error {
	switch c := cmd.(type) {
	case SavePortForward:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if !validPort(c.Port) || !validPort(c.MacPort) {
			return ValidationError{"A port is a number from 1 to 65535"}
		}
		f := PortForward{Port: c.Port, Address: c.Address, MacPort: c.MacPort}
		if i := slices.IndexFunc(p.Forwards, func(x PortForward) bool { return x.Port == c.Port }); i >= 0 {
			p.Forwards[i] = f
		} else {
			p.Forwards = append(p.Forwards, f)
		}
		if sp, _, _, ok := a.s.Pane(c.PaneID); ok {
			if sp := a.s.space(sp.ID); sp != nil {
				if i := slices.IndexFunc(sp.LastForwards, func(x LastForward) bool { return x.Port == c.Port }); i >= 0 {
					sp.LastForwards[i].MacPort = c.MacPort
				} else {
					sp.LastForwards = append(sp.LastForwards, LastForward{Port: c.Port, MacPort: c.MacPort})
				}
			}
		}
		return nil
	case StopPortForward:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if !validPort(c.Port) {
			return ValidationError{"A port is a number from 1 to 65535"}
		}
		f := PortForward{Port: c.Port, Stopped: true}
		if i := slices.IndexFunc(p.Forwards, func(x PortForward) bool { return x.Port == c.Port }); i >= 0 {
			p.Forwards[i] = f
		} else {
			p.Forwards = append(p.Forwards, f)
		}
		return nil
	case AddForwardRule:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if !validPort(c.Port) {
			return ValidationError{"A port is a number from 1 to 65535"}
		}
		a.setForwardRules(sp, append(slices.Clone(sp.AlwaysForward), c.Port), c.By, c.Agent, c.On)
		return nil
	case RemoveForwardRule:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		a.setForwardRules(sp, slices.DeleteFunc(slices.Clone(sp.AlwaysForward), func(p int) bool { return p == c.Port }), c.By, c.Agent, c.On)
		return nil
	case SetForwardRules:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		for _, p := range c.Ports {
			if !validPort(p) {
				return ValidationError{"A port is a number from 1 to 65535, not " + strconv.Itoa(p)}
			}
		}
		a.setForwardRules(sp, slices.Clone(c.Ports), "", "", "")
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) setForwardRules(sp *Space, ports []int, by SetBy, agent, on string) {
	slices.Sort(ports)
	ports = slices.Compact(ports)
	var added []int
	for _, p := range ports {
		if !slices.Contains(sp.AlwaysForward, p) {
			added = append(added, p)
		}
	}
	var removed []int
	for _, p := range sp.AlwaysForward {
		if !slices.Contains(ports, p) {
			removed = append(removed, p)
		}
	}
	if len(added)+len(removed) == 0 {
		return
	}
	for _, p := range added {
		ch := forwardRuleChange(*sp, p, true)
		ch.By, ch.Agent, ch.On = by, agent, on
		a.made(ch)
	}
	for _, p := range removed {
		ch := forwardRuleChange(*sp, p, false)
		ch.By, ch.Agent, ch.On = by, agent, on
		a.made(ch)
	}
	if len(ports) == 0 {
		ports = nil
	}
	sp.AlwaysForward = ports
	a.emit(ForwardRulesChanged{SpaceID: sp.ID, Added: added})
}
