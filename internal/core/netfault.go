package core

import "strings"

type NetFault struct {
	Why        NetFaultWhy
	Fix        NetFix
	Engine     string
	VM         bool
	MacSandbox bool
	Said       string
}

type NetFaultWhy string

const (
	NetNoFilter     NetFaultWhy = "no-filter"
	NetFilterSilent NetFaultWhy = "silent"
	NetRulesRefused NetFaultWhy = "refused"
)

var NetFaultWhys = []NetFaultWhy{NetNoFilter, NetFilterSilent, NetRulesRefused}

type NetFix string

const (
	NetFixUnknown NetFix = ""
	NetFixRestart NetFix = "restart"
	NetFixLoad    NetFix = "load"
	NetFixKernel  NetFix = "kernel"
	NetFixEngine  NetFix = "engine"
)

type NetFixWords struct{ Title, Text, Command string }

var NetFixes = map[NetFix]NetFixWords{
	NetFixRestart: {"restart this computer", "Linux was updated and the old version is still running, so it can't load its network filter.", ""},
	NetFixLoad:    {"load the network filter", "Linux has it but hasn't loaded it. Run this in a terminal. It asks for your password.", "sudo modprobe nf_tables"},
	NetFixKernel:  {"use another Linux kernel", "This one was built without nftables, and bento can't add it. Your distribution's standard kernel usually has it. A Private VM also works: it runs its own Linux.", ""},
}

func (f NetFault) FixWords() (w NetFixWords, ok bool) {
	if f.Fix == NetFixEngine {
		w = NetFixWords{Title: "update " + f.Engine, Text: "The Linux inside it has no network filter bento can use."}
		if f.MacSandbox {
			w.Text += " The Mac sandbox also works, without Docker."
		}
		return w, true
	}
	w, ok = NetFixes[f.Fix]
	return w, ok
}

func (f NetFault) CantFilter() bool { return f.Why == NetNoFilter || f.Why == NetFilterSilent }

func (f NetFault) CantLine() string {
	if f.VM {
		return "The Private VM can't use Linux's network filter."
	}
	return "Docker can't use Linux's network filter on this Mac."
}

func (f NetFault) Words(space string, m NetworkMode) string {
	needs := " bento needs it to limit what agents reach, as " + space + "'s Network setting asks."
	if p, ok := m.Parts(); ok && p.Internet == InternetEveryPort {
		switch {
		case !p.MacPorts && !p.Local:
			needs = " bento needs it to keep agents off your Mac's ports and local network, as " + space + "'s Network setting asks."
		case !p.MacPorts:
			needs = " bento needs it to keep agents off your Mac's ports, as " + space + "'s Network setting asks."
		case !p.Local:
			needs = " bento needs it to keep agents off your local network, as " + space + "'s Network setting asks."
		}
	}
	s := ""
	switch {
	case f.Why == NetRulesRefused:
		s = "bento couldn't limit what this agent reaches on the network, as " + space + "'s Network setting asks."
	case f.Why == NetFilterSilent && f.Fix == NetFixUnknown:
		s = "Linux's network filter didn't answer in 10 seconds." + needs
	default:
		s = f.CantLine() + needs
	}
	if _, ok := f.FixWords(); !ok {
		s += " bento doesn't know a fix for this one."
	}
	return s
}

func (f NetFault) HowToFix() string {
	w, ok := f.FixWords()
	if !ok {
		return ""
	}
	return strings.TrimSpace("To fix it: " + w.Title + ". " + w.Text + " " + w.Command)
}

type OpenNetwork struct{ PaneID ID }

func (OpenNetwork) isCommand() {}

func (a *applier) openNetwork(c OpenNetwork) error {
	p := a.s.pane(c.PaneID)
	switch {
	case p == nil:
		return NotFoundError{"pane", c.PaneID}
	case p.Kind != PaneAgent:
		return ValidationError{"only an agent tab starts without its network limits"}
	}
	if why, kind := a.s.entryRefused(c.PaneID, a.now, ""); why != "" && kind != refusesWaits {
		return a.s.refusedWith(c.PaneID, a.now, "", why)
	}
	if p.StartNetFault == nil {
		return ValidationError{"its network limits didn't stop it"}
	}
	was := p.OpenNetwork
	p.OpenNetwork = true
	if err := a.apply(RestartPane{PaneID: c.PaneID}); err != nil {
		p.OpenNetwork = was
		return err
	}
	return nil
}
