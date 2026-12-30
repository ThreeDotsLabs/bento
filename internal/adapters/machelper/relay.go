package machelper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/hookevent"
	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const attachWait = 30 * time.Second

func (r *relay) attachWaitOr() time.Duration {
	if r.attachWait > 0 {
		return r.attachWait
	}
	return attachWait
}

const relayHold = 25 * time.Hour

type relay struct {
	mu          sync.Mutex
	ln          net.Listener
	attachWait  time.Duration
	target      string
	attached    chan struct{}
	kept        func() map[string][]byte
	openedURL   map[string]string
	told        hookevent.Kept
	log         func(format string, args ...any)
	keepSignIn  func(helper.SignIn) error
	readKey     func(context.Context, []byte) (helper.KeptKey, error)
	rereads     map[string]*rereading
	services    []helper.KeptService
	servicesGen int
	termDone    func(id string) <-chan struct{}
	refusedKeys map[string]string
	refusedWake chan struct{}
	keysChange  chan struct{}
	desk        *desk
	held        []*held
	busy        int
	frozen      bool
	draining    bool
	parked      bool
	cond        *sync.Cond
	lid         *lidGuard
	handedDesk  *deskHand
	handedLid   *lidHand
	since       time.Time
	keys        map[string][]helper.KeptKey
	reading     map[net.Conn]bool
	dialFails   int
	endAttach   func()
	ca          *httpsroute.CA
	caPEM       [2][]byte
	serving     map[net.Conn]context.CancelFunc
	signIns     map[string]helper.SignIn
	carried     map[string]helper.CarriedSignIn
	macSignIns  agent.CarriedSignIns
	mcp         map[string]helper.KeptMCP
	mcpp        *mcp.Proxy
	renewMu     sync.Mutex
	attachMu    sync.Mutex
	dial        func(target string) (net.Conn, error)
	clock       func() time.Time
	usage       counter
	replies     map[*reply]bool
	cut         []string
	renewed     helper.RenewedWhileClosed
}

type held struct {
	conn   net.Conn
	pre    []byte
	until  time.Time
	timer  *time.Timer
	token  string
	forYou bool
}

func newRelay() (*relay, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	return startRelay(ln), nil
}

func startRelay(ln net.Listener) *relay {
	r := &relay{ln: ln, attached: make(chan struct{})}
	r.cond = sync.NewCond(&r.mu)
	go r.serve()
	return r
}

func (r *relay) close() { _ = r.ln.Close() }

func (r *relay) wake() {
	if r.cond != nil {
		r.cond.Broadcast()
	}
}

func (r *relay) recovered(what string, then func()) {
	v := recover()
	if v == nil {
		return
	}
	if r.log != nil {
		r.log("bento's relay: %s panicked and ended alone, the rest serves on: %v\n%s", what, v, debug.Stack())
	}
	if then != nil {
		then()
	}
}

func (r *relay) addr() string { return r.ln.Addr().String() }

func (r *relay) serve() {
	defer r.recovered("its accepting", func() { _ = r.ln.Close() })
	var wait time.Duration
	for {
		c, err := r.ln.Accept()
		if err != nil {
			if r.waitThawed() {
				continue
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			wait = min(max(2*wait, 5*time.Millisecond), time.Second)
			time.Sleep(wait)
			continue
		}
		wait = 0
		r.mu.Lock()
		r.busy++
		if r.reading == nil {
			r.reading = map[net.Conn]bool{}
		}
		r.reading[c] = true
		r.mu.Unlock()
		go func() {
			defer r.done()
			defer r.recovered("a connection", func() { _ = c.Close() })
			r.pass(c, nil)
		}()
	}
}

func (r *relay) read(c net.Conn) {
	r.mu.Lock()
	delete(r.reading, c)
	r.wake()
	r.mu.Unlock()
}

func (r *relay) isFrozen() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.frozen
}

func (r *relay) done() {
	r.mu.Lock()
	r.busy--
	r.cond.Broadcast()
	r.mu.Unlock()
}

func (r *relay) waitThawed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.frozen {
		return false
	}
	r.parked = true
	r.cond.Broadcast()
	for r.frozen {
		r.cond.Wait()
	}
	r.parked = false
	if tl, ok := r.ln.(*net.TCPListener); ok {
		_ = tl.SetDeadline(time.Time{})
	}
	return true
}

func (r *relay) pass(conn net.Conn, read []byte) {
	readAgain := bytes.NewReader(read)
	br := bufio.NewReaderSize(io.MultiReader(readAgain, conn), 64<<10)
	var pre []byte
	question := false
	defer r.read(conn)
	if !r.isFrozen() {
		if token, path, ok := modelOf(conn, br); ok {
			if k, has := r.keyFor(token, helper.KeyGateway); has {
				r.serveModel(conn, br, path, k)
				return
			}
		}
		if token, path, ok := responsesOf(conn, br); ok && !r.isFrozen() {
			if k, has := r.keyFor(token, helper.KeyResponses); has {
				r.serveResponses(conn, br, path, k)
				return
			}
		}
		if token, ok := keyAskOf(conn, br); ok && !r.isFrozen() {
			if _, has := r.keyFor(token, helper.KeyAPI, helper.KeyGateway); has {
				answerKeyAsk(conn, br)
				return
			}
		}
		if token, ok := connectOf(conn, br); ok && !r.isFrozen() {
			if k, has := r.keyFor(token, helper.KeyAPI, helper.KeyGateway, helper.KeyResponses, helper.KeyPassive, helper.KeyTunnel); has {
				r.serveConnect(conn, br, k)
				return
			}
		}
	}
	if !r.isAttached() && !r.isFrozen() {
		var mcpHeld []byte
		if token, server, ok := mcpOf(conn, br); ok && !r.isFrozen() {
			if m, has := r.mcpFor(token, server); has {
				raw, answer, tool := mcpCall(br, m)
				if answer && tool != "" && !r.tierHolds(m, tool) {
					answer = false
				}
				if answer {
					r.serveMCP(conn, raw, m)
					return
				}
				if r.desk != nil {
					r.desk.waiting(m.Term, "Approve the call of "+m.Name+" · "+tool)
				}
				mcpHeld = raw
			}
		}
		if mcpHeld != nil {
			h := &held{conn: conn, pre: mcpHeld, until: time.Now().Add(relayHold), token: tokenOfRequest(mcpHeld), forYou: true}
			if target := r.hold(h); target != "" {
				r.deliver(h, target)
			}
			return
		}
		var raw, body []byte
		var token, event string
		var ok, refused bool
		if !r.isFrozen() {
			raw, token, event, body, ok, refused = toldHook(conn, br)
		}
		if refused {
			_ = conn.Close()
			return
		}
		if ok {
			term, kept := r.keptOf(token)
			if term == "" {
				_, _ = conn.Write([]byte(notFound))
				_ = conn.Close()
				return
			}
			answer, hold, told := agent.ClosedAnswer(event, body, kept)
			if event == agent.HookPermissionRequest && answer == nil {
				hold, told = true, false
			}
			if r.desk != nil && term != "" {
				r.desk.heard(term, event, body, hold)
			}
			if !hold {
				if told {
					r.keepTold(token, event, raw)
				}
				reply := "HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"
				if answer != nil {
					reply = fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(answer), answer)
				}
				_, _ = conn.Write([]byte(reply))
				_ = conn.Close()
				return
			}
			pre, question = raw, event == agent.HookPermissionRequest
		}
	}
	ahead, _ := br.Peek(br.Buffered())
	pre = append(pre, ahead...)
	rest, _ := io.ReadAll(readAgain)
	pre = append(pre, rest...)
	h := &held{conn: conn, pre: pre, until: time.Now().Add(relayHold), token: tokenOfRequest(pre), forYou: question}
	if target := r.hold(h); target != "" {
		r.deliver(h, target)
	}
}

func (r *relay) hold(h *held) string {
	r.mu.Lock()
	delete(r.reading, h.conn)
	r.wake()
	if r.target != "" && !r.frozen {
		defer r.mu.Unlock()
		return r.target
	}
	r.keepHeld(h)
	n := len(r.held)
	r.mu.Unlock()
	if r.log != nil {
		r.log("a request waits for bento: %d waiting", n)
	}
	return ""
}

func (r *relay) keepHeld(h *held) {
	r.pruneHeld()
	kept := func(x *held) bool { term, _ := r.keptOf(x.token); return term != "" }
	mine := kept(h)
	same := func(x *held) bool {
		if mine {
			return x.token == h.token
		}
		return !kept(x)
	}
	limit := maxHeldOther
	if mine {
		limit = maxHeldPerAgent
	}
	n := 0
	for _, x := range r.held {
		if same(x) {
			n++
		}
	}
	for i := 0; n >= limit && i < len(r.held); {
		if x := r.held[i]; same(x) {
			r.dropHeld(i)
			n--
			continue
		}
		i++
	}
	r.waitsAgain(h)
	r.held = append(r.held, h)
	h.timer = time.AfterFunc(time.Until(h.until), func() {
		r.mu.Lock()
		i := slices.Index(r.held, h)
		if i >= 0 {
			r.held = slices.Delete(r.held, i, i+1)
		}
		r.mu.Unlock()
		if i >= 0 {
			_ = h.conn.Close()
		}
	})
}

const (
	maxHeldPerAgent = 16
	maxHeldOther    = 8
)

func (r *relay) dropHeld(i int) {
	x := r.held[i]
	if x.timer != nil {
		x.timer.Stop()
	}
	_ = x.conn.Close()
	r.held = slices.Delete(r.held, i, i+1)
}

func (r *relay) pruneHeld() {
	for i := 0; i < len(r.held); {
		if hungUp(r.held[i].conn) {
			r.gaveUp(r.held[i])
			r.dropHeld(i)
			continue
		}
		i++
	}
}

func hungUp(c net.Conn) bool {
	sc, ok := c.(syscall.Conn)
	if !ok {
		return false
	}
	rc, err := sc.SyscallConn()
	if err != nil {
		return true
	}
	gone := false
	_ = rc.Read(func(fd uintptr) bool {
		var b [1]byte
		n, _, err := unix.Recvfrom(int(fd), b[:], unix.MSG_PEEK|unix.MSG_DONTWAIT)
		gone = n == 0 && err == nil || err != nil && err != unix.EAGAIN && err != unix.EINTR
		return true
	})
	return gone
}

func tokenOfRequest(pre []byte) string {
	line, _, _ := bytes.Cut(pre, []byte("\r\n"))
	method, rest, _ := strings.Cut(string(line), " ")
	target, _, _ := strings.Cut(rest, " ")
	if method == http.MethodConnect {
		head, _, ok := bytes.Cut(pre, []byte("\r\n\r\n"))
		if !ok {
			return ""
		}
		req, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(append(head, "\r\n\r\n"...))))
		if err != nil {
			return ""
		}
		if user, pass, ok := proxyAuth(req.Header.Get("Proxy-Authorization")); ok && user == agent.ProxyUser {
			return pass
		}
		return ""
	}
	rest, ok := strings.CutPrefix(target, "/hook/")
	if !ok {
		return ""
	}
	token, _, _ := strings.Cut(rest, "/")
	return token
}

func (r *relay) waitedSeconds(now time.Time) map[string]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out map[string]int64
	for _, h := range r.held {
		if h.forYou {
			continue
		}
		term, _ := r.keptOf(h.token)
		if term == "" {
			continue
		}
		waited := now.Sub(h.until.Add(-relayHold))
		if waited < helper.WaitedAtLeast {
			continue
		}
		if out == nil {
			out = map[string]int64{}
		}
		out[term] = max(out[term], int64(waited/time.Second))
	}
	return out
}

func (r *relay) takeHeld() []*held {
	if r.target == "" || r.frozen {
		return nil
	}
	out := r.held
	r.held = nil
	for _, h := range out {
		h.timer.Stop()
	}
	r.busy += len(out)
	return out
}

func (r *relay) deliver(h *held, target string) {
	app, err := r.dialApp(target)
	if err != nil {
		r.mu.Lock()
		if r.target != target {
			r.mu.Unlock()
			r.pass(h.conn, h.pre)
			return
		}
		r.keepHeld(h)
		r.mu.Unlock()
		r.refusedDial(target)
		return
	}
	r.mu.Lock()
	r.dialFails = 0
	r.mu.Unlock()
	defer app.Close()
	defer h.conn.Close()
	if len(h.pre) > 0 {
		if _, err := app.Write(h.pre); err != nil {
			return
		}
	}
	relaySplice(h.conn, app)
}

const maxDialFails = 5

func (r *relay) refusedDial(target string) {
	r.mu.Lock()
	if r.target != target {
		r.mu.Unlock()
		return
	}
	r.dialFails++
	end := r.dialFails >= maxDialFails && r.endAttach != nil
	if end {
		r.dialFails = 0
		r.endAttach()
	}
	r.mu.Unlock()
	if !end {
		r.retryLater(target)
	}
}

func (r *relay) retryLater(target string) {
	time.AfterFunc(time.Second, func() {
		r.mu.Lock()
		if r.target != target || r.frozen {
			r.mu.Unlock()
			return
		}
		waiting := r.takeHeld()
		r.mu.Unlock()
		told, _ := r.takeTold()
		refused := !r.sendAllTold(target, told)
		r.deliverAll(waiting, target)
		if refused {
			r.refusedDial(target)
		}
	})
}

func (r *relay) sendAllTold(target string, told []hookevent.KeptHook) bool {
	for i, h := range told {
		if !r.sendTold(target, h.Raw) {
			r.giveBackTold(told[i:])
			return false
		}
	}
	return true
}

func (r *relay) isAttached() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.target != ""
}

type peekedConn struct {
	net.Conn
	r io.Reader
}

func (c peekedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

const maxToldBody = 4 << 20

func toldHook(c net.Conn, br *bufio.Reader) (raw []byte, token, event string, body []byte, ok, refused bool) {
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = c.SetReadDeadline(time.Time{}) }()
	line, ok := peekUntil(br, "\r\n", 4096)
	if !ok {
		return nil, "", "", nil, false, false
	}
	line = line[:len(line)-2]
	method, rest, _ := strings.Cut(string(line), " ")
	target, _, _ := strings.Cut(rest, " ")
	parts := strings.Split(strings.TrimPrefix(target, "/"), "/")
	if method != http.MethodPost || len(parts) != 3 || parts[0] != "hook" || !hookevent.Told(parts[2]) && parts[2] != agent.HookPermissionRequest && parts[2] != agent.HookRewake {
		return nil, "", "", nil, false, false
	}
	req, err := http.ReadRequest(br)
	if err != nil {
		refuseHook(c, br, http.StatusBadRequest, "Bento's daemon couldn't read this hook while Bento is closed")
		return nil, "", "", nil, false, true
	}
	if req.ContentLength > maxToldBody {
		refuseHook(c, br, http.StatusRequestEntityTooLarge, hookTooBig)
		return nil, "", "", nil, false, true
	}
	body, err = io.ReadAll(io.LimitReader(req.Body, maxToldBody+1))
	if err != nil {
		refuseHook(c, br, http.StatusBadRequest, "Bento's daemon couldn't read this hook while Bento is closed")
		return nil, "", "", nil, false, true
	}
	if len(body) > maxToldBody {
		refuseHook(c, br, http.StatusRequestEntityTooLarge, hookTooBig)
		return nil, "", "", nil, false, true
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.Close = true
	var out bytes.Buffer
	if err := req.Write(&out); err != nil {
		return nil, "", "", nil, false, false
	}
	return out.Bytes(), parts[1], parts[2], body, true, false
}

func (r *relay) keptOf(token string) (string, agent.Kept) {
	if r.kept == nil || token == "" {
		return "", agent.Kept{}
	}
	for term, b := range r.kept() {
		var k agent.Kept
		if json.Unmarshal(b, &k) == nil && k.Hook == token {
			return term, k
		}
	}
	return "", agent.Kept{}
}

const hookTooBig = "Bento's daemon keeps a hook of 4 MB at most while Bento is closed: this one is bigger, and was refused"

func refuseHook(c net.Conn, br *bufio.Reader, code int, why string) {
	_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: text/plain\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", code, http.StatusText(code), len(why), why)
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _ = io.Copy(io.Discard, io.LimitReader(br, 64<<20))
	_ = c.Close()
}

func (r *relay) keepTold(token, event string, raw []byte) {
	r.mu.Lock()
	target := r.target
	r.mu.Unlock()
	if target != "" && r.sendTold(target, raw) {
		return
	}
	if target != "" {
		defer r.refusedDial(target)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.told.KeepHook(token, event, raw)
}

func tokenOfTold(raw []byte) string {
	rest, ok := bytes.CutPrefix(raw, []byte(hookPrefix))
	if !ok {
		return ""
	}
	token, _, _ := bytes.Cut(rest, []byte("/"))
	return string(token)
}

const notFound = "HTTP/1.1 404 Not Found\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: 19\r\nConnection: close\r\n\r\n404 page not found\n"

func (r *relay) sendTold(target string, raw []byte) bool {
	app, err := r.dialApp(target)
	if err != nil {
		return false
	}
	defer app.Close()
	_ = app.SetDeadline(time.Now().Add(30 * time.Second))
	if _, err := app.Write(raw); err != nil {
		return true
	}
	if resp, err := http.ReadResponse(bufio.NewReader(app), nil); err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	return true
}

func (r *relay) takeTold() ([]hookevent.KeptHook, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.told.Take()
}

func (r *relay) deliverAll(waiting []*held, target string) {
	for _, h := range waiting {
		go func() {
			defer r.done()
			defer r.recovered("a connection's delivery", func() { _ = h.conn.Close() })
			r.deliver(h, target)
		}()
	}
}

func (r *relay) giveBackTold(told []hookevent.KeptHook) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.told.GiveBack(told)
}

func relaySplice(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		defer func() { done <- struct{}{} }()
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}
	go func() {
		defer func() {
			if recover() != nil {
				_ = a.Close()
				_ = b.Close()
			}
		}()
		cp(a, b)
	}()
	cp(b, a)
	<-done
}

func (r *relay) attach(addr string) (detach func(), refused bool) {
	r.mu.Lock()
	r.target = addr
	close(r.attached)
	r.attached = make(chan struct{})
	waiting := r.takeHeld()
	told := slices.Clone(r.told.Hooks())
	dropped := r.told.Dropped()
	r.told.Take()
	r.told.Drop(dropped)
	r.mu.Unlock()
	refused = !r.sendAllTold(addr, told)
	r.deliverAll(waiting, addr)
	return func() {
		r.mu.Lock()
		var again []*held
		if r.target == addr {
			r.target = ""
			again = r.held
			r.held = nil
			for _, h := range again {
				h.timer.Stop()
			}
			r.busy += len(again)
		}
		detached := r.target == ""
		r.mu.Unlock()
		if detached && r.log != nil {
			r.log("bento detached: %d waiting read again with no bento", len(again))
		}
		for _, h := range again {
			go func() {
				defer r.done()
				defer r.recovered("a connection read again", func() { _ = h.conn.Close() })
				r.pass(h.conn, h.pre)
			}()
		}
	}, refused
}

func (r *relay) serveAttach(c net.Conn, br *bufio.Reader, at *remenvv1.AttachRelay) {
	fail := func(msg string) {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: msg}}})
	}
	ap, err := netip.ParseAddrPort(at.GetAppAddress())
	if err != nil || !ap.Addr().IsLoopback() {
		fail("the app's receiver must be on this Mac's loopback")
		return
	}
	r.attachMu.Lock()
	handing := true
	defer func() {
		if handing {
			r.attachMu.Unlock()
		}
	}()
	var kept map[string][]byte
	if r.kept != nil {
		kept = r.kept()
	}
	var openAgent string
	var ended []string
	var firstSaid bool
	if r.desk != nil {
		openAgent, ended, firstSaid = r.desk.attach(true)
		defer func() {
			if handing {
				r.desk.handBack(openAgent, ended, firstSaid)
			}
			r.desk.attach(false)
		}()
	}
	usage, lastSeq := r.usageOpened()
	waited := r.waitedSeconds(r.now())
	cut := r.cutOpened()
	renewed := r.renewedOpened()
	if err := remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Opened{Opened: &remenvv1.Opened{RelayAddress: r.addr(), Kept: kept, OpenAgent: openAgent, Ended: ended, Usage: usage, WaitedSeconds: waited, Cut: cut,
		Renewed: &remenvv1.RenewedWhileClosed{Chatgpt: renewed.ChatGPT, NotKept: renewed.NotKept}, SinceUnix: r.sinceUnix(), FirstQuitSaid: firstSaid, NoTray: r.desk.noTray()}}}); err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(r.attachWaitOr()))
	var took remenvv1.ClientFrame
	if err := remenvapi.ReadFrame(br, &took); err != nil || took.GetRelayKept() == nil {
		if err == nil && took.GetClose() != nil {
			if r.log != nil {
				r.log("a bento read what the helper keeps and took nothing: it stays for the attach that follows")
			}
			return
		}
		r.unfinishedAttach("that it kept what it was handed", err)
		return
	}
	r.tookCut(cut)
	r.tookRenewed(renewed)
	r.takeServicesBack()
	if lastSeq > 0 {
		r.usage.TookHelperUsage(lastSeq)
	}
	handing = false
	r.attachMu.Unlock()
	_ = c.SetReadDeadline(time.Time{})
	told, dropped := r.takeTold()
	sent := r.sendAllTold(ap.String(), told)
	if dropped > 0 && r.log != nil {
		r.log("bento's relay dropped %d hooks over its limits while no bento was attached", dropped)
	}
	r.mu.Lock()
	r.endAttach = func() { _ = c.Close() }
	r.dialFails = 0
	r.mu.Unlock()
	detach, refused := r.attach(ap.String())
	defer detach()
	defer func() {
		r.mu.Lock()
		r.endAttach = nil
		r.mu.Unlock()
	}()
	if !sent || refused {
		r.refusedDial(ap.String())
	}
	live := make(chan struct{})
	defer close(live)
	defer r.lid.left(remenvserver.ConnPID(c))
	var writeMu sync.Mutex
	go func() {
		defer r.recovered("telling an attach's refused keys", func() { _ = c.Close() })
		r.sendRefused(func(f *remenvv1.ServerFrame) error {
			writeMu.Lock()
			defer writeMu.Unlock()
			return remenvapi.WriteFrame(c, f)
		}, live)
	}()
	go func() {
		defer r.recovered("telling an attach's usage", func() { _ = c.Close() })
		r.sendUsage(func(f *remenvv1.ServerFrame) error {
			writeMu.Lock()
			defer writeMu.Unlock()
			return remenvapi.WriteFrame(c, f)
		}, lastSeq, live)
	}()
	for {
		var f remenvv1.ClientFrame
		if err := remenvapi.ReadFrame(br, &f); err != nil {
			return
		}
		if f.GetClose() != nil {
			return
		}
		if kk := f.GetKeptKeys(); kk != nil {
			r.setKeys(kk)
		}
		if ut := f.GetUsageTook(); ut != nil && r.usage != nil {
			r.usage.TookHelperUsage(ut.GetSeq())
		}
		if ks := f.GetKeptServices(); ks != nil {
			var svcs []helper.KeptService
			for _, s := range ks.GetServices() {
				svcs = append(svcs, helper.KeptService{Space: s.GetSpaceId(), Name: s.GetName(), PID: int(s.GetPid()), Stamp: s.GetStamp(), Terms: s.GetTerminalIds()})
			}
			r.holdServices(svcs)
		}
		if ka := f.GetKeptAllowances(); ka != nil && r.usage != nil {
			r.usage.SetHelperAllowances(ka.GetAllowances())
			if r.log != nil {
				r.log("the helper holds the allowances of %d agents", len(ka.GetAllowances()))
			}
		}
		if l := f.GetLidHeld(); l != nil {
			r.lid.told(l.GetHeld(), remenvserver.ConnPID(c))
		}
		if h := f.GetAwakeHandOver(); h != nil {
			if h.GetRestarting() {
				r.lid.handedOver(h.GetLid(), remenvserver.ConnPID(c))
			} else {
				r.lid.tookOver()
			}
		}
		if q := f.GetQuitting(); q != nil && r.desk != nil {
			r.desk.quitting(q.GetFirstQuit())
		}
		if ks := f.GetKeptStates(); ks != nil && r.desk != nil {
			var states []helper.KeptState
			for _, a := range ks.GetAgents() {
				states = append(states, keptStateIn(a))
			}
			r.desk.tell(states)
		}
	}
}

func (r *relay) unfinishedAttach(what string, err error) {
	if r.log == nil {
		return
	}
	if err == nil {
		r.log("an attach ended: the bento never said %s, and spoke as a bento older than this helper does; its kept agents' hooks, questions and tools stay with the helper until a bento of this helper's build or newer starts", what)
		return
	}
	r.log("an attach ended before the bento said %s: %v; what it was handed stays for the next", what, err)
}

func (l Link) AttachRelay(ctx context.Context, appAddr string, adopt func(helper.Opened) error) (helper.Relay, error) {
	c, err := l.dial(ctx)
	if err != nil {
		return helper.Relay{}, err
	}
	opened := remenvapi.Opening(ctx, c)
	fail := func(err error) (helper.Relay, error) {
		_ = c.Close()
		if cerr := opened(); cerr != nil {
			return helper.Relay{}, l.noAnswer(cerr)
		}
		return helper.Relay{}, err
	}
	if _, err := c.Write([]byte(remenvapi.StreamMagic)); err != nil {
		return fail(err)
	}
	if err := remenvapi.WriteFrame(c, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Open{Open: &remenvv1.OpenStream{Target: &remenvv1.OpenStream_Relay{Relay: &remenvv1.AttachRelay{AppAddress: appAddr}}}}}); err != nil {
		return fail(err)
	}
	br := bufio.NewReader(c)
	var f remenvv1.ServerFrame
	if err := remenvapi.ReadFrame(br, &f); err != nil {
		return fail(err)
	}
	if e := f.GetError(); e != nil {
		return fail(errors.New(e.GetMessage()))
	}
	if adopt != nil {
		o := helper.Opened{Kept: f.GetOpened().GetKept(), Cut: f.GetOpened().GetCut()}
		if rn := f.GetOpened().GetRenewed(); rn != nil {
			o.Renewed = helper.RenewedWhileClosed{ChatGPT: rn.GetChatgpt(), NotKept: rn.GetNotKept()}
		}
		for _, u := range f.GetOpened().GetUsage() {
			o.Usage = append(o.Usage, usageOf(u))
		}
		for term, secs := range f.GetOpened().GetWaitedSeconds() {
			if o.Waited == nil {
				o.Waited = map[string]time.Duration{}
			}
			o.Waited[term] = time.Duration(secs) * time.Second
		}
		if err := adopt(o); err != nil {
			_ = remenvapi.WriteFrame(c, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Close{Close: &remenvv1.CloseStream{}}})
			return fail(err)
		}
	}
	if err := remenvapi.WriteFrame(c, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_RelayKept{RelayKept: &remenvv1.RelayKept{}}}); err != nil {
		return fail(err)
	}
	if err := opened(); err != nil {
		return fail(err)
	}
	gone := make(chan struct{})
	usage := make(chan []remenv.UsageReport, 64)
	refused := make(chan helper.KeyRefused, 64)
	crash.Go("machelper: reading the relay's attach", func() {
		defer close(gone)
		for {
			var f remenvv1.ServerFrame
			if err := remenvapi.ReadFrame(br, &f); err != nil {
				_ = c.Close()
				return
			}
			if kr := f.GetKeyRefused(); kr != nil {
				select {
				case refused <- helper.KeyRefused{Term: kr.GetTerminalId(), Kind: kr.GetKind()}:
				default:
				}
			}
			if ku := f.GetUsage(); ku != nil && len(ku.GetReports()) > 0 {
				var batch []remenv.UsageReport
				for _, u := range ku.GetReports() {
					batch = append(batch, usageOf(u))
				}
				select {
				case usage <- batch:
				default:
				}
			}
		}
	})
	var mu sync.Mutex
	write := func(f *remenvv1.ClientFrame) error {
		mu.Lock()
		defer mu.Unlock()
		if err := remenvapi.WriteFrame(c, f); err != nil {
			_ = c.Close()
			return err
		}
		return nil
	}
	pid := 0
	if uc, ok := c.(*net.UnixConn); ok {
		pid, _ = remenvserver.PeerPID(uc)
	}
	return helper.Relay{
		Gone:          gone,
		PID:           pid,
		Build:         l.helperBuild(ctx),
		Addr:          f.GetOpened().GetRelayAddress(),
		OpenAgent:     f.GetOpened().GetOpenAgent(),
		Ended:         f.GetOpened().GetEnded(),
		Since:         sinceOf(f.GetOpened().GetSinceUnix()),
		FirstQuitSaid: f.GetOpened().GetFirstQuitSaid(),
		NoTray:        f.GetOpened().GetNoTray(),
		Quitting: func(first bool) error {
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Quitting{Quitting: &remenvv1.Quitting{FirstQuit: first}}})
		},
		Lid: func(held bool) error {
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_LidHeld{LidHeld: &remenvv1.LidHeld{Held: held}}})
		},
		AwakeHandOver: func(restarting, lid bool) error {
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_AwakeHandOver{AwakeHandOver: &remenvv1.AwakeHandOver{Restarting: restarting, Lid: lid}}})
		},
		Tell: func(states []helper.KeptState) error {
			ks := &remenvv1.KeptStates{}
			for _, st := range states {
				ks.Agents = append(ks.Agents, keptStateOut(st))
			}
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_KeptStates{KeptStates: ks}})
		},
		Keys: func(keys helper.KeptKeys) error {
			kk := &remenvv1.KeptKeys{CaCert: keys.CACert, CaKey: keys.CAKey}
			for _, s := range keys.SignIns {
				kk.SignIns = append(kk.SignIns, keptSignIn(s))
			}
			kk.Mcp = keptMCPs(keys.MCP)
			for _, c := range keys.Carried {
				kk.Carried = append(kk.Carried, &remenvv1.KeptCarriedSignIn{Id: c.ID, Access: c.Access, ExpiresAt: unixOrZero(c.ExpiresAt)})
			}
			for _, k := range keys.Keys {
				pk := keptKeyOut(k)
				kk.Keys = append(kk.Keys, pk)
			}
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_KeptKeys{KeptKeys: kk}})
		},
		Allow: func(as []remenv.Allowance) error {
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_KeptAllowances{KeptAllowances: keptAllowances(as)}})
		},
		Services: func(svcs []helper.KeptService) error {
			ks := &remenvv1.KeptServices{}
			for _, s := range svcs {
				ks.Services = append(ks.Services, &remenvv1.KeptService{SpaceId: s.Space, Name: s.Name, Pid: int64(s.PID), Stamp: s.Stamp, TerminalIds: s.Terms})
			}
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_KeptServices{KeptServices: ks}})
		},
		Usage:   usage,
		Refused: refused,
		TookUsage: func(seq uint64) error {
			return write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_UsageTook{UsageTook: &remenvv1.UsageTook{Seq: seq}}})
		},
		Detach: func() { _ = c.Close() },
	}, nil
}

func (r *relay) dialApp(target string) (net.Conn, error) {
	if r.dial != nil {
		return r.dial(target)
	}
	return net.DialTimeout("tcp", target, 5*time.Second)
}

func (r *relay) now() time.Time {
	if r.clock != nil {
		return r.clock()
	}
	return time.Now()
}

func keptStateOut(st helper.KeptState) *remenvv1.KeptState {
	out := &remenvv1.KeptState{TerminalId: st.Term, AgentId: st.AgentID, Name: st.Name, Place: st.Place, Status: st.Status, Row: st.Row, Notifies: st.Notifies}
	if !st.QuietUntil.IsZero() {
		out.QuietUntilUnix = st.QuietUntil.Unix()
	}
	return out
}

func keptStateIn(a *remenvv1.KeptState) helper.KeptState {
	st := helper.KeptState{Term: a.GetTerminalId(), AgentID: a.GetAgentId(), Name: a.GetName(), Place: a.GetPlace(), Status: a.GetStatus(), Row: a.GetRow(), Notifies: a.GetNotifies()}
	if u := a.GetQuietUntilUnix(); u != 0 {
		st.QuietUntil = time.Unix(u, 0)
	}
	return st
}

func (r *relay) sinceUnix() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.since.IsZero() {
		return 0
	}
	return r.since.Unix()
}

func sinceOf(unix int64) time.Time {
	if unix <= 0 {
		return time.Time{}
	}
	return time.Unix(unix, 0)
}

func keptKeyOut(k helper.KeptKey) *remenvv1.KeptKey {
	pk := &remenvv1.KeptKey{TerminalId: k.Term, Kind: k.Kind, Key: k.Key, Base: k.Base, Opus: k.Opus, Sonnet: k.Sonnet, Haiku: k.Haiku,
		Name: k.Name, NetMode: k.Net.Mode, Except: k.Net.Except, Lan: k.Net.LAN, SignIns: k.Net.SignIns, Model: k.Model, AccountId: k.AccountID, Service: k.Service, Account: k.Account,
		Budgeted: k.Budgeted, UsageAccount: k.UsageAccount, ExpiresAt: unixOrZero(k.ExpiresAt), Source: k.Source, Carries: k.Carries}
	for _, p := range k.Net.Ports {
		pk.Ports = append(pk.Ports, int32(p))
	}
	return pk
}
