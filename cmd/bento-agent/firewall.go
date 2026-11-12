package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
)

type fwTarget struct {
	Net  *net.IPNet
	Port int
}

func (t fwTarget) String() string {
	s := t.Net.String()
	if t.Port != 0 {
		s += " port " + strconv.Itoa(t.Port)
	}
	return s
}

type fwPlan struct {
	Host   net.IP
	Bento  fwTarget
	Allow  []fwTarget
	Reject []fwTarget
}

var localRanges = []string{
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10", "198.18.0.0/15", "0.250.250.0/24",
	"fc00::/7", "fe80::/10",
}

func planFirewall(host net.IP, bentoPort int, except []string, lookup func(string) ([]net.IP, error)) (fwPlan, error) {
	if host == nil {
		return fwPlan{}, errors.New("no address for the Mac (host.docker.internal)")
	}
	if bentoPort <= 0 {
		return fwPlan{}, errors.New("no port for bento")
	}
	p := fwPlan{Host: host, Bento: fwTarget{Net: single(host), Port: bentoPort}}
	for _, e := range except {
		ts, err := parseTarget(e, host, lookup)
		if err != nil {
			return fwPlan{}, err
		}
		p.Allow = append(p.Allow, ts...)
	}
	p.Reject = append(p.Reject, fwTarget{Net: single(host)})
	for _, r := range localRanges {
		_, n, _ := net.ParseCIDR(r)
		p.Reject = append(p.Reject, fwTarget{Net: n})
	}
	return p, nil
}

func single(ip net.IP) *net.IPNet {
	if v4 := ip.To4(); v4 != nil {
		return &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)}
	}
	return &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)}
}

func parseTarget(s string, host net.IP, lookup func(string) ([]net.IP, error)) ([]fwTarget, error) {
	s = strings.TrimSpace(s)
	addr, port := s, 0
	if h, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return nil, fmt.Errorf("exception %q: bad port", s)
		}
		addr, port = h, n
	}
	if _, n, err := net.ParseCIDR(addr); err == nil {
		return []fwTarget{{Net: n, Port: port}}, nil
	}
	if ip := net.ParseIP(addr); ip != nil {
		return []fwTarget{{Net: single(ip), Port: port}}, nil
	}
	if addr == "host.docker.internal" || addr == "localhost" {
		return []fwTarget{{Net: single(host), Port: port}}, nil
	}
	ips, err := lookup(addr)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("exception %q: no address for %s", s, addr)
	}
	var out []fwTarget
	for _, ip := range ips {
		out = append(out, fwTarget{Net: single(ip), Port: port})
	}
	return out, nil
}

func hostsAddr(r io.Reader, name string) net.IP {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		for _, n := range f[1:] {
			if n == name {
				if ip := net.ParseIP(f[0]); ip != nil {
					return ip
				}
			}
		}
	}
	return nil
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func firewallCmd(args []string) error {
	fs := flag.NewFlagSet("firewall", flag.ContinueOnError)
	port := fs.Int("bento-port", 0, "bento's port on the Mac")
	watch := fs.String("watch", "", "bento's URL for what the rules reject; the helper keeps running")
	var except multi
	fs.Var(&except, "except", "an address the agent may reach")
	if err := fs.Parse(args); err != nil {
		return err
	}
	f, err := os.Open("/etc/hosts")
	if err != nil {
		return err
	}
	host := hostsAddr(f, "host.docker.internal")
	_ = f.Close()
	p, err := planFirewall(host, *port, except, net.LookupIP)
	if err != nil {
		return err
	}
	if err := applyFirewall(p); err != nil {
		return fmt.Errorf("installing the rules: %w", err)
	}
	fmt.Printf("%s the Mac (%s) and local ranges blocked; bento's port %d and %d exceptions allowed\n", FirewallInstalled, host, *port, len(p.Allow))
	if *watch != "" {
		return watchBlocked(*watch)
	}
	return nil
}

const FirewallInstalled = "bento-firewall: installed:"
