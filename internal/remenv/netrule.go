package remenv

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
)

const (
	NetNoLocal = "nolocal"
	NetListed  = "listed"
	NetOpen    = "open"
)

func OpenNetGate() NetGate { return NetGate{mode: NetOpen} }

const MaxNetAllow = 256

type NetRule struct {
	Mode  string
	Allow []string
}

type NetGate struct {
	mode    string
	allow   []netgate.Target
	Skipped []string
	Own     []netip.Addr
	listed  []string
}

func (g NetGate) OnlyListed() bool {
	p, ok := netgate.Mode(g.mode).Parts()
	return ok && p.Internet == netgate.OnlyListed
}

func (g NetGate) ListedRefuses(host string, port uint16) string {
	return netgate.ListedRefuses(g.listed, host, int(port))
}

func (g NetGate) LocalLets(host string) bool {
	p, ok := netgate.Mode(g.mode).Parts()
	return ok && p.Local && netgate.LocalLets(host)
}

func (g NetGate) AllowsListedName(addr netip.Addr, port uint16) (bool, string) {
	ok, why := g.Allows(addr, port)
	if !ok && why == netgate.WhyOnly {
		return true, ""
	}
	return ok, why
}

func (g NetGate) Mode() string { return g.mode }

func heldMode(m string) bool {
	p, ok := netgate.Mode(m).Parts()
	return ok && m != NetOpen && !(p.Internet == netgate.EveryPort && p.MacPorts && p.Local)
}

func CompileNetRule(r NetRule, lookup func(string) ([]netip.Addr, error)) (NetGate, error) {
	if !heldMode(r.Mode) {
		return NetGate{}, fmt.Errorf("%q is no network rule a remote environment holds", r.Mode)
	}
	if len(r.Allow) > MaxNetAllow {
		return NetGate{}, fmt.Errorf("%d exceptions: at most %d", len(r.Allow), MaxNetAllow)
	}
	g := NetGate{mode: r.Mode, listed: slices.Clone(r.Allow)}
	for _, a := range r.Allow {
		if len(a) > 300 || strings.ContainsFunc(a, func(c rune) bool { return c < ' ' || c == 0x7f }) {
			return NetGate{}, errors.New("an exception holds a control character or is too long")
		}
		ts, ok := netTargets(a, lookup)
		if !ok {
			g.Skipped = append(g.Skipped, a)
			continue
		}
		g.allow = append(g.allow, ts...)
	}
	return g, nil
}

func netTargets(s string, lookup func(string) ([]netip.Addr, error)) ([]netgate.Target, bool) {
	return netgate.ParseTarget(s, netip.Addr{}, lookup)
}

func ValidHostName(s string) bool { return netgate.ValidHostName(s) }

func (g NetGate) Allows(addr netip.Addr, port uint16) (bool, string) {
	ok, why := netgate.Gate{Mode: netgate.Mode(g.mode), Allow: g.allow, Own: g.Own}.Check(addr, port, true)
	switch why {
	case netgate.WhyOwn, netgate.WhyNever:
		why = "the remote environment's own or no one's address"
	}
	return ok, why
}

func BlockedEntries(body []byte) ([]byte, bool) {
	type entry struct {
		Addr  string `json:"addr"`
		Asked string `json:"asked,omitempty"`
		Count int    `json:"count"`
	}
	var got []entry
	if json.Unmarshal(body, &got) != nil {
		return nil, false
	}
	var keep []entry
	for _, b := range got {
		ap, err := netip.ParseAddrPort(b.Addr)
		if err != nil || ap.Port() == 0 || ap.Addr().Zone() != "" || b.Count < 1 {
			continue
		}
		if b.Asked != "" && !ValidHostName(b.Asked) {
			continue
		}
		b.Addr = ap.String()
		keep = append(keep, b)
		if len(keep) == 256 {
			break
		}
	}
	if len(keep) == 0 {
		return nil, false
	}
	out, _ := json.Marshal(keep)
	return out, true
}

type netGateJSON struct {
	Mode    string          `json:"mode"`
	Allow   []netTargetJSON `json:"allow"`
	Skipped []string        `json:"skipped,omitempty"`
	Listed  []string        `json:"listed,omitempty"`
}

type netTargetJSON struct {
	Prefix string `json:"prefix"`
	Port   uint16 `json:"port,omitempty"`
}

func (g NetGate) MarshalJSON() ([]byte, error) {
	j := netGateJSON{Mode: g.mode, Skipped: g.Skipped, Listed: g.listed}
	for _, t := range g.allow {
		j.Allow = append(j.Allow, netTargetJSON{Prefix: t.Prefix.String(), Port: t.Port})
	}
	return json.Marshal(j)
}

func (g *NetGate) UnmarshalJSON(b []byte) error {
	var j netGateJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	if !heldMode(j.Mode) && j.Mode != NetOpen {
		return fmt.Errorf("%q is no network rule a remote environment holds", j.Mode)
	}
	if len(j.Allow) > MaxNetAllow*64 {
		return errors.New("too many pinned addresses")
	}
	if len(j.Listed) > MaxNetAllow {
		return errors.New("too many listed addresses")
	}
	out := NetGate{mode: j.Mode, Skipped: j.Skipped, listed: j.Listed}
	for _, t := range j.Allow {
		p, err := netip.ParsePrefix(t.Prefix)
		if err != nil || p != p.Masked() || p.Addr().Zone() != "" {
			return fmt.Errorf("%q is no pinned address", t.Prefix)
		}
		out.allow = append(out.allow, netgate.Target{Prefix: p, Port: t.Port})
	}
	*g = out
	return nil
}
