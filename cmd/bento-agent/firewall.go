package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
)

type fwPlan struct {
	Mode     netgate.Mode
	Parts    netgate.Parts
	Host     netip.Addr
	MacAddrs []netip.Addr
	Rules    []netgate.Rule
	Allowed  int
}

func (p fwPlan) DropsTheRest() bool { return p.Parts.Internet != netgate.EveryPort }

func planFirewall(mode string, host netip.Addr, macAddrs []string, bentoPort int, except []string, lookup func(string) ([]netip.Addr, error)) (fwPlan, error) {
	m := netgate.Mode(mode)
	parts, ok := m.Parts()
	if !ok || parts.Internet == netgate.EveryPort && parts.MacPorts && parts.Local {
		return fwPlan{}, fmt.Errorf("%q is no network the firewall holds", mode)
	}
	if !host.IsValid() {
		return fwPlan{}, errors.New("no address for the Mac (host.docker.internal)")
	}
	if bentoPort <= 0 || bentoPort > 65535 {
		return fwPlan{}, errors.New("no port for bento")
	}
	host = host.Unmap()
	var macs []netip.Addr
	for _, s := range macAddrs {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return fwPlan{}, fmt.Errorf("the Mac's address %q: %w", s, err)
		}
		macs = append(macs, a)
	}
	g := netgate.Gate{Mode: m, Mac: host, MacAddrs: macs, Allow: []netgate.Target{{Prefix: netip.PrefixFrom(host, host.BitLen()), Port: uint16(bentoPort)}}}
	for _, e := range except {
		ts, ok := netgate.ParseTarget(e, host, lookup)
		if !ok {
			return fwPlan{}, fmt.Errorf("exception %q: no address or port it names", e)
		}
		g.Allow = append(g.Allow, ts...)
	}
	return fwPlan{Mode: m, Parts: parts, Host: host, MacAddrs: macs, Rules: g.Rules(), Allowed: len(g.Allow)}, nil
}

type fwPacket struct {
	Addr            netip.Addr
	Port            uint16
	Proto           string
	ICMPType        uint8
	Loopback, Reply bool
}

var dockerResolver = netip.MustParseAddr("127.0.0.11")

const ndFirst, ndLast = 133, 136

func (p fwPlan) decide(k fwPacket) (bool, string) {
	addr := k.Addr.Unmap().WithZone("")
	switch {
	case !p.Parts.DNS() && (k.Port == 53 && (k.Proto == "udp" || k.Proto == "tcp") || addr == dockerResolver):
		return false, netgate.WhyDNS
	case k.Loopback, k.Reply:
		return true, ""
	case k.Port == 53 && (k.Proto == "udp" || k.Proto == "tcp"):
		return true, ""
	case k.Proto == "icmpv6" && addr.Is6() && k.ICMPType >= ndFirst && k.ICMPType <= ndLast:
		return true, ""
	}
	for _, r := range p.Rules {
		if r.Matches(addr, k.Port, k.Proto == "tcp") {
			return r.Accept, r.Why
		}
	}
	return !p.DropsTheRest(), "the chain's policy"
}

func hostsAddr(r io.Reader, name string) netip.Addr {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		for _, n := range f[1:] {
			if n == name {
				if ip, err := netip.ParseAddr(f[0]); err == nil {
					return ip
				}
			}
		}
	}
	return netip.Addr{}
}

func lookupAddrs(name string) ([]netip.Addr, error) {
	ips, err := net.LookupIP(name)
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, ip := range ips {
		if a, ok := netip.AddrFromSlice(ip); ok {
			out = append(out, a.Unmap())
		}
	}
	return out, nil
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func firewallCmd(args []string) error {
	fs := flag.NewFlagSet("firewall", flag.ContinueOnError)
	mode := fs.String("mode", string(netgate.NoLocal), "the network, as the gate spells it: nolocal (Internet), listed (HTTPS and listed ports), or its parts")
	port := fs.Int("bento-port", 0, "bento's port on the Mac")
	watch := fs.String("watch", "", "bento's URL for what the rules reject; the helper keeps running")
	var except, macAddrs multi
	fs.Var(&except, "except", "an address the agent may reach")
	fs.Var(&macAddrs, "mac-addr", "another address of the Mac, held as host.docker.internal is")
	if err := fs.Parse(args); err != nil {
		return err
	}
	f, err := os.Open("/etc/hosts")
	if err != nil {
		return err
	}
	host := hostsAddr(f, "host.docker.internal")
	_ = f.Close()
	p, err := planFirewall(*mode, host, macAddrs, *port, except, lookupAddrs)
	if err != nil {
		return err
	}
	if err := applyFirewall(p); err != nil {
		return fmt.Errorf("installing the rules: %w", err)
	}
	fmt.Printf("%s %s: the Mac (%s and %d more addresses) and local ranges blocked; bento's port %d and %d exceptions allowed\n", FirewallInstalled, p.Mode, host, len(p.MacAddrs), *port, p.Allowed-1)
	if *watch != "" {
		return watchBlocked(*watch)
	}
	return nil
}

const FirewallInstalled = "bento-firewall: installed:"
