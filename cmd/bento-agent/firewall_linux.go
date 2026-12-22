//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"time"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
)

func applyFirewall(p fwPlan) error {
	var err error
	for _, r := range rungs {
		if err = install(p, r); err == nil {
			return nil
		}
	}
	return err
}

type rung struct {
	record bool
	drop   bool
	noCt   bool
}

var rungs = []rung{{record: true}, {}, {drop: true}, {drop: true, noCt: true}}

func (r rung) of(rules [][]expr.Any) [][]expr.Any {
	var out [][]expr.Any
	for _, rule := range rules {
		if r.noCt && slices.ContainsFunc(rule, isCt) {
			continue
		}
		rule = slices.Clone(rule)
		for i, e := range rule {
			if _, ok := e.(*expr.Reject); ok && r.drop {
				rule[i] = verdict(expr.VerdictDrop)
			}
		}
		out = append(out, rule)
	}
	return out
}

func isCt(e expr.Any) bool {
	_, ok := e.(*expr.Ct)
	return ok
}

func install(p fwPlan, r rung) error {
	record := r.record
	c, err := nftables.New()
	if err != nil {
		return err
	}
	for _, t := range mustTables(c) {
		if t.Name == "bento" && t.Family == nftables.TableFamilyINet {
			c.DelTable(t)
		}
	}
	t := c.AddTable(&nftables.Table{Family: nftables.TableFamilyINet, Name: "bento"})
	if record {
		for _, s := range []*nftables.Set{
			{Table: t, Name: "blocked4", KeyType: nftables.TypeIPAddr, Dynamic: true, Size: 1024},
			{Table: t, Name: "blocked6", KeyType: nftables.TypeIP6Addr, Dynamic: true, Size: 1024},
		} {
			if err := c.AddSet(s, nil); err != nil {
				return err
			}
		}
	}
	policy := chainPolicy(p)
	ch := c.AddChain(&nftables.Chain{
		Name: "output", Table: t, Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookOutput, Priority: nftables.ChainPriorityFilter, Policy: &policy,
	})
	rules := r.of(ruleExprs(p, record))
	for _, exprs := range rules {
		c.AddRule(&nftables.Rule{Table: t, Chain: ch, Exprs: exprs})
	}
	if err := c.Flush(); err != nil {
		return err
	}
	got, err := c.GetRules(t, ch)
	if err != nil {
		return fmt.Errorf("reading the rules back: %w", err)
	}
	if len(got) != len(rules) {
		return fmt.Errorf("%d rules installed, %d read back", len(rules), len(got))
	}
	back, err := c.ListChain(t, ch.Name)
	if err != nil {
		return fmt.Errorf("reading the chain back: %w", err)
	}
	if back.Policy == nil || *back.Policy != policy {
		return errors.New("the chain's policy read back isn't the one installed")
	}
	return nil
}

func chainPolicy(p fwPlan) nftables.ChainPolicy {
	if p.DropsTheRest() {
		return nftables.ChainPolicyDrop
	}
	return nftables.ChainPolicyAccept
}

func ruleExprs(p fwPlan, record bool) [][]expr.Any {
	var rules [][]expr.Any
	if !p.Parts.DNS() {
		reject := func(six bool) []expr.Any {
			end := []expr.Any{&expr.Reject{Type: unix.NFT_REJECT_ICMPX_UNREACH, Code: unix.NFT_REJECT_ICMPX_ADMIN_PROHIBITED}}
			if record {
				end = append(counted(six), end...)
			}
			return end
		}
		for _, l4 := range []byte{unix.IPPROTO_UDP, unix.IPPROTO_TCP} {
			for _, fam := range []struct {
				proto byte
				six   bool
			}{{unix.NFPROTO_IPV4, false}, {unix.NFPROTO_IPV6, true}} {
				rules = append(rules, cat(
					[]expr.Any{&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{fam.proto}}},
					proto(l4), dport(53), reject(fam.six)))
			}
		}
		rules = append(rules, cat(addrMatch(netip.PrefixFrom(dockerResolver, 32)), reject(false)))
	}
	rules = append(rules, [][]expr.Any{
		{&expr.Meta{Key: expr.MetaKeyOIFNAME, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: ifname("lo")}, verdict(expr.VerdictAccept)},
		{
			&expr.Ct{Register: 1, Key: expr.CtKeySTATE},
			&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 4, Mask: binaryutil.NativeEndian.PutUint32(expr.CtStateBitESTABLISHED | expr.CtStateBitRELATED), Xor: binaryutil.NativeEndian.PutUint32(0)},
			&expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: []byte{0, 0, 0, 0}},
			verdict(expr.VerdictAccept),
		},
	}...)
	if p.Parts.DNS() {
		for _, l4 := range []byte{unix.IPPROTO_UDP, unix.IPPROTO_TCP} {
			rules = append(rules, cat(proto(l4), dport(53), []expr.Any{verdict(expr.VerdictAccept)}))
		}
	}
	rules = append(rules, cat(
		[]expr.Any{&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.NFPROTO_IPV6}}},
		proto(unix.IPPROTO_ICMPV6),
		[]expr.Any{
			&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseTransportHeader, Offset: 0, Len: 1},
			&expr.Cmp{Op: expr.CmpOpGte, Register: 1, Data: []byte{ndFirst}},
			&expr.Cmp{Op: expr.CmpOpLte, Register: 1, Data: []byte{ndLast}},
			verdict(expr.VerdictAccept),
		}))
	for _, r := range p.Rules {
		var port []expr.Any
		if r.Port != 0 {
			port = cat(proto(unix.IPPROTO_TCP), dport(int(r.Port)))
		}
		if r.Accept {
			rules = append(rules, cat(addrMatch(r.Prefix), port, []expr.Any{verdict(expr.VerdictAccept)}))
			continue
		}
		refuse := func(six bool) []expr.Any {
			end := []expr.Any{&expr.Reject{Type: unix.NFT_REJECT_ICMPX_UNREACH, Code: unix.NFT_REJECT_ICMPX_ADMIN_PROHIBITED}}
			if record {
				end = append(counted(six), end...)
			}
			return end
		}
		if r.Prefix.IsValid() {
			rules = append(rules, cat(addrMatch(r.Prefix), port, refuse(r.Prefix.Addr().Is6())))
			continue
		}
		for _, fam := range []struct {
			proto byte
			six   bool
		}{{unix.NFPROTO_IPV4, false}, {unix.NFPROTO_IPV6, true}} {
			rules = append(rules, cat(
				[]expr.Any{&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{fam.proto}}},
				port, refuse(fam.six)))
		}
	}
	return rules
}

func cat(parts ...[]expr.Any) []expr.Any {
	var out []expr.Any
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func counted(six bool) []expr.Any {
	set, offset, size := "blocked4", uint32(16), uint32(4)
	if six {
		set, offset, size = "blocked6", 24, 16
	}
	return []expr.Any{
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: offset, Len: size},
		&expr.Dynset{SrcRegKey: 1, SetName: set, Operation: unix.NFT_DYNSET_OP_UPDATE, Exprs: []expr.Any{&expr.Counter{}}},
	}
}

type blockedAttempt struct {
	Addr  string `json:"addr"`
	Count uint64 `json:"count"`
}

func watchBlocked(url string) error {
	c, err := nftables.New()
	if err != nil {
		return err
	}
	t := &nftables.Table{Family: nftables.TableFamilyINet, Name: "bento"}
	client := &http.Client{Timeout: 3 * time.Second}
	last := ""
	for {
		time.Sleep(2 * time.Second)
		var seen []blockedAttempt
		for _, name := range []string{"blocked4", "blocked6"} {
			s, err := c.GetSetByName(t, name)
			if err != nil {
				continue
			}
			els, err := c.GetSetElements(s)
			if err != nil {
				continue
			}
			for _, e := range els {
				n := uint64(1)
				if e.Counter != nil {
					n = e.Counter.Packets
				}
				seen = append(seen, blockedAttempt{Addr: net.IP(e.Key).String(), Count: n})
			}
		}
		if len(seen) == 0 {
			continue
		}
		sort.Slice(seen, func(i, j int) bool { return seen[i].Count > seen[j].Count })
		b, _ := json.Marshal(seen)
		if string(b) == last {
			continue
		}
		resp, err := client.Post(url, "application/json", bytes.NewReader(b))
		if err != nil {
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil
		}
		last = string(b)
	}
}

func mustTables(c *nftables.Conn) []*nftables.Table {
	ts, _ := c.ListTables()
	return ts
}

func verdict(k expr.VerdictKind) expr.Any { return &expr.Verdict{Kind: k} }

func ifname(n string) []byte {
	b := make([]byte, 16)
	copy(b, n)
	return b
}

func proto(p byte) []expr.Any {
	return []expr.Any{&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{p}}}
}

func dport(port int) []expr.Any {
	return []expr.Any{
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseTransportHeader, Offset: 2, Len: 2},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: binaryutil.BigEndian.PutUint16(uint16(port))},
	}
}

func addrMatch(p netip.Prefix) []expr.Any {
	if !p.IsValid() {
		return nil
	}
	family, offset, size := byte(unix.NFPROTO_IPV4), uint32(16), uint32(4)
	if p.Addr().Is6() {
		family, offset, size = unix.NFPROTO_IPV6, 24, 16
	}
	mask := net.CIDRMask(p.Bits(), int(size)*8)
	ip := p.Masked().Addr().AsSlice()
	return []expr.Any{
		&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{family}},
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: offset, Len: size},
		&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: size, Mask: mask, Xor: make([]byte, size)},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: ip},
	}
}
