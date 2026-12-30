package agent

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type opencodeProvider struct{}

var (
	_ SessionControlProvider = opencodeProvider{}
	_ Forker                 = opencodeProvider{}
	_ HookPublisher          = opencodeProvider{}
	_ OwnSignInner           = opencodeProvider{}
	_ ControlledSession      = (*OpencodeServer)(nil)
	_ SessionLaunchExplainer = (*OpencodeServer)(nil)
)

func (opencodeProvider) Kind() core.AgentKind { return core.AgentOpencode }

func (opencodeProvider) OwnSignInHosts() []string {
	return []string{"api.anthropic.com", "console.anthropic.com", "api.openai.com", "chatgpt.com", "auth.openai.com", "openrouter.ai", "opencode.ai"}
}
func (opencodeProvider) ControllerPublishesHooks() bool { return true }

func (opencodeProvider) ThroughBentoHosts() map[string][]string {
	return map[string][]string{"opencode": {"opencode.ai"}}
}

func (opencodeProvider) SessionExists(files.FS, string) bool { return true }

func (opencodeProvider) CanControl(l Launch) bool {
	_, ok := l.opencodeStart()
	return ok
}

func (opencodeProvider) BoxServe() (string, []string) { return "opencode", []string{"serve"} }

func (opencodeProvider) BoxCommand(command string) (string, []string) {
	o, ok := ParseOpencodeCommand(command)
	if !ok {
		return "opencode", nil
	}
	words := "opencode"
	if o.Auto {
		words += " --auto"
	}
	for _, f := range o.Server {
		words += " " + shellWord(f)
	}
	return words, o.Env()
}

func (p opencodeProvider) CanFork(l Launch) bool { return p.CanControl(l) }

func (opencodeProvider) StartController(ctx context.Context, l Launch, onEvent func(Event)) (ControlledSession, error) {
	return StartOpencodeServer(ctx, l, onEvent)
}

func (opencodeProvider) Configure(l Launch) NativeLaunch {
	if l.KeptServer != "" {
		return NativeLaunch{Program: l.Command, Env: []string{l.KeptServer}}
	}
	o, ok := l.opencodeStart()
	n := NativeLaunch{Program: l.Command, Bare: ok}
	if !n.Bare {
		n.AsTyped = OpencodeAsTypedWhy(l.Command)
		return n
	}
	n.Program = o.Program
	if o.Program == "opencode" {
		n.Program = ResolveOpencode(l.Files)
	}
	if l.RemoteURL == "" {
		if args, ok := commandWords(l.Command); ok {
			n.Own = args[1:]
		}
	}
	if l.RemoteURL != "" {
		n.Args = []string{"--server", l.RemoteURL}
		if l.SessionID != "" {
			n.Args = append(n.Args, "--session", l.SessionID)
		}
		n.Env = append(n.Env, l.RemoteEnv...)
		n.Env = append(n.Env, "OPENCODE_CLI_CONFIG_CONTENT="+opencodeTabsOff)
		if l.OpencodeHome != "" {
			n.Env = append(n.Env, l.OpencodeHome.Env()...)
		}
	}
	return n
}

const opencodeTabsOff = `{"tabs":{"mode":"off"}}`

func OpencodeSessionID(id string) string {
	if id == "" || strings.HasPrefix(id, "ses") {
		return id
	}
	return "ses_" + strings.ReplaceAll(id, "-", "")
}

func ServerConversationID(kind core.AgentKind, sessionID string) string {
	if kind == core.AgentOpencode {
		return OpencodeSessionID(sessionID)
	}
	return sessionID
}

const opencodeUser = "opencode"

type OpencodeServer struct {
	base     string
	password string
	launch   Launch
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	wait     chan error
	reaped   chan struct{}
	done     chan struct{}
	client   *http.Client
	onEvent  func(Event)

	diagnostics   codexDiagnostics
	diagnosticEnv []string

	listening     chan struct{}
	listeningOnce sync.Once

	remote *OpencodeRemote
	life   context.Context
	end    context.CancelFunc

	mu        sync.Mutex
	snapshot  SessionSnapshot
	models    map[string]opencodeModelInfo
	fallback  *ModelFallback
	trace     SessionLaunchTrace
	events    *opencodeEvents
	streaming bool
	lost      time.Time
	close     sync.Once
}

func StartOpencodeServer(ctx context.Context, l Launch, onEvent func(Event)) (*OpencodeServer, error) {
	s, err := startOpencodeProcess(ctx, l, onEvent)
	if err != nil {
		return nil, err
	}
	if err := s.openSession(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	crash.Go("reading OpenCode's events", s.stream)
	if err := s.listen(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func startOpencodeProcess(ctx context.Context, l Launch, onEvent func(Event)) (*OpencodeServer, error) {
	password := newToken()
	l, opts, err := l.opencodeServerProcess(password)
	if err != nil {
		return nil, err
	}
	s := &OpencodeServer{
		password:  password,
		launch:    l,
		wait:      make(chan error, 1),
		reaped:    make(chan struct{}),
		done:      make(chan struct{}),
		listening: make(chan struct{}),
		client:    &http.Client{},
		onEvent:   onEvent,
		snapshot:  SessionSnapshot{ContextUsed: -1},
	}
	s.trace = SessionLaunchTrace{Process: cloneControlOptions(opts)}
	s.cmd = exec.Command(opts.Command, opts.Args...)
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	s.cmd.Dir, s.cmd.Env = opts.Dir, append(l.Files.Environ(), opts.Env...)
	if opts.OnlyEnv {
		s.cmd.Env = opts.Env
	}
	s.cmd.Stderr = &s.diagnostics
	s.diagnosticEnv = append(append([]string(nil), opts.Env...), l.Key.Env...)
	stdin, err := s.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := s.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	s.stdin = stdin
	if err := s.cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting OpenCode's server: %w", err)
	}
	crash.Go("waiting for OpenCode's server", func() { s.wait <- s.cmd.Wait(); close(s.reaped) })
	base, err := s.address(ctx, stdout)
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	s.base = base
	s.events = newOpencodeEvents(l.PaneID)
	s.events.window = func(model string) int { return s.models[model].Limit.Context }
	return s, nil
}

type OpencodeModel = core.ListedModel

func ListOpencodeModels(ctx context.Context, l Launch, wait time.Duration) ([]OpencodeModel, error) {
	s, err := startOpencodeProcess(ctx, l, nil)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	s.awaitModels(ctx, "", wait)
	var providers map[string]string
	var list []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	q := ""
	if l.Dir != "" {
		q = "?location%5Bdirectory%5D=" + url.QueryEscape(l.Dir)
	}
	if err := s.call(ctx, http.MethodGet, "/api/provider"+q, nil, &opencodeData{Data: &list}); err == nil {
		providers = map[string]string{}
		for _, p := range list {
			providers[p.ID] = p.Name
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]OpencodeModel, 0, len(s.models))
	for ref, m := range s.models {
		out = append(out, OpencodeModel{Ref: ref, Name: cmpOrString(m.Name, m.ID), Provider: m.ProviderID, ProviderName: cmpOrString(providers[m.ProviderID], m.ProviderID), Variants: m.variantIDs(), Released: m.Time.Released})
	}
	slices.SortFunc(out, func(a, b OpencodeModel) int {
		if c := strings.Compare(a.Provider, b.Provider); c != 0 {
			return c
		}
		return int(b.Released - a.Released)
	})
	return out, nil
}

func (s *OpencodeServer) listen(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	select {
	case <-s.listening:
		return nil
	case err := <-s.wait:
		s.wait <- err
		return s.problem(err)
	case <-ctx.Done():
		return s.problem(ctx.Err())
	}
}

func (l Launch) opencodeServerOptions(password, config string) term.Options {
	o, _ := l.opencodeStart()
	bin := o.Program
	if bin == "opencode" {
		bin = ResolveOpencode(l.Files)
	}
	shell := l.Shell
	if shell == "" {
		shell = defaultShell(l.Files)
	}
	env := append(l.commonEnv(), "OPENCODE_PASSWORD="+password)
	if config != "" {
		env = append(env, "OPENCODE_CONFIG_CONTENT="+config)
	}
	home := ""
	if l.OpencodeHome != "" {
		home = l.OpencodeHome.shellLine()
	}
	if l.OpencodeDraft != "" {
		home = l.OpencodeDraft.shellLine()
	}
	line := "umask 077; " + l.MacKey().Prelude() + home + "exec " + shellQuote(bin) + " serve --stdio --port " + strconv.Itoa(l.ServerPort)
	for _, f := range o.Server {
		line += " " + shellQuote(f)
	}
	opts := term.Options{Command: shell, Args: []string{"-lc", line}, Env: env, Dir: l.Dir}
	if l.ServerWrap != nil {
		opts = l.ServerWrap(opts)
	}
	return opts
}

func (l Launch) OpencodeServerTrace(password string) (SessionLaunchTrace, error) {
	_, opts, err := l.opencodeServerProcess(password)
	if err != nil {
		return SessionLaunchTrace{}, err
	}
	return SessionLaunchTrace{Process: cloneControlOptions(opts)}, nil
}

func (l Launch) opencodeServerProcess(password string) (Launch, term.Options, error) {
	if _, ok := l.opencodeStart(); !ok {
		return l, term.Options{}, errors.New("OpenCode's session controls need an opencode command with no flag but --auto, --log-level and --print-logs; a launch script owns its own server")
	}
	l = l.withOpencodeCommand()
	config, err := l.opencodeConfig()
	if err != nil {
		return l, term.Options{}, err
	}
	return l, l.opencodeServerOptions(password, config), nil
}

func (s *OpencodeServer) address(ctx context.Context, stdout io.Reader) (string, error) {
	found := make(chan string, 1)
	crash.Go("reading OpenCode's server output", func() {
		r := bufio.NewReader(stdout)
		sent := false
		for {
			line, err := r.ReadString('\n')
			if !sent {
				var out struct {
					URL string `json:"url"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(line)), &out) == nil && out.URL != "" {
					found <- out.URL
					sent = true
				}
			}
			if err != nil {
				return
			}
		}
	})
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	select {
	case u := <-found:
		parsed, err := url.Parse(u)
		if err != nil || parsed.Scheme != "http" || (parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "localhost") {
			return "", fmt.Errorf("OpenCode's server gave an address bento can't use: %q", clip(u, 80))
		}
		return strings.TrimRight(u, "/"), nil
	case err := <-s.wait:
		s.wait <- err
		if notFoundExit(err) {
			return "", fmt.Errorf("%w: %v", ErrNotInstalled, err)
		}
		return "", s.problem(err)
	case <-ctx.Done():
		return "", s.problem(ctx.Err())
	}
}

func (s *OpencodeServer) problem(err error) *StartFailed {
	return s.diagnostics.failed("OpenCode", "opencode", err, append(s.diagnosticEnv, "OPENCODE_PASSWORD="+s.password))
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (s *OpencodeServer) openSession(ctx context.Context) error {
	l := s.launch
	if l.SignInsFirst != nil {
		l.SignInsFirst(ctx, s)
	}
	if _, variant, _ := opencodeModelRef(l.Model); l.Effort != "" && variant == "" {
		want := ""
		if ref, _, ok := opencodeModelRef(l.Model); ok {
			want = fmt.Sprint(ref["providerID"], "/", ref["id"])
		}
		s.awaitModels(ctx, want, opencodeModelsWait)
	} else {
		s.awaitAccountModel(ctx, l.Model)
		if !s.readModels(ctx) {
			crash.Go("reading OpenCode's models", func() {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				crash.Go("ending OpenCode's models' read", func() {
					select {
					case <-s.done:
						cancel()
					case <-ctx.Done():
					}
				})
				s.awaitModels(ctx, "", time.Minute)
			})
		}
	}
	model, hasModel := s.startModel(ctx)
	var fallback *ModelFallback
	if l.Restricted && hasModel {
		if miss, ok := s.lacksModel(ctx, model); ok {
			fallback = &miss
			model, hasModel = s.defaultModel(ctx)
		}
	}
	if l.ContinueNewest && l.ForkFrom == "" {
		newest, err := s.newestSession(ctx)
		if err != nil {
			return fmt.Errorf("finding the newest OpenCode conversation in %s: %w", l.Dir, err)
		}
		if newest != "" {
			l.SessionID, l.Resume = newest, true
		}
	}
	if len(l.CarryIn) > 0 {
		id := OpencodeSessionID(l.SessionID)
		if l.ForkFrom != "" {
			id = OpencodeSessionID(l.ForkFrom)
		}
		if err := s.takeIn(ctx, l.CarryIn, id, l.Dir); err != nil {
			return err
		}
	}
	var info opencodeSession
	switch {
	case l.ForkFrom != "":
		from := OpencodeSessionID(l.ForkFrom)
		if err := s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(from)+"/fork", map[string]any{}, &opencodeData{Data: &info}); err != nil {
			if isOpencodeNotFound(err) {
				return fmt.Errorf("%w: %s", ErrConversationGone, from)
			}
			return fmt.Errorf("copying OpenCode's conversation %s: %w", from, err)
		}
		s.traceCall("POST /api/session/"+from+"/fork", map[string]any{})
		if l.Dir != "" && info.Location.Directory != l.Dir {
			move := map[string]any{"directory": l.Dir}
			if err := s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(info.ID)+"/move", move, nil); err != nil {
				return fmt.Errorf("moving OpenCode's copy of the conversation to %s: %w", l.Dir, err)
			}
			s.traceCall("POST /api/session/"+info.ID+"/move", move)
			if err := s.awaitMoved(ctx, info.ID, l.Dir); err != nil {
				return err
			}
		}
	case l.Resume:
		id := OpencodeSessionID(l.SessionID)
		err := s.call(ctx, http.MethodGet, "/api/session/"+url.PathEscape(id), nil, &opencodeData{Data: &info})
		switch {
		case err == nil:
		case isOpencodeNotFound(err) && l.MustResume:
			return fmt.Errorf("%w: %s", ErrConversationGone, id)
		case isOpencodeNotFound(err):
			if err := s.create(ctx, &info, model, hasModel); err != nil {
				return err
			}
		default:
			return fmt.Errorf("reading OpenCode's conversation %s: %w", id, err)
		}
	default:
		if err := s.create(ctx, &info, model, hasModel); err != nil {
			return err
		}
	}
	if info.ID == "" {
		return errors.New("OpenCode's server opened a conversation without an id")
	}
	if fallback != nil && info.Model != nil && (l.Resume || l.ForkFrom != "") && s.listsModel(info.Model.ProviderID+"/"+info.Model.ID) {
		hasModel = false
	}
	if l.Effort != "" && l.Model == "" && !l.Restricted && (l.Resume || l.ForkFrom != "") && info.Model != nil && info.Model.ID != "" {
		model, hasModel = s.atEffort(map[string]any{"providerID": info.Model.ProviderID, "id": info.Model.ID}, info.Model.Variant), true
	}
	if ref := goesOnModel(model, hasModel, info); fallback == nil && ref != nil && !l.Restricted && (l.Resume || l.ForkFrom != "") {
		if miss, lacks := s.lacksModel(ctx, ref); lacks {
			if to, ok := s.placeModel(ctx, l.FallbackModels); ok {
				model, hasModel, fallback = to, true, &miss
			}
		}
	}
	if hasModel && (l.Resume || l.ForkFrom != "") {
		body := map[string]any{"model": model}
		if err := s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(info.ID)+"/model", body, nil); err != nil {
			return fmt.Errorf("choosing OpenCode's model %s: %w", l.Model, err)
		}
		s.traceCall("POST /api/session/"+info.ID+"/model", body)
	}
	if l.Instructions != "" {
		body := map[string]any{"value": l.Instructions}
		if err := s.call(ctx, http.MethodPut, "/api/experimental/session/"+url.PathEscape(info.ID)+"/instructions/entries/bento", body, nil); err == nil {
			s.traceCall("PUT /api/experimental/session/"+info.ID+"/instructions/entries/bento", body)
		}
	}
	s.mu.Lock()
	s.snapshot.ThreadID = info.ID
	s.launch.SessionID = info.ID
	if info.Model != nil {
		s.snapshot.Model = info.Model.String()
	}
	if fallback != nil {
		switch {
		case hasModel:
			fallback.RunsOn = fmt.Sprint(model["providerID"], "/", model["id"])
		case info.Model != nil:
			fallback.RunsOn = info.Model.String()
		}
		if fallback.RunsOn != "" {
			s.snapshot.Model = fallback.RunsOn
		}
		s.launch.Model = fallback.RunsOn
		s.fallback = fallback
	}
	s.events.follow(info.ID)
	s.mu.Unlock()
	return nil
}

func (s *OpencodeServer) ExportConversation(ctx context.Context) (json.RawMessage, error) {
	s.mu.Lock()
	id := s.snapshot.ThreadID
	s.mu.Unlock()
	if id == "" {
		return nil, errors.New("OpenCode has opened no conversation yet")
	}
	var out json.RawMessage
	if err := s.call(ctx, http.MethodGet, "/api/experimental/session/"+url.PathEscape(id)+"/export", nil, &opencodeData{Data: &out}); err != nil {
		return nil, fmt.Errorf("exporting OpenCode's conversation %s: %w", id, err)
	}
	if len(out) == 0 || string(out) == "null" {
		return nil, fmt.Errorf("OpenCode exported nothing of its conversation %s", id)
	}
	return out, nil
}

func (s *OpencodeServer) takeIn(ctx context.Context, exported json.RawMessage, id, dir string) error {
	var body map[string]any
	if err := json.Unmarshal(exported, &body); err != nil {
		return fmt.Errorf("reading the OpenCode conversation carried across: %w", err)
	}
	info, _ := body["info"].(map[string]any)
	if got, _ := info["id"].(string); got != id {
		return fmt.Errorf("the conversation carried across is %q, not %s", clip(got, 80), id)
	}
	if dir != "" {
		body["location"] = map[string]any{"directory": dir}
	}
	err := s.call(ctx, http.MethodPost, "/api/experimental/session/import", body, nil)
	var e *opencodeError
	if errors.As(err, &e) && e.Status == http.StatusConflict {
		if err := s.call(ctx, http.MethodDelete, "/api/session/"+url.PathEscape(id), nil, nil); err != nil {
			return fmt.Errorf("replacing this side's older copy of OpenCode's conversation %s: %w", id, err)
		}
		s.traceCall("DELETE /api/session/"+id, nil)
		err = s.call(ctx, http.MethodPost, "/api/experimental/session/import", body, nil)
	}
	if err != nil {
		return fmt.Errorf("taking in OpenCode's conversation %s: %w", id, err)
	}
	s.traceCall("POST /api/experimental/session/import", map[string]any{"id": id, "location": body["location"]})
	return nil
}

func (s *OpencodeServer) awaitMoved(ctx context.Context, id, dir string) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		var info opencodeSession
		err := s.call(ctx, http.MethodGet, "/api/session/"+url.PathEscape(id), nil, &opencodeData{Data: &info})
		if err == nil && info.Location.Directory == dir {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("OpenCode didn't move its copy of the conversation to %s (it is in %s)", dir, info.Location.Directory)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (s *OpencodeServer) newestSession(ctx context.Context) (string, error) {
	q := url.Values{"parentID": {"null"}, "archived": {"false"}, "order": {"desc"}, "limit": {"1"}}
	if s.launch.Dir != "" {
		q.Set("directory", s.launch.Dir)
	}
	var list []opencodeSession
	if err := s.call(ctx, http.MethodGet, "/api/session?"+q.Encode(), nil, &opencodeData{Data: &list}); err != nil {
		return "", err
	}
	for _, info := range list {
		if info.ParentID == "" && (s.launch.Dir == "" || info.Location.Directory == s.launch.Dir) {
			return info.ID, nil
		}
	}
	return "", nil
}

func (s *OpencodeServer) create(ctx context.Context, info *opencodeSession, model map[string]any, hasModel bool) error {
	l := s.launch
	body := map[string]any{"id": OpencodeSessionID(l.SessionID)}
	if l.Dir != "" {
		body["location"] = map[string]any{"directory": l.Dir}
	}
	if l.PermissionMode == "plan" {
		body["agent"] = "plan"
	}
	if hasModel {
		body["model"] = model
	}
	if err := s.call(ctx, http.MethodPost, "/api/session", body, &opencodeData{Data: info}); err != nil {
		return fmt.Errorf("opening OpenCode's conversation: %w", err)
	}
	s.mu.Lock()
	s.trace.ThreadMethod = "POST /api/session"
	s.trace.ThreadParams, _ = json.Marshal(body)
	s.mu.Unlock()
	return nil
}

func (s *OpencodeServer) traceCall(method string, params any) {
	b, _ := json.Marshal(params)
	s.mu.Lock()
	if s.trace.ThreadMethod == "" {
		s.trace.ThreadMethod, s.trace.ThreadParams = method, b
	} else {
		s.trace.SetupCalls = append(s.trace.SetupCalls, SessionSetupCall{Method: method, Params: b})
	}
	s.mu.Unlock()
}

func opencodeModelRef(model string) (ref map[string]any, variant string, ok bool) {
	model = strings.TrimSpace(model)
	name, variant, _ := strings.Cut(model, "#")
	provider, id, ok := strings.Cut(name, "/")
	if !ok || provider == "" || id == "" {
		return nil, "", false
	}
	ref = map[string]any{"providerID": provider, "id": id}
	if variant != "" {
		ref["variant"] = variant
	}
	return ref, variant, true
}

var opencodeEffortOrder = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}

func OpencodeVariant(effort string, variants []string) string {
	want := slices.Index(opencodeEffortOrder, effort)
	if want < 0 {
		return ""
	}
	best, above := "", ""
	for i, level := range opencodeEffortOrder {
		if !slices.Contains(variants, level) {
			continue
		}
		switch {
		case i <= want:
			best = level
		case above == "":
			above = level
		}
	}
	return cmpOrString(best, above)
}

type opencodeModelInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ProviderID string `json:"providerID"`
	Time       struct {
		Released int64 `json:"released"`
	} `json:"time"`
	Variants []struct {
		ID string `json:"id"`
	} `json:"variants"`
	Limit struct {
		Context int `json:"context"`
	} `json:"limit"`
}

func (m opencodeModelInfo) variantIDs() []string {
	var out []string
	for _, v := range m.Variants {
		out = append(out, v.ID)
	}
	return out
}

func (s *OpencodeServer) readModels(ctx context.Context) bool {
	q := "?types=chat"
	if s.launch.Dir != "" {
		q += "&location%5Bdirectory%5D=" + url.QueryEscape(s.launch.Dir)
	}
	var models []opencodeModelInfo
	if err := s.call(ctx, http.MethodGet, "/api/model"+q, nil, &opencodeData{Data: &models}); err != nil || len(models) == 0 {
		return false
	}
	s.mu.Lock()
	s.models = map[string]opencodeModelInfo{}
	for _, m := range models {
		s.models[m.ProviderID+"/"+m.ID] = m
	}
	s.mu.Unlock()
	return true
}

const opencodeModelsWait = 10 * time.Second

var opencodeLacksWait = opencodeModelsWait

var opencodeStandInsAgain = []time.Duration{2500 * time.Millisecond, 6 * time.Second}

func (s *OpencodeServer) awaitModels(ctx context.Context, want string, wait time.Duration) {
	deadline := time.Now().Add(wait)
	for {
		if s.readModels(ctx) {
			s.mu.Lock()
			_, has := s.models[want]
			s.mu.Unlock()
			if want == "" || has {
				return
			}
		}
		if time.Now().After(deadline) || s.closed() {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

type ModelFallback struct {
	Asked, RunsOn  string
	ProviderListed bool
	Zen            bool
}

const opencodeZenProvider = "opencode"

type ModelFallbacker interface {
	ModelFallback() (ModelFallback, bool)
}

func (s *OpencodeServer) ModelFallback() (ModelFallback, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fallback == nil {
		return ModelFallback{}, false
	}
	return *s.fallback, true
}

func (s *OpencodeServer) lacksModel(ctx context.Context, ref map[string]any) (ModelFallback, bool) {
	provider := fmt.Sprint(ref["providerID"])
	want := provider + "/" + fmt.Sprint(ref["id"])
	coming := s.signedIn(ctx)
	miss := ModelFallback{Asked: want, Zen: provider == opencodeZenProvider}
	deadline := time.Now().Add(opencodeLacksWait)
	for {
		if s.readModels(ctx) {
			s.mu.Lock()
			v := modelVerdict(s.models, want, coming)
			s.mu.Unlock()
			switch v {
			case modelListed:
				return ModelFallback{}, false
			case modelMissing:
				miss.ProviderListed = s.listsProvider(provider)
				return miss, true
			}
		}
		if time.Now().After(deadline) || s.closed() || ctx.Err() != nil {
			s.mu.Lock()
			known := len(s.models) > 0
			s.mu.Unlock()
			return miss, known
		}
		select {
		case <-ctx.Done():
		case <-time.After(100 * time.Millisecond):
		}
	}
}

type modelVerdictKind int

const (
	modelWaiting modelVerdictKind = iota
	modelListed
	modelMissing
)

func modelVerdict(models map[string]opencodeModelInfo, want string, coming []string) modelVerdictKind {
	if len(models) == 0 {
		return modelWaiting
	}
	if _, ok := models[want]; ok {
		return modelListed
	}
	provider, _, _ := strings.Cut(want, "/")
	if !slices.Contains(coming, provider) {
		return modelMissing
	}
	if slices.Contains(core.OpencodeAccountProviders, provider) {
		return modelWaiting
	}
	for _, m := range models {
		if m.ProviderID == provider {
			return modelMissing
		}
	}
	return modelWaiting
}

func (s *OpencodeServer) signedIn(ctx context.Context) []string {
	out := slices.Clone(s.launch.Key.Opencode)
	if held, err := s.credentials(ctx); err == nil {
		for _, c := range held {
			out = append(out, c.IntegrationID)
			if c.IntegrationID == opencodeZenProvider {
				out = append(out, core.OpencodeAccountProviders...)
			}
		}
	}
	return out
}

func (s *OpencodeServer) awaitAccountModel(ctx context.Context, model string) {
	ref, _, ok := opencodeModelRef(model)
	if !ok || !slices.Contains(core.OpencodeAccountProviders, fmt.Sprint(ref["providerID"])) {
		return
	}
	want := fmt.Sprint(ref["providerID"], "/", ref["id"])
	coming := s.signedIn(ctx)
	began := time.Now()
	deadline, again := began.Add(opencodeLacksWait), opencodeStandInsAgain
	for {
		if s.readModels(ctx) {
			s.mu.Lock()
			v := modelVerdict(s.models, want, coming)
			s.mu.Unlock()
			if v != modelWaiting {
				return
			}
		}
		if time.Now().After(deadline) || s.closed() || ctx.Err() != nil {
			return
		}
		if len(again) > 0 && time.Since(began) >= again[0] {
			again = again[1:]
			if n, err := s.giveStandInsAgain(ctx); n > 0 || err != nil {
				slog.Info("giving OpenCode its account's sign-in again", "model", want, "gave", n, "err", err)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (s *OpencodeServer) listsModel(ref string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.models[ref]
	return ok
}

func (s *OpencodeServer) listsProvider(provider string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.models {
		if m.ProviderID == provider {
			return true
		}
	}
	return false
}

func (s *OpencodeServer) defaultModel(ctx context.Context) (ref map[string]any, ok bool) {
	var def struct {
		Data *opencodeModelInfo `json:"data"`
	}
	q := ""
	if s.launch.Dir != "" {
		q = "?location%5Bdirectory%5D=" + url.QueryEscape(s.launch.Dir)
	}
	if err := s.call(ctx, http.MethodGet, "/api/model/default"+q, nil, &def); err != nil || def.Data == nil || def.Data.ID == "" {
		return nil, false
	}
	return map[string]any{"providerID": def.Data.ProviderID, "id": def.Data.ID}, true
}

func (s *OpencodeServer) placeModel(ctx context.Context, names []string) (map[string]any, bool) {
	s.readModels(ctx)
	s.mu.Lock()
	keys := make([]string, 0, len(s.models))
	for k := range s.models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, n := range names {
		for _, k := range keys {
			if m := s.models[k]; m.ID == n {
				s.mu.Unlock()
				return map[string]any{"providerID": m.ProviderID, "id": m.ID}, true
			}
		}
	}
	s.mu.Unlock()
	return s.defaultModel(ctx)
}

func goesOnModel(named map[string]any, hasNamed bool, info opencodeSession) map[string]any {
	switch {
	case hasNamed:
		return map[string]any{"providerID": named["providerID"], "id": named["id"]}
	case info.Model != nil && info.Model.ID != "":
		return map[string]any{"providerID": info.Model.ProviderID, "id": info.Model.ID}
	}
	return nil
}

func (s *OpencodeServer) startModel(ctx context.Context) (ref map[string]any, ok bool) {
	l := s.launch
	ref, variant, ok := opencodeModelRef(l.Model)
	if !ok && l.Model == "" && l.Effort != "" {
		var def struct {
			Data *opencodeModelInfo `json:"data"`
		}
		q := ""
		if l.Dir != "" {
			q = "?location%5Bdirectory%5D=" + url.QueryEscape(l.Dir)
		}
		if err := s.call(ctx, http.MethodGet, "/api/model/default"+q, nil, &def); err == nil && def.Data != nil && def.Data.ID != "" {
			ref, ok = map[string]any{"providerID": def.Data.ProviderID, "id": def.Data.ID}, true
			s.mu.Lock()
			if s.models == nil {
				s.models = map[string]opencodeModelInfo{}
			}
			s.models[def.Data.ProviderID+"/"+def.Data.ID] = *def.Data
			s.mu.Unlock()
		}
	}
	if !ok {
		return nil, false
	}
	if variant == "" && l.Effort != "" {
		ref = s.atEffort(ref, "")
	}
	return ref, true
}

func (s *OpencodeServer) atEffort(ref map[string]any, own string) map[string]any {
	s.mu.Lock()
	info := s.models[fmt.Sprint(ref["providerID"], "/", ref["id"])]
	s.mu.Unlock()
	if v := cmp.Or(OpencodeVariant(s.launch.Effort, info.variantIDs()), own); v != "" {
		ref["variant"] = v
	}
	return ref
}

type opencodeData struct {
	Data any `json:"data"`
}

type opencodeSession struct {
	ID       string           `json:"id"`
	ParentID string           `json:"parentID"`
	Title    string           `json:"title"`
	Model    *opencodeModel   `json:"model"`
	Location opencodeLocation `json:"location"`
	Agent    string           `json:"agent"`
}

type opencodeLocation struct {
	Directory string `json:"directory"`
}

type opencodeModel struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerID"`
	Variant    string `json:"variant"`
}

func (m opencodeModel) String() string {
	if m.ProviderID == "" {
		return m.ID
	}
	return m.ProviderID + "/" + m.ID
}

type opencodeError struct {
	Status  int
	Tag     string
	Message string
}

func (e *opencodeError) Error() string {
	switch {
	case e.Message != "":
		return e.Message
	case e.Tag != "":
		return fmt.Sprintf("%s (HTTP %d)", e.Tag, e.Status)
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

func isOpencodeNotFound(err error) bool {
	var e *opencodeError
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

func (s *OpencodeServer) call(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if s.remote != nil {
		stop := context.AfterFunc(s.life, cancel)
		defer stop()
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+path, rd)
	if err != nil {
		return err
	}
	req.SetBasicAuth(opencodeUser, s.password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	limit := s.responseLimit(path)
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return fmt.Errorf("OpenCode's answer to %s is over %d MB", strings.SplitN(path, "?", 2)[0], limit>>20)
	}
	if res.StatusCode/100 != 2 {
		e := &opencodeError{Status: res.StatusCode}
		var refused struct {
			Tag     string `json:"_tag"`
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &refused) == nil {
			e.Tag, e.Message = refused.Tag, clip(refused.Message, 300)
		}
		return e
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (s *OpencodeServer) Endpoint() string { return s.base }

func (s *OpencodeServer) PreparedLaunch() Launch {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.launch
	l.RemoteEnv = append(append([]string(nil), l.RemoteEnv...), "OPENCODE_PASSWORD="+s.password)
	return l
}

func (s *OpencodeServer) Snapshot() SessionSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := s.snapshot
	snap.Connected = s.connectedLocked()
	return snap
}

func (s *OpencodeServer) connectedLocked() bool {
	select {
	case <-s.reaped:
		return false
	default:
	}
	return s.streaming || s.lost.IsZero() || time.Since(s.lost) < opencodeReconnectGrace
}

const opencodeReconnectGrace = 10 * time.Second

func (s *OpencodeServer) Deliver(ctx context.Context, text string, images ...string) error {
	s.mu.Lock()
	id, running := s.snapshot.ThreadID, s.snapshot.TurnID != ""
	s.mu.Unlock()
	if id == "" {
		return errors.New("OpenCode has no conversation open yet")
	}
	delivery := "queue"
	if running {
		delivery = "steer"
	}
	body := map[string]any{"text": text, "delivery": delivery}
	if len(images) > 0 {
		var attached []map[string]any
		for _, path := range images {
			attached = append(attached, map[string]any{"uri": (&url.URL{Scheme: "file", Path: path}).String()})
		}
		body["files"] = attached
	}
	return s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(id)+"/prompt", body, nil)
}

func (s *OpencodeServer) Note(ctx context.Context, text string) error {
	s.mu.Lock()
	id := s.snapshot.ThreadID
	s.mu.Unlock()
	if id == "" {
		return errors.New("OpenCode has no conversation open yet")
	}
	body := map[string]any{"text": text, "delivery": "steer", "resume": false}
	return s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(id)+"/prompt", body, nil)
}

func (s *OpencodeServer) BackgroundCommands(ctx context.Context) ([]string, error) {
	session := s.Snapshot().ThreadID
	if session == "" {
		return nil, nil
	}
	q := url.Values{"sessionID": {session}, "kind": {"shell"}, "status": {"running"}, "descendants": {"true"}}
	var jobs []struct {
		Command string `json:"command"`
	}
	if err := s.call(ctx, http.MethodGet, "/api/experimental/job?"+q.Encode(), nil, &opencodeData{Data: &jobs}); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, j.Command)
	}
	return out, nil
}

func (s *OpencodeServer) LaunchTrace() SessionLaunchTrace {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.trace
	t.Process = cloneControlOptions(t.Process)
	t.ThreadParams = append(json.RawMessage(nil), t.ThreadParams...)
	t.SetupCalls = append([]SessionSetupCall(nil), t.SetupCalls...)
	return t
}

func (s *OpencodeServer) Close() error {
	s.close.Do(func() {
		s.interruptRunning()
		close(s.done)
		if s.remote != nil {
			s.end()
			s.client.CloseIdleConnections()
		}
		if s.stdin != nil {
			_ = s.stdin.Close()
		}
		if s.cmd == nil || s.cmd.Process == nil {
			return
		}
		select {
		case <-s.reaped:
		case <-time.After(1500 * time.Millisecond):
		}
		if syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL) != nil {
			_ = s.cmd.Process.Kill()
		}
		select {
		case <-s.reaped:
		case <-time.After(2 * time.Second):
		}
	})
	return nil
}

func (s *OpencodeServer) InterruptTurn(ctx context.Context) error {
	s.mu.Lock()
	id := s.snapshot.ThreadID
	s.mu.Unlock()
	if s.base == "" || id == "" {
		return errors.New("OpenCode's conversation isn't open")
	}
	return s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(id)+"/interrupt", nil, nil)
}

func (s *OpencodeServer) Detach() error {
	if s.remote == nil {
		return s.Close()
	}
	s.close.Do(func() {
		close(s.done)
		s.end()
		s.client.CloseIdleConnections()
	})
	return nil
}

func (s *OpencodeServer) interruptRunning() {
	if s.base == "" {
		return
	}
	s.mu.Lock()
	var running []string
	if s.events != nil {
		for id := range s.events.running {
			running = append(running, id)
		}
	}
	s.mu.Unlock()
	if len(running) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, id := range running {
		_ = s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(id)+"/interrupt", nil, nil)
	}
}

func (s *OpencodeServer) closed() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

func (s *OpencodeServer) publish(ev Event) {
	if s.onEvent == nil || s.closed() {
		return
	}
	ev.PaneID, ev.Agent = s.launch.PaneID, core.AgentOpencode
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	if s.remote != nil && s.remote.FromRemEnv != nil {
		ev = s.remote.FromRemEnv(ev)
		ev.PaneID, ev.Agent = s.launch.PaneID, core.AgentOpencode
	}
	s.onEvent(ev)
}

func (s *OpencodeServer) stream() {
	backoff := 200 * time.Millisecond
	for !s.closed() {
		err := s.readEvents()
		s.mu.Lock()
		if s.streaming {
			s.lost = time.Now()
		}
		s.streaming = false
		s.mu.Unlock()
		select {
		case <-s.done:
			return
		case <-s.reaped:
			s.publish(Event{Hook: HookSessionControl})
			return
		case <-time.After(backoff):
		}
		if err != nil && backoff < 5*time.Second {
			backoff *= 2
		}
	}
}

func (s *OpencodeServer) readEvents() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	crash.Go("ending OpenCode's event stream", func() {
		select {
		case <-s.done:
			cancel()
		case <-ctx.Done():
		}
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/api/event", nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(opencodeUser, s.password)
	req.Header.Set("Accept", "text/event-stream")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("OpenCode's event stream answered HTTP %d", res.StatusCode)
	}
	s.mu.Lock()
	s.streaming = true
	s.lost = time.Time{}
	s.mu.Unlock()
	r := bufio.NewReaderSize(res.Body, 64<<10)
	var data []byte
	limit, over := s.eventLimit(), false
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimRight(line, "\r\n")
			switch {
			case len(line) == 0:
				if len(data) > 0 && !over {
					s.handle(data)
				}
				data, over = data[:0], false
			case over:
			case bytes.HasPrefix(line, []byte("data:")):
				chunk := bytes.TrimPrefix(bytes.TrimPrefix(line, []byte("data:")), []byte(" "))
				if len(data) > 0 {
					data = append(data, '\n')
				}
				data = append(data, chunk...)
				if limit > 0 && len(data) > limit {
					data, over = data[:0], true
				}
			}
		}
		if err != nil {
			if len(data) > 0 && !over {
				s.handle(data)
			}
			return err
		}
	}
}

func (s *OpencodeServer) handle(data []byte) {
	var raw opencodeRawEvent
	if json.Unmarshal(data, &raw) != nil || raw.Type == "" {
		return
	}
	if raw.Type == "server.connected" {
		first := false
		s.listeningOnce.Do(func() { first = true; close(s.listening) })
		if !first {
			crash.Go("reading OpenCode's session again", s.resync)
		}
		return
	}
	s.mu.Lock()
	evs, changed := s.events.feed(raw, &s.snapshot)
	asks := s.events.takeAsks()
	replied := s.events.takeReplied()
	s.mu.Unlock()
	evs, asks = s.answerAtOnce(evs, asks)
	for _, ev := range evs {
		s.publish(ev)
	}
	if s.remote != nil && s.remote.Replied != nil {
		for _, id := range replied {
			s.remote.Replied(id)
		}
	}
	if changed && len(evs) == 0 {
		s.publish(Event{Hook: HookSessionControl})
	}
	s.decide(asks)
}

func (s *OpencodeServer) decide(asks []opencodeAsk) {
	decideFn := s.launch.DecidePermission
	if decideFn == nil {
		decideFn = func(context.Context, Event, json.RawMessage, bool) (PermissionAnswer, bool) {
			return PermissionAnswer{}, false
		}
	}
	for _, ask := range asks {
		crash.Go("asking bento about OpenCode's permission", func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			crash.Go("ending a permission's ask with OpenCode", func() {
				select {
				case <-s.done:
					cancel()
				case <-ctx.Done():
				}
			})
			ev, ok := s.askEvent(ask)
			if !ok {
				return
			}
			answer, ok := decideFn(ctx, ev, ask.input, true)
			if !ok && !s.closed() && s.remote != nil && s.remote.Asked != nil {
				s.remote.Asked(OpencodeAsk{ID: ask.id, Session: ask.session, Event: ev})
			}
			if !ok || s.closed() {
				return
			}
			s.reply(ctx, ask, answer)
		})
	}
}

func (s *OpencodeServer) askEvent(ask opencodeAsk) (Event, bool) {
	if s.remote != nil && len(ask.input) > remoteAskInput {
		return Event{}, false
	}
	ev := ask.event
	if s.remote != nil && s.remote.FromRemEnv != nil {
		ev = s.remote.FromRemEnv(ev)
	}
	ev.PaneID, ev.Agent = s.launch.PaneID, core.AgentOpencode
	return ev, true
}

func (s *OpencodeServer) reply(ctx context.Context, ask opencodeAsk, answer PermissionAnswer) {
	body := map[string]any{"decision": "once"}
	if !answer.Allow {
		body = map[string]any{"decision": "reject"}
		if answer.Message != "" {
			body["message"] = answer.Message
		}
	}
	_ = s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(ask.session)+"/permission/"+url.PathEscape(ask.id)+"/reply", body, nil)
}

func (s *OpencodeServer) answerAtOnce(evs []Event, asks []opencodeAsk) ([]Event, []opencodeAsk) {
	decideFn := s.launch.DecidePermission
	if decideFn == nil || len(asks) == 0 || s.closed() {
		return evs, asks
	}
	answered := map[int]bool{}
	var left []opencodeAsk
	for i, ask := range asks {
		ev, ok := s.askEvent(ask)
		if !ok {
			left = append(left, ask)
			continue
		}
		answer, ok := decideFn(context.Background(), ev, ask.input, false)
		if !ok {
			left = append(left, ask)
			continue
		}
		answered[i] = true
		crash.Go("answering OpenCode's permission", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			s.reply(ctx, ask, answer)
		})
	}
	if len(answered) == 0 {
		return evs, asks
	}
	kept, n := make([]Event, 0, len(evs)), 0
	for _, ev := range evs {
		if ev.Hook == HookPermissionRequest {
			n++
			if answered[n-1] {
				continue
			}
		}
		kept = append(kept, ev)
	}
	return kept, left
}

func (s *OpencodeServer) resync() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	crash.Go("ending OpenCode's resync", func() {
		select {
		case <-s.done:
			cancel()
		case <-ctx.Done():
		}
	})
	var active opencodeData
	running := map[string]json.RawMessage{}
	active.Data = &running
	if err := s.call(ctx, http.MethodGet, "/api/session/active", nil, &active); err != nil {
		return
	}
	s.mu.Lock()
	id := s.snapshot.ThreadID
	s.mu.Unlock()
	if id == "" {
		return
	}
	var pending []opencodePermission
	if err := s.call(ctx, http.MethodGet, "/api/session/"+url.PathEscape(id)+"/permission", nil, &opencodeData{Data: &pending}); err != nil {
		pending = nil
	}
	_, isRunning := running[id]
	s.mu.Lock()
	evs := s.events.resynced(id, isRunning, pending, &s.snapshot)
	asks := s.events.takeAsks()
	s.mu.Unlock()
	evs, asks = s.answerAtOnce(evs, asks)
	for _, ev := range evs {
		s.publish(ev)
	}
	s.decide(asks)
}
