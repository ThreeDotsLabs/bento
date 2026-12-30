package machelper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/helper"
)

var freezeWait = 5 * time.Second

type relayHand struct {
	Listener int                       `json:"listener"`
	Held     []handHeld                `json:"held,omitempty"`
	Told     []handHook                `json:"told,omitempty"`
	Dropped  int                       `json:"dropped,omitempty"`
	Desk     *deskHand                 `json:"desk,omitempty"`
	Lid      *lidHand                  `json:"lid,omitempty"`
	Live     *int                      `json:"live,omitempty"`
	Cut      []string                  `json:"cut,omitempty"`
	Services []helper.KeptService      `json:"services,omitempty"`
	Renewed  helper.RenewedWhileClosed `json:"renewed,omitzero"`
	Since    time.Time                 `json:"since,omitzero"`
}

type handHeld struct {
	FD     int       `json:"fd"`
	Until  time.Time `json:"until"`
	Hook   *handHook `json:"hook,omitempty"`
	Secret int       `json:"secret"`
	ForYou bool      `json:"forYou,omitempty"`
}

type handHook struct {
	Term string `json:"term"`
	Raw  []byte `json:"raw"`
}

type relaySecrets struct {
	Ahead   [][]byte               `json:"ahead,omitempty"`
	Keys    []helper.KeptKey       `json:"keys,omitempty"`
	CACert  []byte                 `json:"ca_cert,omitempty"`
	CAKey   []byte                 `json:"ca_key,omitempty"`
	SignIns []helper.SignIn        `json:"sign_ins,omitempty"`
	MCP     []helper.KeptMCP       `json:"mcp,omitempty"`
	Carried []helper.CarriedSignIn `json:"carried,omitempty"`
}

const hookPrefix = "POST /hook/"

func maskHook(raw []byte, tokens map[string]string) (handHook, bool) {
	rest, ok := bytes.CutPrefix(raw, []byte(hookPrefix))
	if !ok {
		return handHook{}, false
	}
	tok, after, ok := bytes.Cut(rest, []byte("/"))
	if !ok {
		return handHook{}, false
	}
	term, ok := tokens[string(tok)]
	if !ok {
		return handHook{}, false
	}
	return handHook{Term: term, Raw: slices.Concat([]byte(hookPrefix+"-/"), after)}, true
}

func (h handHook) unmask(byTerm map[string]string) ([]byte, bool) {
	tok, ok := byTerm[h.Term]
	rest, cut := bytes.CutPrefix(h.Raw, []byte(hookPrefix+"-/"))
	if !ok || !cut {
		return nil, false
	}
	return slices.Concat([]byte(hookPrefix+tok+"/"), rest), true
}

func hookTokens(kept map[string][]byte) (byToken, byTerm map[string]string) {
	byToken, byTerm = map[string]string{}, map[string]string{}
	for term, b := range kept {
		var k agent.Kept
		if json.Unmarshal(b, &k) == nil && k.Hook != "" {
			byToken[k.Hook] = term
			byTerm[term] = k.Hook
		}
	}
	return byToken, byTerm
}

func (r *relay) Freeze() (remenvserver.Frozen, error) { return r.freeze(false) }

func (r *relay) FreezeForSuccessor() (remenvserver.Frozen, error) { return r.freeze(true) }

func (r *relay) freeze(successor bool) (remenvserver.Frozen, error) {
	tl, ok := r.ln.(*net.TCPListener)
	if !ok {
		return remenvserver.Frozen{}, errors.New("the relay's listener can't be handed over")
	}
	var kept map[string][]byte
	if r.kept != nil {
		kept = r.kept()
	}
	byToken, _ := hookTokens(kept)
	start := time.Now()
	if streaming, ok := r.drainUnless(successor); !ok {
		if r.log != nil {
			r.log("not handing over: model answers still streaming after %s, terminals %s; nothing cut", drainWait, strings.Join(streaming, ", "))
		}
		return remenvserver.Frozen{}, fmt.Errorf("agents' model answers were still streaming in Bento's daemon after %s (%s): it updates at the next start, nothing was cut", drainWait, strings.Join(streaming, ", "))
	}
	if !lockWithin(&r.renewMu, freezeWait) {
		r.undrain()
		return remenvserver.Frozen{}, errors.New("a sign-in is being renewed in Bento's daemon now: update again in a minute")
	}
	r.mu.Lock()
	if r.log != nil && !successor {
		if d := time.Since(start); d >= time.Millisecond {
			r.log("handing over once the model answers ended, after %s", d.Round(time.Millisecond))
		}
	}
	r.frozen, r.draining = true, false
	r.cond.Broadcast()
	r.renewMu.Unlock()
	for c := range r.reading {
		_ = c.SetReadDeadline(time.Now())
	}
	r.mu.Unlock()
	_ = tl.SetDeadline(time.Now())
	r.mu.Lock()
	if !successor {
		for _, cut := range r.serving {
			cut()
		}
	}
	passing := func() int {
		if successor {
			return len(r.reading)
		}
		return r.busy
	}
	wake := time.AfterFunc(freezeWait, func() {
		r.mu.Lock()
		r.cond.Broadcast()
		r.mu.Unlock()
	})
	until := time.Now().Add(freezeWait)
	for (!r.parked || passing() > 0) && time.Now().Before(until) {
		r.cond.Wait()
	}
	wake.Stop()
	if !r.parked || passing() > 0 {
		n := passing()
		r.mu.Unlock()
		r.thaw()
		return remenvserver.Frozen{}, fmt.Errorf("%d of the agents' requests are passing through Bento's daemon now: update again in a minute", n)
	}
	var st relayHand
	var sec relaySecrets
	var fds []int
	fail := func(err error) (remenvserver.Frozen, error) {
		r.mu.Unlock()
		for _, fd := range fds {
			_ = unix.Close(fd)
		}
		r.thaw()
		return remenvserver.Frozen{}, err
	}
	fd, err := dupFD(tl)
	if err != nil {
		return fail(fmt.Errorf("the relay's listener: %w", err))
	}
	fds = append(fds, fd)
	st.Listener = fd
	if liveHeld != nil {
		live, err := unix.Dup(int(liveHeld.Fd()))
		if err != nil {
			return fail(fmt.Errorf("the folder's lock: %w", err))
		}
		fds = append(fds, live)
		st.Live = &live
	}
	r.pruneHeld()
	for i := 0; i < len(r.held); {
		if term, _ := r.keptOf(r.held[i].token); term == "" {
			r.dropHeld(i)
			continue
		}
		i++
	}
	for _, h := range r.held {
		sc, ok := h.conn.(syscall.Conn)
		if !ok {
			return fail(errors.New("a connection waiting in the relay can't be handed over"))
		}
		fd, err := dupFD(sc)
		if err != nil {
			return fail(fmt.Errorf("a connection waiting in the relay: %w", err))
		}
		fds = append(fds, fd)
		hh := handHeld{FD: fd, Until: h.until, Secret: -1, ForYou: h.forYou}
		if hook, ok := maskHook(h.pre, byToken); ok {
			hh.Hook = &hook
		} else if len(h.pre) > 0 {
			hh.Secret = len(sec.Ahead)
			sec.Ahead = append(sec.Ahead, h.pre)
		}
		st.Held = append(st.Held, hh)
	}
	st.Dropped = r.told.Dropped()
	st.Cut = slices.Clone(r.cut)
	st.Services = slices.Clone(r.services)
	st.Renewed = r.renewed
	st.Since = r.since
	kk := r.heldKeys()
	sec.Keys, sec.CACert, sec.CAKey = kk.Keys, kk.CACert, kk.CAKey
	sec.SignIns, sec.MCP, sec.Carried = kk.SignIns, kk.MCP, kk.Carried
	if r.desk != nil {
		st.Desk = r.desk.hand()
	}
	st.Lid = r.lid.hand()
	for _, kh := range r.told.Hooks() {
		if hook, ok := maskHook(kh.Raw, byToken); ok {
			st.Told = append(st.Told, hook)
		} else {
			st.Dropped++
		}
	}
	if r.log != nil {
		r.log("handing over the relay: %d waiting, %d of %d told, %d dropped", len(st.Held), len(st.Told), len(r.told.Hooks()), st.Dropped)
	}
	r.mu.Unlock()
	state, err := json.Marshal(st)
	if err != nil {
		return fail2(fds, r, err)
	}
	secrets, err := json.Marshal(sec)
	if err != nil {
		return fail2(fds, r, err)
	}
	return remenvserver.Frozen{State: state, Secrets: secrets, FDs: fds, Resume: r.thaw}, nil
}

func lockWithin(mu *sync.Mutex, d time.Duration) bool {
	until := time.Now().Add(d)
	for !mu.TryLock() {
		if time.Now().After(until) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
	return true
}

func fail2(fds []int, r *relay, err error) (remenvserver.Frozen, error) {
	for _, fd := range fds {
		_ = unix.Close(fd)
	}
	r.thaw()
	return remenvserver.Frozen{}, err
}

func (r *relay) thaw() {
	r.mu.Lock()
	r.frozen = false
	r.cond.Broadcast()
	target := r.target
	waiting := r.takeHeld()
	r.mu.Unlock()
	r.deliverAll(waiting, target)
}

func dupFD(c syscall.Conn) (int, error) {
	rc, err := c.SyscallConn()
	if err != nil {
		return -1, err
	}
	fd := -1
	var derr error
	if err := rc.Control(func(u uintptr) { fd, derr = unix.Dup(int(u)) }); err != nil {
		return -1, err
	}
	return fd, derr
}

func resumeRelay(state, secrets []byte, kept map[string][]byte) (*relay, error) {
	var st relayHand
	if err := json.Unmarshal(state, &st); err != nil {
		return nil, fmt.Errorf("the relay the daemon before handed over: %w", err)
	}
	var sec relaySecrets
	if len(secrets) > 0 {
		if err := json.Unmarshal(secrets, &sec); err != nil {
			return nil, fmt.Errorf("the relay the daemon before handed over: %w", err)
		}
	}
	if st.Live != nil {
		takeLive(*st.Live)
	}
	lf := os.NewFile(uintptr(st.Listener), "relay")
	ln, err := net.FileListener(lf)
	_ = lf.Close()
	if err != nil {
		return nil, fmt.Errorf("the relay's listener: %w", err)
	}
	_, byTerm := hookTokens(kept)
	r := startRelay(ln)
	r.holdKeys(helper.KeptKeys{Keys: sec.Keys, CACert: sec.CACert, CAKey: sec.CAKey, SignIns: sec.SignIns, MCP: sec.MCP, Carried: sec.Carried})
	r.mu.Lock()
	defer r.mu.Unlock()
	r.told.Drop(st.Dropped)
	r.handedDesk, r.handedLid = st.Desk, st.Lid
	r.since = st.Since
	r.cut = st.Cut
	r.services = st.Services
	r.renewed = st.Renewed
	for _, hh := range st.Held {
		f := os.NewFile(uintptr(hh.FD), "relay-held")
		c, err := net.FileConn(f)
		_ = f.Close()
		if err != nil {
			continue
		}
		h := &held{conn: c, until: hh.Until, forYou: hh.ForYou}
		switch {
		case hh.Hook != nil:
			raw, ok := hh.Hook.unmask(byTerm)
			if !ok {
				_ = c.Close()
				continue
			}
			h.pre = raw
		case hh.Secret >= 0 && hh.Secret < len(sec.Ahead):
			h.pre = sec.Ahead[hh.Secret]
		}
		h.token = tokenOfRequest(h.pre)
		r.keepHeld(h)
	}
	for _, hook := range st.Told {
		if raw, ok := hook.unmask(byTerm); ok {
			r.told.Keep(tokenOfTold(raw), raw)
		} else {
			r.told.Drop(1)
		}
	}
	return r, nil
}

const (
	Command    = "daemon"
	OldCommand = "helper"
)

func IsCommand(word string) bool { return word == Command || word == OldCommand }

const commandsLine = "commands: " + Command + " " + OldCommand

func withCommand(args []string, word string) []string {
	out := slices.Clone(args)
	if len(out) > 0 && IsCommand(out[0]) {
		out[0] = word
	}
	return out
}

func knowsCommand(out []byte) bool {
	for _, line := range strings.Split(string(out), "\n") {
		if words, ok := strings.CutPrefix(line, "commands: "); ok && slices.Contains(strings.Fields(words), Command) {
			return true
		}
	}
	return false
}

func (o Options) next(own uint64) remenvserver.HelperNext {
	return func(program string) (func(stateFD, secretsFD int) []string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, program, append(withCommand(o.Args, OldCommand), "--revision")...).Output()
		if err != nil {
			return nil, fmt.Errorf("%s didn't say its revision: %w", program, err)
		}
		f := strings.Fields(string(out))
		if len(f) < 2 {
			return nil, fmt.Errorf("%s didn't say its revision", program)
		}
		rev, err1 := strconv.ParseUint(f[0], 10, 64)
		shape, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%s didn't say its revision", program)
		}
		if shape != remenvserver.HandVersion {
			return nil, fmt.Errorf("%s reads another hand-over's shape (%d, this daemon's %d)", program, shape, remenvserver.HandVersion)
		}
		if rev < own {
			return nil, fmt.Errorf("%s is of revision %d, before this daemon's %d", program, rev, own)
		}
		word := OldCommand
		if knowsCommand(out) {
			word = Command
		}
		args := withCommand(o.Args, word)
		return func(stateFD, secretsFD int) []string {
			return append(append([]string{program}, args...), "--handover-state", strconv.Itoa(stateFD), "--handover-secrets", strconv.Itoa(secretsFD))
		}, nil
	}
}

func SayRevision(rev uint64, build string) string {
	return fmt.Sprintf("%d %d %s\n%s\n", rev, remenvserver.HandVersion, build, commandsLine)
}
