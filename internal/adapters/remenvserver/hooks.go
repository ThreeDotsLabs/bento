package remenvserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/hookevent"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

const AgentHooksSocket = "/run/bento/hooks.sock"

const typedWait = 45 * time.Second

func hookWait(event string) time.Duration {
	switch event {
	case hookevent.PermissionRequest:
		return 24 * time.Hour
	case hookevent.Typed:
		return typedWait
	case hookevent.Rewake:
		return rewakeAppWait
	}
	return 3 * time.Second
}

const rewakeAppWait = 20 * time.Second

type hookRequest struct {
	Event string          `json:"event"`
	Body  json.RawMessage `json:"body"`
}

type agentHooks struct {
	mu                sync.Mutex
	next              uint64
	apps              []*hookApp
	waiting           map[uint64]*pendingHook
	attached          chan struct{}
	pending           int
	starter, status   string
	relayed, followed bool
	relay             remenv.AskRelay
	told              *toldKeeper
	over, line        []byte
	ended             bool
}

func toldRaw(event string, body []byte) []byte {
	return append(append([]byte(event), 0), body...)
}

func toldOf(raw []byte) (event string, body []byte) {
	i := slices.Index(raw, 0)
	if i < 0 {
		return "", nil
	}
	return string(raw[:i]), raw[i+1:]
}

type toldKeeper struct {
	mu   sync.Mutex
	kept hookevent.Kept
}

func (s *Server) toldKeeper() *toldKeeper {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.told == nil {
		s.told = &toldKeeper{}
	}
	return s.told
}

func (s *Server) newHub(starter string) *agentHooks {
	return &agentHooks{starter: starter, told: s.toldKeeper()}
}

func (h *agentHooks) keeper() (*toldKeeper, string) {
	if h.told == nil {
		h.told = &toldKeeper{}
	}
	return h.told, fmt.Sprintf("%p", h)
}

func (h *agentHooks) keepTold(event string, body []byte) {
	if !hookevent.Told(event) {
		return
	}
	away := len(h.apps) == 0
	if h.starter != "" {
		away = !slices.ContainsFunc(h.apps, func(a *hookApp) bool { return a.device == h.starter })
	}
	if !away {
		return
	}
	h.keepRaw(toldRaw(event, slices.Clone(body)))
}

func (h *agentHooks) keepRaw(raw []byte) {
	event, _ := toldOf(raw)
	if event == hookevent.StatusLine {
		h.line = raw
		return
	}
	k, me := h.keeper()
	k.mu.Lock()
	kept := k.kept.Keep(me, raw)
	k.mu.Unlock()
	if !kept && hookStatus(event) != "" {
		h.over = raw
	}
}

func (h *agentHooks) keptRaw(take bool) [][]byte {
	k, me := h.keeper()
	k.mu.Lock()
	var kept []hookevent.KeptHook
	if take {
		kept = k.kept.TakeOf(me)
	} else {
		kept = k.kept.Of(me)
	}
	k.mu.Unlock()
	var out [][]byte
	for _, x := range kept {
		out = append(out, x.Raw)
	}
	for _, raw := range [][]byte{h.over, h.line} {
		if raw != nil {
			out = append(out, raw)
		}
	}
	if take {
		h.over, h.line = nil, nil
	}
	return out
}

func (h *agentHooks) handTold() [][]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.keptRaw(false)
}

func (h *agentHooks) forgetTold() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.keptRaw(true)
}

func (h *agentHooks) takeTold(device string) [][]byte {
	if h.starter != "" && device != h.starter {
		return nil
	}
	return h.keptRaw(true)
}

type hookApp struct {
	frames       chan *remenvv1.ServerFrame
	device, name string
}

func (a *hookApp) Ask(asker, name string, x remenv.OwnAsk) {
	a.put(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Ask{Ask: &remenvv1.OwnAskCall{Asker: asker, AskerName: name, Ask: ownAskFrame(x)}}})
}

func (a *hookApp) Answered(id uint64, by, byName string, allow bool) {
	a.put(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_AskAnswered{AskAnswered: &remenvv1.OwnAskAnswered{Id: id, By: by, ByName: byName, Allow: allow}}})
}

func (a *hookApp) Settled(asker string, id uint64, byName string, out remenv.AskOutcome) {
	a.put(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_AskSettled{AskSettled: &remenvv1.OwnAskSettled{Asker: asker, Id: id, ByName: byName, Outcome: remenvv1.AskOutcome(out)}}})
}

func (a *hookApp) put(f *remenvv1.ServerFrame) {
	defer func() { _ = recover() }()
	select {
	case a.frames <- f:
	default:
	}
}

func ownAskFrame(x remenv.OwnAsk) *remenvv1.OwnAsk {
	return &remenvv1.OwnAsk{Id: x.ID, Kind: x.Kind, Server: x.Server, Tool: x.Tool, Object: x.Object, Args: x.Args, Why: x.Why}
}

func ownAskOf(f *remenvv1.OwnAsk) remenv.OwnAsk {
	return remenv.OwnAsk{ID: f.GetId(), Kind: f.GetKind(), Server: f.GetServer(), Tool: f.GetTool(), Object: f.GetObject(), Args: f.GetArgs(), Why: f.GetWhy()}
}

type pendingHook struct {
	outstanding map[*hookApp]bool
	replies     chan hookReply
}

type hookReply struct {
	app  *hookApp
	body []byte
	gone bool
}

const maxPendingHooks = 32

func waitsForApp(event string) bool { return event == hookevent.PermissionRequest }

func (h *agentHooks) waitsForAnApp(event string) bool {
	if event == hookevent.Rewake && h.starter != "" {
		return !slices.ContainsFunc(h.apps, func(a *hookApp) bool { return a.device == h.starter })
	}
	return len(h.apps) == 0 && (waitsForApp(event) || event == hookevent.Rewake)
}

func hookStatus(event string) string { return hookevent.Status(event) }

func (s *Server) hub(id string) *agentHooks {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hooks == nil {
		s.hooks = map[string]*agentHooks{}
	}
	h, ok := s.hooks[id]
	if !ok {
		if s.told == nil {
			s.told = &toldKeeper{}
		}
		h = &agentHooks{told: s.told}
		s.hooks[id] = h
	}
	return h
}

func (s *Server) dropHub(id string) {
	s.mu.Lock()
	h := s.hooks[id]
	if h != nil {
		h.ended = true
	}
	s.mu.Unlock()
	if h == nil {
		return
	}
	h.mu.Lock()
	for _, a := range h.apps {
		close(a.frames)
	}
	h.apps = nil
	keeps := len(h.keptRaw(false)) > 0
	h.mu.Unlock()
	if _, known := s.terminal(id); !keeps || !known {
		s.forgetEndedHub(id)
	}
}

func (s *Server) forgetEndedHub(id string) {
	s.mu.Lock()
	h := s.hooks[id]
	if h == nil || !h.ended {
		s.mu.Unlock()
		return
	}
	delete(s.hooks, id)
	s.mu.Unlock()
	h.forgetTold()
}

type endedTold struct {
	Term   string   `json:"term"`
	Device string   `json:"device"`
	Told   [][]byte `json:"told"`
}

func (s *Server) handEndedTold() []endedTold {
	s.mu.Lock()
	hubs := map[string]*agentHooks{}
	for id, h := range s.hooks {
		if h.ended {
			hubs[id] = h
		}
	}
	s.mu.Unlock()
	var out []endedTold
	for id, h := range hubs {
		if told := h.handTold(); len(told) > 0 {
			h.mu.Lock()
			out = append(out, endedTold{Term: id, Device: h.starter, Told: told})
			h.mu.Unlock()
		}
	}
	return out
}

func (s *Server) takeEndedTold(ended []endedTold) {
	for _, e := range ended {
		if _, ok := s.terminal(e.Term); !ok {
			continue
		}
		h := s.newHub(e.Device)
		h.ended = true
		for _, raw := range e.Told {
			h.keepRaw(raw)
		}
		s.mu.Lock()
		if s.hooks == nil {
			s.hooks = map[string]*agentHooks{}
		}
		if s.hooks[e.Term] == nil {
			s.hooks[e.Term] = h
		}
		s.mu.Unlock()
	}
}

func (h *agentHooks) statusNow() string {
	st, _ := h.stateNow()
	return st
}

func (h *agentHooks) stateNow() (status string, away bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.relayed || h.followed {
		return h.status, false
	}
	if !slices.ContainsFunc(h.apps, func(a *hookApp) bool { return a.device == h.starter }) {
		return "", true
	}
	return h.status, false
}

func (h *agentHooks) relayState(from *hookApp, state string) {
	if state != remenv.AgentWorking && state != remenv.AgentAsking && state != remenv.AgentIdle {
		return
	}
	h.mu.Lock()
	if !h.relayed || h.starter == "" || from.device != h.starter {
		h.mu.Unlock()
		return
	}
	h.status = state
	apps := slices.Clone(h.apps)
	h.mu.Unlock()
	for _, a := range apps {
		if a != from {
			h.send(a, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_State{State: &remenvv1.AgentState{State: state, ByName: from.name}}})
		}
	}
}

const agentStateEvent = "bento-agent-state"

func (s *Server) containerSays(h *agentHooks, body []byte, starterName string) {
	var b struct {
		State string `json:"state"`
	}
	if json.Unmarshal(body, &b) != nil || b.State != remenv.AgentWorking && b.State != remenv.AgentAsking && b.State != remenv.AgentIdle {
		return
	}
	h.mu.Lock()
	if !h.relayed {
		h.mu.Unlock()
		return
	}
	h.status, h.followed = b.State, true
	var tell []*hookApp
	if !slices.ContainsFunc(h.apps, func(a *hookApp) bool { return a.device == h.starter }) {
		tell = slices.Clone(h.apps)
	}
	h.mu.Unlock()
	for _, a := range tell {
		h.send(a, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_State{State: &remenvv1.AgentState{State: b.State, ByName: starterName}}})
	}
}

func (h *agentHooks) call(event string, body []byte) []byte {
	h.mu.Lock()
	if h.pending >= maxPendingHooks {
		h.mu.Unlock()
		return nil
	}
	h.pending++
	defer func() {
		h.mu.Lock()
		h.pending--
		h.mu.Unlock()
	}()
	if st := hookStatus(event); st != "" {
		h.status = st
	}
	h.keepTold(event, body)
	deadline := time.Now().Add(hookWait(event))
	h.mu.Unlock()
	for {
		answer, again := h.ask(event, body, deadline)
		if !again {
			return answer
		}
	}
}

func (h *agentHooks) ask(event string, body []byte, deadline time.Time) (_ []byte, again bool) {
	h.mu.Lock()
	for h.waitsForAnApp(event) {
		if h.attached == nil {
			h.attached = make(chan struct{})
		}
		attached := h.attached
		h.mu.Unlock()
		select {
		case <-attached:
		case <-time.After(time.Until(deadline)):
			return nil, false
		}
		h.mu.Lock()
	}
	if len(h.apps) == 0 {
		h.mu.Unlock()
		return nil, false
	}
	h.next++
	id := h.next
	apps := slices.Clone(h.apps)
	p := &pendingHook{outstanding: map[*hookApp]bool{}, replies: make(chan hookReply, len(apps))}
	for _, a := range apps {
		p.outstanding[a] = true
	}
	if h.waiting == nil {
		h.waiting = map[uint64]*pendingHook{}
	}
	h.waiting[id] = p
	starter := h.starter
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.waiting, id)
		h.mu.Unlock()
	}()
	starterThere := false
	for _, a := range apps {
		if !h.send(a, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Hook{Hook: &remenvv1.HookCall{Id: id, Event: event, Body: body}}}) {
			h.reply(a, id, nil, true)
			continue
		}
		starterThere = starterThere || starter != "" && a.device == starter
	}
	question := event == "PermissionRequest"
	timeout := time.After(time.Until(deadline))
	var first []byte
	got, left := false, 0
	for range apps {
		select {
		case r := <-p.replies:
			switch {
			case r.gone:
				h.mu.Lock()
				if !slices.Contains(h.apps, r.app) {
					left++
				}
				h.mu.Unlock()
			case question && len(r.body) > 0:
				for _, a := range apps {
					if a != r.app {
						h.send(a, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Settled{Settled: &remenvv1.HookSettled{Id: id, By: r.app.name, Body: r.body}}})
					}
				}
				return r.body, false
			case question:
			case !starterThere || r.app.device == starter:
				return r.body, false
			case !got:
				first, got = r.body, true
			}
		case <-timeout:
			return first, false
		}
	}
	return first, question && left == len(apps) && time.Now().Before(deadline)
}

func (h *agentHooks) send(a *hookApp, f *remenvv1.ServerFrame) (sent bool) {
	defer func() {
		if recover() != nil {
			sent = false
		}
	}()
	select {
	case a.frames <- f:
		return true
	default:
		return false
	}
}

func (h *agentHooks) reply(a *hookApp, id uint64, body []byte, gone bool) {
	h.mu.Lock()
	p := h.waiting[id]
	if p == nil || !p.outstanding[a] {
		h.mu.Unlock()
		return
	}
	delete(p.outstanding, a)
	h.mu.Unlock()
	p.replies <- hookReply{app: a, body: body, gone: gone}
}

func (h *agentHooks) answer(a *hookApp, id uint64, body []byte) { h.reply(a, id, body, false) }

func (h *agentHooks) attach(device, name string) *hookApp {
	h.mu.Lock()
	told := h.takeTold(device)
	a := &hookApp{frames: make(chan *remenvv1.ServerFrame, 64+len(told)), device: device, name: name}
	for _, raw := range told {
		event, body := toldOf(raw)
		h.next++
		a.frames <- &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Hook{Hook: &remenvv1.HookCall{Id: h.next, Event: event, Body: body}}}
	}
	var before []*hookApp
	if device != "" {
		h.apps = slices.DeleteFunc(h.apps, func(o *hookApp) bool {
			if o.device == device {
				before = append(before, o)
				return true
			}
			return false
		})
	}
	h.apps = append(h.apps, a)
	if h.attached != nil {
		close(h.attached)
		h.attached = nil
	}
	h.mu.Unlock()
	for _, o := range before {
		h.leave(o)
	}
	h.relay.Attach(device, name, a)
	return a
}

func (h *agentHooks) detach(a *hookApp) {
	h.mu.Lock()
	n := len(h.apps)
	h.apps = slices.DeleteFunc(h.apps, func(o *hookApp) bool { return o == a })
	left := len(h.apps) != n
	h.mu.Unlock()
	if left {
		h.relay.Detach(a.device, a)
		h.leave(a)
	}
}

func (h *agentHooks) leave(a *hookApp) {
	h.mu.Lock()
	var ids []uint64
	for id, p := range h.waiting {
		if p.outstanding[a] {
			ids = append(ids, id)
		}
	}
	h.mu.Unlock()
	for _, id := range ids {
		h.reply(a, id, nil, true)
	}
	h.mu.Lock()
	close(a.frames)
	h.mu.Unlock()
}

func (s *Server) hooksSocket(uid uint32, h *agentHooks) (string, func(), error) {
	ln, p, remove, err := s.agentSocket("hooks", "h.sock", uid)
	if err != nil {
		return "", nil, err
	}
	go s.acceptHooks(ln, uid, h)
	return p, remove, nil
}

func (s *Server) acceptHooks(ln net.Listener, uid uint32, h *agentHooks) {
	defer s.recovered("an agent's hooks socket", func() { _ = ln.Close() })
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go s.serveHook(c, uid, h)
	}
}

func (s *Server) serveHook(c net.Conn, uid uint32, h *agentHooks) {
	defer s.recovered("an agent's hook", func() { _ = c.Close() })
	defer c.Close()
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return
	}
	if peer, err := PeerUID(uc); err != nil || uint32(peer) != uid {
		return
	}
	var req hookRequest
	if err := json.NewDecoder(io.LimitReader(c, 4<<20)).Decode(&req); err != nil {
		return
	}
	if req.Event == agentStateEvent {
		h.mu.Lock()
		starter := h.starter
		h.mu.Unlock()
		s.mu.Lock()
		name := s.deviceNames[starter]
		s.mu.Unlock()
		s.containerSays(h, req.Body, name)
		return
	}
	if !remenv.AgentHook(req.Event) {
		return
	}
	_, _ = c.Write(h.call(req.Event, req.Body))
}

func (s *Server) serveHooks(c net.Conn, br *bufio.Reader, attach *remenvv1.AttachHooks) {
	id := attach.GetTerminalId()
	if _, ok := s.terminal(id); !ok {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: "no such agent"}}})
		return
	}
	dev, name, err := deviceOf(attach.GetDevice())
	if err != nil {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: err.Error()}}})
		return
	}
	s.mu.Lock()
	if known := s.deviceNames[dev]; known != "" {
		name = known
	}
	s.mu.Unlock()
	h := s.hub(id)
	app := h.attach(dev, name)
	defer h.detach(app)
	var wmu sync.Mutex
	write := func(f *remenvv1.ServerFrame) error {
		wmu.Lock()
		defer wmu.Unlock()
		return remenvapi.WriteFrame(c, f)
	}
	if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Opened{Opened: &remenvv1.Opened{TerminalId: id}}}); err != nil {
		return
	}
	go func() {
		defer s.recovered("an app's hook replies", func() { _ = c.Close() })
		defer c.Close()
		defer h.detach(app)
		for {
			var f remenvv1.ClientFrame
			if err := remenvapi.ReadFrame(br, &f); err != nil {
				return
			}
			switch k := f.Kind.(type) {
			case *remenvv1.ClientFrame_HookReply:
				h.answer(app, k.HookReply.GetId(), k.HookReply.GetBody())
			case *remenvv1.ClientFrame_AskPost:
				h.relay.Post(app.device, ownAskOf(k.AskPost))
			case *remenvv1.ClientFrame_AskEnd:
				h.relay.End(app.device, k.AskEnd.GetId(), remenv.AskOutcome(k.AskEnd.GetOutcome()))
			case *remenvv1.ClientFrame_AsksOpen:
				h.relay.Open(app.device, k.AsksOpen.GetIds())
			case *remenvv1.ClientFrame_AskAnswer:
				h.relay.Answer(app.device, k.AskAnswer.GetAsker(), k.AskAnswer.GetId(), k.AskAnswer.GetAllow())
			case *remenvv1.ClientFrame_State:
				h.relayState(app, k.State.GetState())
			case *remenvv1.ClientFrame_Close:
				return
			}
		}
	}()
	for f := range app.frames {
		if err := write(f); err != nil {
			return
		}
	}
}

func AgentHook(event string, in io.Reader, out io.Writer) error {
	err := sendHook(AgentHooksSocket, event, in, out)
	if errors.Is(err, errNoHub) {
		return nil
	}
	return err
}

func StatusLine(l statusline.Line, in io.Reader, out io.Writer) {
	home, _ := os.UserHomeDir()
	statusline.Run{
		Line: l, Home: home, Shell: spawn.Shell("/bin/sh", os.Environ()), Stat: os.Stat, LookPath: exec.LookPath,
		Report: func(body []byte, out io.Writer) {
			_ = AgentHook("statusline", bytes.NewReader(body), out)
		},
	}.Do(in, out)
}

func sendHook(sock, event string, in io.Reader, out io.Writer) error {
	body, err := io.ReadAll(io.LimitReader(in, 4<<20))
	if err != nil {
		return err
	}
	answer, err := askAppAt(sock, event, body)
	_, _ = out.Write(answer)
	return err
}

func AskTyped(req agent.TypedRequest, _ time.Duration) (agent.TypedLaunch, error) {
	var l agent.TypedLaunch
	req.Files = typedFilesOf(os.Environ(), func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
	body, err := json.Marshal(req)
	if err != nil {
		return l, err
	}
	answer, err := AskApp(hookevent.Typed, body)
	switch {
	case errors.Is(err, errNoHub):
		return l, errNoHub
	case err != nil:
		return l, err
	case len(bytes.TrimSpace(answer)) == 0:
		return l, errors.New("bento didn't answer")
	}
	if err := json.Unmarshal(answer, &l); err != nil {
		return l, fmt.Errorf("bento's answer doesn't read: %w", err)
	}
	return l, nil
}

func typedFilesOf(environ []string, exists func(string) bool) []string {
	var out []string
	for _, f := range []string{remenv.AgentStartSettings, remenv.AgentStartMCP, remenv.AgentStartOpencode} {
		if exists(f) {
			out = append(out, f)
		}
	}
	for _, kv := range environ {
		if name, ok := strings.CutPrefix(kv, codexProfileVar+"="); ok {
			if p := remenv.AgentCodexProfile(name); p != "" && exists(p) {
				out = append(out, p)
			}
		}
	}
	return out
}

var errNoHub = errors.New("bento's server doesn't answer this container")

func AskApp(event string, body []byte) ([]byte, error) {
	return askAppAt(AgentHooksSocket, event, body)
}

func askAppAt(sock, event string, body []byte) ([]byte, error) {
	if !json.Valid(body) {
		body = []byte("null")
	}
	c, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoHub, err)
	}
	defer c.Close()
	if err := json.NewEncoder(c).Encode(hookRequest{Event: event, Body: body}); err != nil {
		return nil, fmt.Errorf("%w: %w", errNoHub, err)
	}
	if uc, ok := c.(*net.UnixConn); ok {
		_ = halfClose(uc)
	}
	_ = c.SetReadDeadline(time.Now().Add(hookWait(event) + time.Minute))
	answer, err := io.ReadAll(io.LimitReader(c, 4<<20))
	if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		return answer, fmt.Errorf("reading the hook's answer: %w", err)
	}
	return answer, nil
}

func halfClose(c *net.UnixConn) error {
	err := c.CloseWrite()
	if errors.Is(err, syscall.ENOTCONN) {
		return nil
	}
	return err
}
