package remenvserver

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const maxUsageReports = 20000

const maxUsageTotals = 4096

const maxReportTokens = remenv.MaxReportTokens

const maxReportLimits = remenv.MaxReportLimits

var usagePingEvery = 10 * time.Second

var usageHoldWaitFor = core.HoldWaitFor

var holdSayAgain = time.Minute

type usageBook struct {
	mu       sync.Mutex
	by       map[string]*deviceUsage
	watchers map[string]map[chan struct{}]bool
	allow    map[string]*allowance
	under    map[string]int
	last     map[string]float64
	room     map[string]chan struct{}
}

const minReserve = 1000

func (u *usageBook) reserveOf(term string) float64 {
	return max(u.last[term], minReserve)
}

func (u *usageBook) roomOf(term string) chan struct{} {
	if u.room == nil {
		u.room = map[string]chan struct{}{}
	}
	c := u.room[term]
	if c == nil {
		c = make(chan struct{})
		u.room[term] = c
	}
	return c
}

func (u *usageBook) wakeRoom(term string) {
	if c := u.room[term]; c != nil {
		close(c)
		delete(u.room, term)
	}
}

func (u *usageBook) admit(term string) (wait <-chan struct{}, reserved bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.allow[term]
	switch {
	case a == nil || a.limitless:
		return nil, false
	case a.held:
		return a.open, false
	case u.under[term] > 0 && float64(u.under[term])*u.reserveOf(term) >= a.left:
		return u.roomOf(term), false
	}
	if u.under == nil {
		u.under = map[string]int{}
	}
	u.under[term]++
	return nil, true
}

func (u *usageBook) end(term string, weight float64, reserved bool) {
	u.mu.Lock()
	if reserved && u.under[term] > 0 {
		u.under[term]--
	}
	if weight > 0 {
		if u.last == nil {
			u.last = map[string]float64{}
		}
		u.last[term] = weight
	}
	u.spendLocked(term, weight)
	u.wakeRoom(term)
	u.mu.Unlock()
}

type deviceUsage struct {
	seq     uint64
	reports []*remenvv1.UsageReport
	totals  []*remenvv1.UsageReport
	sent    uint64
	lost    uint64
}

func sameTotal(t, r *remenvv1.UsageReport) bool {
	return t.GetTerminalId() == r.GetTerminalId() && t.GetAccount() == r.GetAccount() && t.GetModel() == r.GetModel() &&
		t.GetAt().AsTime().UTC().Truncate(24*time.Hour).Equal(r.GetAt().AsTime().UTC().Truncate(24*time.Hour))
}

func (d *deviceUsage) fold(r *remenvv1.UsageReport) {
	if r.GetHold() != remenvv1.HoldWord_HOLD_WORD_UNSPECIFIED {
		return
	}
	if r.GetSeq() <= d.sent {
		d.lost++
		return
	}
	for _, t := range d.totals {
		if t.GetSeq() > d.sent && sameTotal(t, r) && t.GetAnswers() < remenv.MaxTotalAnswers {
			t.Answers++
			if r.GetFailed() {
				t.FailedAnswers++
			}
			t.Input += r.GetInput()
			t.Output += r.GetOutput()
			t.CacheRead += r.GetCacheRead()
			t.CacheWrite += r.GetCacheWrite()
			t.Cost += r.GetCost()
			return
		}
	}
	if len(d.totals) >= maxUsageTotals {
		d.lost++
		return
	}
	d.seq++
	t := &remenvv1.UsageReport{Seq: d.seq, TerminalId: r.GetTerminalId(), Account: r.GetAccount(), Model: r.GetModel(), At: r.GetAt(),
		Answers: 1, Input: r.GetInput(), Output: r.GetOutput(), CacheRead: r.GetCacheRead(), CacheWrite: r.GetCacheWrite(), Cost: r.GetCost()}
	if r.GetFailed() {
		t.FailedAnswers = 1
	}
	d.totals = append(d.totals, t)
}

type allowance struct {
	held      bool
	sentence  string
	limitless bool
	left      float64
	atLimit   string
	ended     string
	open      chan struct{}
	over      bool
	gaveUp    bool
}

func checkReport(r *remenvv1.UsageReport) bool {
	hr := remenv.UsageReport{Model: r.GetModel(), Input: r.GetInput(), Output: r.GetOutput(), CacheRead: r.GetCacheRead(), CacheWrite: r.GetCacheWrite(),
		Cost: r.GetCost(), Answers: r.GetAnswers(), FailedAnswers: r.GetFailedAnswers()}
	for _, l := range r.GetLimits() {
		hr.Limits = append(hr.Limits, remenv.RemEnvLimit{Kind: l.GetKind(), Scope: l.GetScope(), Percent: l.GetPercent()})
	}
	return remenv.CheckUsageReport(hr) == nil
}

func (u *usageBook) record(device string, r *remenvv1.UsageReport) {
	if device == "" || r.GetAnswers() > 0 || !checkReport(r) {
		return
	}
	u.keep(device, r)
}

func (u *usageBook) sayHold(device, term string, word remenvv1.HoldWord, at time.Time) {
	if device == "" {
		return
	}
	u.keep(device, &remenvv1.UsageReport{TerminalId: term, At: timestamppb.New(at), Hold: word})
}

func (u *usageBook) keep(device string, r *remenvv1.UsageReport) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.by == nil {
		u.by = map[string]*deviceUsage{}
	}
	d := u.by[device]
	if d == nil {
		d = &deviceUsage{}
		u.by[device] = d
	}
	d.seq++
	r.Seq = d.seq
	d.reports = append(d.reports, r)
	if over := len(d.reports) - maxUsageReports; over > 0 {
		for _, old := range d.reports[:over] {
			d.fold(old)
		}
		d.reports = append([]*remenvv1.UsageReport(nil), d.reports[over:]...)
	}
	for c := range u.watchers[device] {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (u *usageBook) after(device string, seq uint64, totals bool) []*remenvv1.UsageReport {
	u.mu.Lock()
	defer u.mu.Unlock()
	d := u.by[device]
	if d == nil {
		return nil
	}
	if !totals {
		for _, t := range d.totals {
			d.lost += uint64(t.GetAnswers())
		}
		d.totals = nil
	}
	var out []*remenvv1.UsageReport
	for _, r := range d.totals {
		if r.GetSeq() > seq {
			out = append(out, r)
		}
	}
	for _, r := range d.reports {
		if r.GetSeq() > seq {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b *remenvv1.UsageReport) int { return cmp.Compare(a.GetSeq(), b.GetSeq()) })
	if len(out) > 0 {
		d.sent = max(d.sent, out[len(out)-1].GetSeq())
	}
	if len(out) > 0 && d.lost > 0 {
		first := proto.Clone(out[0]).(*remenvv1.UsageReport)
		first.Lost = d.lost
		out[0] = first
	}
	return out
}

func (u *usageBook) take(device string, seq uint64) (waiting, lost uint64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	d := u.by[device]
	if d == nil {
		return 0, 0
	}
	keep := d.reports[:0]
	for _, r := range d.reports {
		if r.GetSeq() > seq {
			keep = append(keep, r)
		}
	}
	d.reports = keep
	d.totals = slices.DeleteFunc(d.totals, func(t *remenvv1.UsageReport) bool { return t.GetSeq() <= seq })
	lost = d.lost
	d.lost = 0
	return uint64(len(keep) + len(d.totals)), lost
}

func (u *usageBook) watchFrom(device string, seq uint64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if d := u.by[device]; d != nil {
		d.sent = seq
	}
}

func (u *usageBook) forget(device string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.by, device)
	for c := range u.watchers[device] {
		close(c)
	}
	delete(u.watchers, device)
}

func (u *usageBook) watch(device string) (<-chan struct{}, func()) {
	c := make(chan struct{}, 1)
	u.mu.Lock()
	if u.watchers == nil {
		u.watchers = map[string]map[chan struct{}]bool{}
	}
	if u.watchers[device] == nil {
		u.watchers[device] = map[chan struct{}]bool{}
	}
	u.watchers[device][c] = true
	u.mu.Unlock()
	return c, func() {
		u.mu.Lock()
		if u.watchers[device][c] {
			delete(u.watchers[device], c)
		}
		u.mu.Unlock()
	}
}

func (u *usageBook) setAllowance(term string, a allowance) allowance {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.allow == nil {
		u.allow = map[string]*allowance{}
	}
	old := u.allow[term]
	a.open = make(chan struct{})
	if a.held || !a.limitless && a.left <= 0 {
		if !a.held {
			a.held = true
			if a.sentence == "" {
				a.sentence = a.atLimit
			}
			if a.ended == "" {
				a.ended = core.HeldEndSentence(a.sentence)
			}
		}
		if old != nil && old.held {
			a.open, a.over, a.gaveUp = old.open, old.over, old.gaveUp
		}
	} else {
		if old != nil && old.held {
			close(old.open)
		}
	}
	u.allow[term] = &a
	u.wakeRoom(term)
	return a
}

func (u *usageBook) spendLocked(term string, weight float64) {
	a := u.allow[term]
	if a == nil || a.limitless || a.held {
		return
	}
	a.left -= weight
	if a.left <= 0 {
		a.held, a.sentence, a.ended = true, a.atLimit, core.HeldEndSentence(a.atLimit)
	}
}

type heldGate struct {
	sentence, ended string
	open            <-chan struct{}
	over, gaveUp    bool
}

func (u *usageBook) held(term string) (heldGate, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.allow[term]
	if a == nil || !a.held {
		return heldGate{}, false
	}
	return heldGate{sentence: a.sentence, ended: a.ended, open: a.open, over: a.over, gaveUp: a.gaveUp}, true
}

func (u *usageBook) markHold(term string, open <-chan struct{}, over, gaveUp bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a := u.allow[term]; a != nil && a.held && a.open == open {
		a.over = a.over || over
		a.gaveUp = a.gaveUp || gaveUp
	}
}

func (u *usageBook) gate(term string) (string, <-chan struct{}) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.allow[term]
	if a == nil || !a.held {
		return "", nil
	}
	return a.sentence, a.open
}

func (u *usageBook) dropTerminal(term string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a := u.allow[term]; a != nil && a.held {
		close(a.open)
	}
	delete(u.allow, term)
	u.wakeRoom(term)
	delete(u.under, term)
	delete(u.last, term)
}

type modelOwner struct {
	mu   sync.Mutex
	term string
}

func (o *modelOwner) set(term string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.term = term
	o.mu.Unlock()
}

func (o *modelOwner) get() string {
	if o == nil {
		return ""
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.term
}

func (s *Server) countedAnswers(device string, owner *modelOwner, account string, p intercept.Provider, answerPath func(*http.Request) bool, inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		term := owner.get()
		if !answerPath(r) || term == "" {
			inner.ServeHTTP(w, r)
			return
		}
		pinged, reserved, ok := s.usage.wait(r.Context(), device, term, w, r)
		if !ok {
			return
		}
		tap := intercept.Start(p, intercept.Request{Method: r.Method, Path: r.URL.Path, Header: r.Header})
		var once sync.Once
		var tw *tapWriter
		counted := func(err error) {
			once.Do(func() {
				rep := tap.End(err)
				u := &remenvv1.UsageReport{TerminalId: term, Account: account, Model: rep.Model,
					Input: rep.Usage.Input, Output: rep.Usage.Output, CacheRead: rep.Usage.CacheRead, CacheWrite: rep.Usage.CacheWrite, Cost: rep.Usage.Cost,
					Failed: !rep.Trouble.None() && err == nil, Unread: err == nil && rep.Trouble.None() && rep.Complete && rep.Usage.IsZero(),
					At: timestamppb.Now(), Refused: err == nil && rep.Trouble.Kind == core.TroubleKey}
				if err == nil && rep.Complete {
					u.Org = tw.Header().Get("anthropic-organization-id")
				}
				for _, l := range rep.Limits {
					u.Limits = append(u.Limits, &remenvv1.UsageLimitRead{Kind: l.Kind, Scope: l.Scope, Percent: l.Percent, ResetsAt: timestamppb.New(l.ResetsAt)})
				}
				s.usage.record(device, u)
				s.usage.end(term, core.TokenWeight(rep.Model, core.Tokens{Input: rep.Usage.Input, Output: rep.Usage.Output, CacheRead: rep.Usage.CacheRead, CacheWrite: rep.Usage.CacheWrite}), reserved)
			})
		}
		tw = &tapWriter{ResponseWriter: w, tap: tap, headed: pinged, left: -1, whole: func() { counted(nil) }}
		inner.ServeHTTP(tw, r)
		tw.finish()
		var err error
		if r.Context().Err() != nil {
			err = intercept.ErrAgentLeft
		}
		counted(err)
	})
}

func (u *usageBook) wait(ctx context.Context, device, term string, w http.ResponseWriter, r *http.Request) (pinged, reserved, ok bool) {
	var t *time.Ticker
	var flush *http.ResponseController
	responses := strings.Contains(r.URL.Path, "/responses")
	ping := []byte("event: ping\ndata: {\"type\": \"ping\"}\n\n")
	if responses {
		ping = []byte(": ping\n\n")
	}
	var waitsOn <-chan struct{}
	var since, said time.Time
	broke := func(over bool) {
		u.markHold(term, waitsOn, over, responses)
		u.sayHold(device, term, remenvv1.HoldWord_HOLD_WORD_BROKE, time.Now())
	}
	for {
		open, reserved := u.admit(term)
		if open == nil {
			return pinged, reserved, true
		}
		g, held := u.held(term)
		if held && g.open != waitsOn {
			if !pinged && (g.over || responses && g.gaveUp || !streams(r)) {
				sentence := g.sentence
				if g.over && g.ended != "" {
					sentence = g.ended
				}
				refuseHeld(w, responses, sentence)
				u.sayHold(device, term, remenvv1.HoldWord_HOLD_WORD_REFUSED, time.Now())
				return false, false, false
			}
			waitsOn, since, said = g.open, time.Now(), time.Now()
			u.sayHold(device, term, remenvv1.HoldWord_HOLD_WORD_WAITS, since)
		}
		if !pinged {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			flush = http.NewResponseController(w)
			t = time.NewTicker(usagePingEvery)
			defer t.Stop()
			pinged = true
		}
	waiting:
		for {
			select {
			case <-ctx.Done():
				if held {
					broke(false)
				}
				return true, false, false
			case <-open:
				break waiting
			case <-t.C:
				if _, err := w.Write(ping); err != nil {
					if held {
						broke(false)
					}
					return true, false, false
				}
				_ = flush.Flush()
				if !held {
					continue
				}
				now := time.Now()
				if g, ok := u.held(term); ok && g.open == waitsOn && g.ended != "" && now.Sub(since) >= usageHoldWaitFor {
					kind := "rate_limit_error"
					if responses {
						kind = "permission_error"
					}
					modelroute.StreamError(w, nil, kind, g.ended)
					broke(true)
					return true, false, false
				}
				if now.Sub(said) >= holdSayAgain {
					said = now
					u.sayHold(device, term, remenvv1.HoldWord_HOLD_WORD_WAITS, since)
				}
			}
		}
	}
}

const holdRetryAfter = "3600"

func refuseHeld(w http.ResponseWriter, responses bool, sentence string) {
	if responses {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write(modelroute.ResponsesRefusal("permission_error", sentence))
		return
	}
	w.Header().Set("Retry-After", holdRetryAfter)
	modelroute.Refuse(w, http.StatusTooManyRequests, "rate_limit_error", sentence)
}

const maxHeldBody = 256 << 20

func streams(r *http.Request) bool {
	if r.Body == nil {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxHeldBody))
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return true
	}
	var req struct {
		Stream *bool `json:"stream"`
	}
	if json.Unmarshal(body, &req) != nil {
		return true
	}
	return req.Stream != nil && *req.Stream
}

type tapWriter struct {
	http.ResponseWriter
	tap       *intercept.Tap
	headed    bool
	wrote     bool
	tapHeader http.Header
	left      int64
	whole     func()
	refused   *bytes.Buffer
	code      int
}

const maxRefusedBody = 64 << 10

func (t *tapWriter) WriteHeader(code int) {
	if t.wrote {
		return
	}
	t.wrote = true
	h := t.Header()
	t.tap.Head(code, h)
	if n, err := strconv.ParseInt(h.Get("Content-Length"), 10, 64); err == nil && n >= 0 {
		t.left = n
		if n == 0 {
			t.passedWhole()
		}
	}
	if !t.headed {
		t.ResponseWriter.WriteHeader(code)
		return
	}
	if code >= http.StatusBadRequest {
		t.refused, t.code = &bytes.Buffer{}, code
	}
}

func (t *tapWriter) finish() {
	if t.refused == nil {
		return
	}
	modelroute.StreamError(t.ResponseWriter, t.refused.Bytes(), "api_error", fmt.Sprintf("bento: the model's answer was %d %s", t.code, http.StatusText(t.code)))
	t.refused = nil
}

func (t *tapWriter) passedWhole() {
	t.left = -1
	if t.whole != nil {
		t.whole()
	}
}

func (t *tapWriter) Header() http.Header {
	if t.headed {
		if t.tapHeader == nil {
			t.tapHeader = http.Header{}
		}
		return t.tapHeader
	}
	return t.ResponseWriter.Header()
}

func (t *tapWriter) Write(p []byte) (int, error) {
	if !t.wrote {
		t.WriteHeader(http.StatusOK)
	}
	t.tap.Body(p)
	if t.left >= 0 {
		if t.left -= int64(len(p)); t.left <= 0 {
			t.passedWhole()
		}
	}
	if t.refused != nil {
		if room := maxRefusedBody - t.refused.Len(); room > 0 {
			t.refused.Write(p[:min(len(p), room)])
		}
		return len(p), nil
	}
	return t.ResponseWriter.Write(p)
}

func (t *tapWriter) Flush() {
	if f, ok := t.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (t *tapWriter) Unwrap() http.ResponseWriter { return t.ResponseWriter }

func (x accountsService) WatchUsage(r *remenvv1.UsageFrom, out remenvv1.Accounts_WatchUsageServer) error {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return err
	}
	if err := x.s.refuseTakenBack(dev); err != nil {
		return err
	}
	c, stop := x.s.usage.watch(dev)
	defer stop()
	sent := r.GetAfter()
	x.s.usage.watchFrom(dev, sent)
	for {
		for _, rep := range x.s.usage.after(dev, sent, r.GetTotals()) {
			if err := out.Send(rep); err != nil {
				return err
			}
			sent = rep.GetSeq()
		}
		select {
		case <-out.Context().Done():
			return nil
		case _, open := <-c:
			if !open {
				return x.s.refuseTakenBack(dev)
			}
		}
	}
}

func (x accountsService) TakeUsage(_ context.Context, r *remenvv1.UsageFrom) (*remenvv1.UsageTaken, error) {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	if err := x.s.refuseTakenBack(dev); err != nil {
		return nil, err
	}
	waiting, lost := x.s.usage.take(dev, r.GetAfter())
	return &remenvv1.UsageTaken{Waiting: waiting, Lost: lost}, nil
}

func (x accountsService) SetAllowance(_ context.Context, r *remenvv1.Allowance) (*remenvv1.AllowanceSet, error) {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return nil, err
	}
	if err := x.s.refuseTakenBack(dev); err != nil {
		return nil, err
	}
	c, ok := x.s.containerOf(r.GetTerminalId())
	if !ok || c.device != dev {
		return nil, status.Error(codes.NotFound, "no agent of this Mac's in that terminal")
	}
	if math.IsNaN(r.GetLeft()) || math.IsInf(r.GetLeft(), 0) || len(r.GetSentence()) > 500 || len(r.GetAtLimit()) > 500 || len(r.GetEnded()) > 500 {
		return nil, status.Error(codes.InvalidArgument, "an allowance is a number and two sentences")
	}
	a := x.s.usage.setAllowance(r.GetTerminalId(), allowance{held: r.GetHeld(), sentence: r.GetSentence(), limitless: r.GetLimitless(), left: r.GetLeft(), atLimit: r.GetAtLimit(), ended: r.GetEnded()})
	return &remenvv1.AllowanceSet{Left: a.left, Held: a.held}, nil
}

type handUsage struct {
	Devices    map[string]handDeviceUsage `json:"devices,omitempty"`
	Allowances map[string]handAllowance   `json:"allowances,omitempty"`
}

type handDeviceUsage struct {
	Seq     uint64            `json:"seq"`
	Lost    uint64            `json:"lost,omitempty"`
	Reports []json.RawMessage `json:"reports,omitempty"`
	Totals  []json.RawMessage `json:"totals,omitempty"`
}

type handAllowance struct {
	Held      bool    `json:"held,omitempty"`
	Sentence  string  `json:"sentence,omitempty"`
	Limitless bool    `json:"limitless,omitempty"`
	Left      float64 `json:"left"`
	AtLimit   string  `json:"atLimit,omitempty"`
	Ended     string  `json:"ended,omitempty"`
	Over      bool    `json:"over,omitempty"`
	GaveUp    bool    `json:"gaveUp,omitempty"`
}

func (u *usageBook) hand() *handUsage {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.by) == 0 && len(u.allow) == 0 {
		return nil
	}
	h := &handUsage{Devices: map[string]handDeviceUsage{}, Allowances: map[string]handAllowance{}}
	for dev, d := range u.by {
		hd := handDeviceUsage{Seq: d.seq, Lost: d.lost}
		for _, r := range d.reports {
			if b, err := protojson.Marshal(r); err == nil {
				hd.Reports = append(hd.Reports, b)
			}
		}
		for _, t := range d.totals {
			if b, err := protojson.Marshal(t); err == nil {
				hd.Totals = append(hd.Totals, b)
			}
		}
		h.Devices[dev] = hd
	}
	for term, a := range u.allow {
		h.Allowances[term] = handAllowance{Held: a.held, Sentence: a.sentence, Limitless: a.limitless, Left: a.left, AtLimit: a.atLimit,
			Ended: a.ended, Over: a.over, GaveUp: a.gaveUp}
	}
	return h
}

func (u *usageBook) restore(h *handUsage) {
	if h == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.by = map[string]*deviceUsage{}
	for dev, hd := range h.Devices {
		d := &deviceUsage{seq: hd.Seq, lost: hd.Lost}
		for _, raw := range hd.Reports {
			if len(d.reports) >= maxUsageReports {
				break
			}
			r := &remenvv1.UsageReport{}
			if protojson.Unmarshal(raw, r) == nil && r.GetAnswers() == 0 && checkReport(r) {
				d.reports = append(d.reports, r)
			}
		}
		for _, raw := range hd.Totals {
			if len(d.totals) >= maxUsageTotals {
				break
			}
			t := &remenvv1.UsageReport{}
			if protojson.Unmarshal(raw, t) == nil && t.GetAnswers() > 0 && checkReport(t) {
				d.totals = append(d.totals, t)
			}
		}
		u.by[dev] = d
	}
	u.allow = map[string]*allowance{}
	for term, a := range h.Allowances {
		if math.IsNaN(a.Left) || math.IsInf(a.Left, 0) {
			continue
		}
		u.allow[term] = &allowance{held: a.Held, sentence: a.Sentence, limitless: a.Limitless, left: a.Left, atLimit: a.AtLimit,
			ended: a.Ended, over: a.Over, gaveUp: a.GaveUp, open: make(chan struct{})}
	}
}
