//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"time"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
)

func applyFirewall(p fwPlan) error {
	if err := install(p, true); err != nil {
		if err2 := install(p, false); err2 != nil {
			return err2
		}
	}
	return nil
}

func install(p fwPlan, record bool) error {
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
	accept := nftables.ChainPolicyAccept
	ch := c.AddChain(&nftables.Chain{
		Name: "output", Table: t, Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookOutput, Priority: nftables.ChainPriorityFilter, Policy: &accept,
	})
	rules := [][]expr.Any{
		{&expr.Meta{Key: expr.MetaKeyOIFNAME, Register: 1}, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: ifname("lo")}, verdict(expr.VerdictAccept)},
		{
			&expr.Ct{Register: 1, Key: expr.CtKeySTATE},
			&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 4, Mask: binaryutil.NativeEndian.PutUint32(expr.CtStateBitESTABLISHED | expr.CtStateBitRELATED), Xor: binaryutil.NativeEndian.PutUint32(0)},
			&expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: []byte{0, 0, 0, 0}},
			verdict(expr.VerdictAccept),
		},
		append(proto(unix.IPPROTO_UDP), append(dport(53), verdict(expr.VerdictAccept))...),
		append(proto(unix.IPPROTO_TCP), append(dport(53), verdict(expr.VerdictAccept))...),
	}
	for _, a := range append([]fwTarget{p.Bento}, p.Allow...) {
		rules = append(rules, target(a, verdict(expr.VerdictAccept)))
	}
	for _, r := range p.Reject {
		end := []expr.Any{&expr.Reject{Type: unix.NFT_REJECT_ICMPX_UNREACH, Code: unix.NFT_REJECT_ICMPX_ADMIN_PROHIBITED}}
		if record {
			end = append(counted(r), end...)
		}
		rules = append(rules, target(r, end...))
	}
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
	return nil
}

func counted(r fwTarget) []expr.Any {
	set, offset, size := "blocked4", uint32(16), uint32(4)
	if r.Net.IP.To4() == nil {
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

func target(t fwTarget, end ...expr.Any) []expr.Any {
	family, offset, size := byte(unix.NFPROTO_IPV4), uint32(16), uint32(4)
	ip, mask := t.Net.IP.To4(), []byte(t.Net.Mask)
	if ip == nil {
		family, offset, size = unix.NFPROTO_IPV6, 24, 16
		ip = t.Net.IP.To16()
	}
	if len(mask) != int(size) {
		mask = net.CIDRMask(int(size)*8, int(size)*8)
	}
	out := []expr.Any{
		&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{family}},
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: offset, Len: size},
		&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: size, Mask: mask, Xor: make([]byte, size)},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: ip.Mask(mask)},
	}
	if t.Port != 0 {
		out = append(out, proto(unix.IPPROTO_TCP)...)
		out = append(out, dport(t.Port)...)
	}
	return append(out, end...)
}
