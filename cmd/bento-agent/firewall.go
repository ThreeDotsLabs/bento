package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
)

type fwPlan struct {
	Mode     netgate.Mode
	Parts    netgate.Parts
	Host     netip.Addr
	MacAddrs []netip.Addr
	Rules    []netgate.Rule
	Allowed  int
	NotFound []string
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
	var notFound []string
	for i, t := range readExceptions(except, host, lookup) {
		switch {
		case t.ok:
			g.Allow = append(g.Allow, t.targets...)
		case t.lookedUp:
			notFound = append(notFound, except[i])
		default:
			return fwPlan{}, fmt.Errorf("exception %q: no address or port it names", except[i])
		}
	}
	return fwPlan{Mode: m, Parts: parts, Host: host, MacAddrs: macs, Rules: g.Rules(), Allowed: len(g.Allow), NotFound: notFound}, nil
}

type readException struct {
	targets      []netgate.Target
	ok, lookedUp bool
}

func readExceptions(except []string, host netip.Addr, lookup func(string) ([]netip.Addr, error)) []readException {
	out := make([]readException, len(except))
	var wg sync.WaitGroup
	for i, e := range except {
		wg.Go(func() {
			r := &out[i]
			r.targets, r.ok = netgate.ParseTarget(e, host, func(name string) ([]netip.Addr, error) {
				r.lookedUp = true
				return lookup(name)
			})
		})
	}
	wg.Wait()
	return out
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

const lookupLimit = 10 * time.Second

func lookupAddrs(name string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupLimit)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", name)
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
	check := fs.Bool("check", false, "install rules in this container's own network only to see that the kernel holds them")
	watch := fs.String("watch", "", "bento's URL for what the rules reject; the helper keeps running")
	var except, macAddrs multi
	fs.Var(&except, "except", "an address the agent may reach")
	fs.Var(&macAddrs, "mac-addr", "another address of the Mac, held as host.docker.internal is")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *check {
		p, err := planFirewall(string(netgate.NoLocal), checkHost, nil, 1, nil, lookupAddrs)
		if err == nil {
			err = installWithin(filterLimit, func() error { return applyFirewall(p) })
		}
		if err != nil {
			return err
		}
		fmt.Println(FirewallInstalled + " checked")
		return nil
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
	if err := installWithin(filterLimit, func() error { return applyFirewall(p) }); err != nil {
		return err
	}
	for _, name := range p.NotFound {
		fmt.Println(sandbox.FirewallNotFound + name)
	}
	fmt.Printf("%s %s: the Mac (%s and %d more addresses) and local ranges blocked; bento's port %d and %d exceptions allowed\n", FirewallInstalled, p.Mode, host, len(p.MacAddrs), *port, p.Allowed-1)
	if *watch != "" {
		return watchBlocked(*watch)
	}
	return nil
}

const FirewallInstalled = sandbox.FirewallInstalled

var checkHost = netip.MustParseAddr("192.0.2.1")

const filterLimit = 10 * time.Second

type filterError struct {
	code int
	err  error
}

func (e filterError) Error() string { return "installing the rules: " + e.err.Error() }
func (e filterError) Unwrap() error { return e.err }

func installWithin(limit time.Duration, install func() error) error {
	done := make(chan error, 1)
	go func() { done <- install() }()
	select {
	case err := <-done:
		switch {
		case err == nil:
			return nil
		case noFilter(err):
			return filterError{sandbox.ExitNoFilter, err}
		}
		return filterError{sandbox.ExitRulesRefused, err}
	case <-time.After(limit):
		return filterError{sandbox.ExitFilterSilent, fmt.Errorf("the kernel didn't answer in %s", limit)}
	}
}

func noFilter(err error) bool {
	for _, no := range []error{syscall.ENOENT, syscall.EOPNOTSUPP, syscall.EPROTONOSUPPORT, syscall.EAFNOSUPPORT} {
		if errors.Is(err, no) {
			return true
		}
	}
	return false
}
