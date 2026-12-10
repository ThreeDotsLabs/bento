package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

type portsOut struct {
	Ports []portOut `json:"ports"`
	Note  string    `json:"note"`
}

type portOut struct {
	Port    int    `json:"port"`
	Program string `json:"program,omitempty"`
	Kind    string `json:"kind"`
	Listens bool   `json:"listens"`
	State   string `json:"state"`
	Address string `json:"address,omitempty"`
	Says    string `json:"says"`
}

type forwardArgs struct {
	Port    int    `json:"port"`
	MacPort int    `json:"mac_port"`
	Address string `json:"address"`
}

func errForwardNotAllowed(port int) error {
	return fmt.Errorf("the user didn't allow it: port %d of your sandbox isn't forwarded to the Mac. Don't ask again this task; if they need it, say in words what they would open there and why", port)
}

func (a *App) forwardPane(caller concierge.Caller) (core.ID, error) {
	if err := a.notAnAgentTab(caller); err != nil {
		return "", err
	}
	if !caller.Agent() {
		return "", errors.New("the ports' tools are an agent's, of its own sandbox")
	}
	_, _, p, ok := a.State.Pane(caller.ID)
	if !ok {
		return "", errors.New("your tab is gone")
	}
	if v := a.PaneForwards(caller.ID); !v.Available {
		if p.Sandbox.Type == core.SandboxMac {
			return "", errors.New("you run in the Mac sandbox: " + forward.NothingToForward)
		}
		return "", errors.New(forward.NoDockerSandbox + ": a server you start listens on the Mac directly, or nowhere the Mac reaches")
	}
	return caller.ID, nil
}

func (a *App) forwardTool(ctx context.Context, caller concierge.Caller, tool string, raw json.RawMessage) (any, error) {
	var args forwardArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("arguments: %w", err)
		}
	}
	var out any
	var err error
	switch tool {
	case core.ListPortsTool:
		out, err = a.listPortsTool(ctx, caller)
	case core.ForwardPortTool:
		out, err = a.forwardPortTool(ctx, caller, args)
	case core.StopForwardingTool:
		out, err = a.stopForwardingTool(ctx, caller, args)
	default:
		return nil, errors.New("unknown tool " + tool)
	}
	if err != nil {
		return nil, err
	}
	return saidAnswer(out), nil
}

func (a *App) listPortsTool(ctx context.Context, caller concierge.Caller) (any, error) {
	var out portsOut
	var refused error
	if err := a.onLoop(ctx, func() {
		pane, err := a.forwardPane(caller)
		if err != nil {
			refused = err
			return
		}
		v := a.PaneForwards(pane)
		a.ReadForwardsNow(pane)
		out.Ports = []portOut{}
		for _, r := range v.Rows {
			o := portOut{Port: r.Port, Program: r.Program, Kind: r.Kind.String(), Listens: r.Listens, State: r.State.String(), Says: forward.RowWords(r, a.forwardHolderWords(r))}
			if r.IsForwarded() {
				o.Address = forward.AddressWords(r.Address, r.MacPort)
			}
			out.Ports = append(out.Ports, o)
		}
		switch {
		case !v.Read:
			out.Note = "bento hasn't read your sandbox's ports yet: call again in a few seconds."
		case len(out.Ports) == 0:
			out.Note = "Nothing listens in your sandbox yet."
		default:
			out.Note = "A port reaches the Mac only through a forward: forward_port asks the user for one, on the Mac's localhost."
		}
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return out, nil
}

func (a *App) forwardHolderWords(r forward.Row) string {
	if r.Cant == nil || r.Cant.ByPane == "" {
		return ""
	}
	return a.State.PaneAgentWords(core.ID(r.Cant.ByPane))
}

func (a *App) forwardPortTool(ctx context.Context, caller concierge.Caller, args forwardArgs) (any, error) {
	if strings.TrimSpace(args.Address) != "" {
		return nil, errors.New("forward_port has no address: a forward an agent asks for is always the Mac's localhost (another address of the Mac is the user's own pick, in " + forward.PanelName + " on your tab)")
	}
	if args.Port < 1 || args.Port > forward.MaxPort {
		return nil, fmt.Errorf("port %d is no port of your sandbox: a port is 1 to %d (list_ports lists what listens)", args.Port, forward.MaxPort)
	}
	if args.MacPort != 0 && (args.MacPort < 1 || args.MacPort > forward.MaxPort) {
		return nil, fmt.Errorf("mac_port %d is no port: a port is 1 to %d; omit it for the same number", args.MacPort, forward.MaxPort)
	}
	var said string
	var refused error
	var asked chan core.MCPAskAnswered
	var askID core.ID
	if err := a.onLoop(ctx, func() {
		pane, err := a.forwardPane(caller)
		if err != nil {
			refused = err
			return
		}
		if a.forwardOwnPort(pane, args.Port) {
			refused = errors.New(forward.OwnPortWords(args.Port))
			return
		}
		sp, _, _, _ := a.State.Pane(pane)
		r, _ := a.PaneForwards(pane).Row(args.Port)
		at := ""
		if r.IsForwarded() && r.State != forward.Published {
			at = forward.AddressWords(r.Address, r.MacPort)
		}
		switch {
		case r.IsForwarded() && (args.MacPort == 0 || args.MacPort == r.MacPort && forward.IsLocal(r.Address)):
			said = "Already forwarded: port " + strconv.Itoa(args.Port) + " of this sandbox is at " + forward.AddressWords(r.Address, r.MacPort) + " on the Mac"
			return
		case sp.AlwaysForwards(args.Port) && args.MacPort == 0 || sp.AlwaysForwards(args.Port) && args.MacPort == args.Port:
			said = "The user's rule forwards port " + strconv.Itoa(args.Port) + " of every sandbox in " + sp.Name + " to the same number on the Mac's localhost when it listens: " + forward.RowWords(r, a.forwardHolderWords(r))
			return
		}
		macPort, taken, last := args.MacPort, 0, false
		if macPort == 0 {
			s := a.SuggestForward(pane, args.Port, forward.Localhost)
			macPort, taken, last = s.MacPort, s.Taken, s.Last
		}
		if macPort == 0 {
			refused = fmt.Errorf("no port near %d is free on the Mac's localhost: tell the user which server holds them, or ask for another mac_port", args.Port)
			return
		}
		fields := []core.MCPArg{{Name: "port", Value: strconv.Itoa(args.Port)}}
		if args.MacPort != 0 {
			fields = append(fields, core.MCPArg{Name: "mac_port", Value: strconv.Itoa(args.MacPort)})
		}
		ask := core.MCPAsk{Caller: pane, SpaceID: sp.ID, Server: core.BentoServer, Tool: core.ForwardPortTool,
			Args: "port: " + strconv.Itoa(args.Port) + "\nmac_port: " + strconv.Itoa(macPort), Fields: fields,
			Port: args.Port, MacPort: macPort, Program: r.Program, Was: at, Taken: taken, Last: last, Mark: core.MarkUnknown, At: a.now()}
		a.apply(a.now(), core.AskMCPCall{Ask: ask})
		asks := a.State.MCPAsksOf(pane)
		if len(asks) == 0 {
			refused = errors.New("bento could not ask the user about this forward")
			return
		}
		askID = asks[len(asks)-1].ID
		asked = make(chan core.MCPAskAnswered, 1)
		rt := a.mcpRT()
		if rt.asks == nil {
			rt.asks = map[core.ID]chan core.MCPAskAnswered{}
		}
		rt.asks[askID] = asked
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	if said != "" {
		return said, nil
	}
	if say, ok := concierge.WaitOf(ctx); ok {
		say(oswords.Say("Waiting for you in bento: allow port " + strconv.Itoa(args.Port) + " on this Mac"))
	}
	var answer core.MCPAskAnswered
	select {
	case answer = <-asked:
	case <-ctx.Done():
		_ = a.onLoop(context.Background(), func() {
			delete(a.mcpRT().asks, askID)
			a.apply(a.now(), core.EndMCPAsks{Caller: caller.ID, ID: askID})
		})
		return nil, ctx.Err()
	case <-a.closing.Done():
		return nil, errClosing
	}
	if answer.Ended || !answer.Allow {
		return nil, errForwardNotAllowed(args.Port)
	}
	var out string
	if err := a.onLoop(ctx, func() {
		out, refused = a.forwardAllowed(caller.ID, args.Port, answer)
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return out, nil
}

func (a *App) forwardAllowed(pane core.ID, port int, answer core.MCPAskAnswered) (string, error) {
	if _, _, _, ok := a.State.Pane(pane); !ok {
		return "", errors.New("your tab closed while the user answered: nothing is forwarded")
	}
	agent := a.State.PaneAgentName(pane)
	if answer.Scope != core.ScopeSpace {
		var r forward.Row
		a.forwardAs(forwardWho{by: core.SetByAgentAsked, agent: agent, on: "once"}, pane, port, func() {
			r = a.forwardPort(pane, port, forward.Localhost, answer.MacPort)
		})
		if r.IsForwarded() {
			return forward.ForwardedWords(port, r.Address, r.MacPort), nil
		}
		why := "it didn't start"
		if r.Cant != nil {
			why = forward.CantWords(*r.Cant, a.forwardHolderWords(r))
		}
		return "", errors.New("the user allowed it, and nothing is forwarded: " + why + ". Tell the user; they can pick another port in " + forward.PanelName + " on your tab")
	}
	r, _ := a.PaneForwards(pane).Row(port)
	if r.IsForwarded() {
		return forward.ForwardedWords(port, r.Address, r.MacPort) + ", by the rule the user made: every sandbox of the space forwards it", nil
	}
	return "The user made a rule: port " + strconv.Itoa(port) + " of every sandbox of the space is forwarded to the same number on the Mac's localhost when it listens. Now: " + forward.RowWords(r, a.forwardHolderWords(r)), nil
}

func (a *App) stopForwardingTool(ctx context.Context, caller concierge.Caller, args forwardArgs) (any, error) {
	var out string
	var refused error
	if err := a.onLoop(ctx, func() {
		pane, err := a.forwardPane(caller)
		if err != nil {
			refused = err
			return
		}
		r, ok := a.PaneForwards(pane).Row(args.Port)
		switch {
		case !ok || !r.IsForwarded():
			out = "Port " + strconv.Itoa(args.Port) + " of this sandbox isn't forwarded: nothing to stop"
			return
		case r.State == forward.Published:
			refused = errors.New(forward.PublishedWords + ": it has no Stop; a new start of your agent ends it")
			return
		}
		a.forwardAs(forwardWho{by: core.SetByAgentTool, agent: a.State.PaneAgentName(pane), on: core.StopForwardingTool}, pane, args.Port, func() {
			a.stopForward(pane, args.Port)
		})
		out = forward.StoppedForwardingWords(r.Address, r.MacPort)
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return out, nil
}
