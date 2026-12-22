package sshremenv

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/forward"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/serverbin"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Link struct {
	*SSH
	Client string
}

var _ remenv.Link = Link{}

func (l Link) Install(ctx context.Context, name string, t remenv.Target, b remenv.Build, from string, progress func(remenv.Sent)) (remenv.SetupResult, error) {
	res, err := l.SSH.InstallUnder(ctx, name, t, serverbin.Build{Revision: b.Revision, Platform: b.Platform, Program: b.Program, SHA256: b.SHA256, Signed: b.Signed}, b.Under, from, func(p Progress) {
		progress(remenv.Sent{Sent: p.Sent, Total: p.Total, Checking: p.Checking, SettingUp: p.SettingUp})
	})
	return remenv.SetupResult{Units: res.Units, Linger: res.Linger, LingerWhy: res.LingerWhy, Handed: res.Handed, Ended: res.Ended}, err
}

func (l Link) Close(ctx context.Context, t remenv.Target) { _ = l.SSH.Close(ctx, t) }

func (l Link) PutOpencode(ctx context.Context, name string, t remenv.Target, version string, program io.Reader, size int64, sum string, progress func(remenv.Sent)) error {
	return l.SSH.PutOpencode(ctx, name, t, version, program, size, sum, func(p Progress) {
		progress(remenv.Sent{Sent: p.Sent, Total: p.Total, Checking: p.Checking})
	})
}

func (l Link) PutClaude(ctx context.Context, name string, t remenv.Target, version string, program []byte, sum string, progress func(remenv.Sent)) error {
	return l.SSH.PutClaude(ctx, name, t, version, program, sum, func(p Progress) {
		progress(remenv.Sent{Sent: p.Sent, Total: p.Total, Checking: p.Checking})
	})
}

func (l Link) PutCodex(ctx context.Context, name string, t remenv.Target, version string, program []byte, sum string, helper []byte, helperSum string, progress func(remenv.Sent)) error {
	return l.SSH.PutCodex(ctx, name, t, version, program, sum, helper, helperSum, func(p Progress) {
		progress(remenv.Sent{Sent: p.Sent, Total: p.Total, Checking: p.Checking})
	})
}

func (l Link) Terminal(t remenv.Target) (string, []string, error) {
	args, err := l.SSH.TerminalArgs(t)
	prog := l.SSH.Program
	if prog == "" {
		prog = "ssh"
	}
	return prog, args, err
}

func (l Link) Connect(name string, t remenv.Target, rev uint64, device string) (remenv.API, error) {
	a, err := newAPI(name, func(ctx context.Context) (net.Conn, error) { return l.SSH.Dial(ctx, name, t, rev) }, rev, l.Client)
	if err != nil {
		return nil, err
	}
	a.device = device
	return a, nil
}

func (a *api) ClaudeSignIn(ctx context.Context, s remenv.PlanSignIn) (string, error) {
	r, err := remenvv1.NewAccountsClient(a.cc).ClaudeSignIn(ctx, planSignIn(s))
	if err != nil {
		return "", planSignInErr(err)
	}
	return r.GetTerminalId(), nil
}

func (a *api) ClaudeSignInStatus(ctx context.Context, s remenv.PlanSignIn) (remenv.PlanStatus, error) {
	r, err := remenvv1.NewAccountsClient(a.cc).ClaudeSignInStatus(ctx, planSignIn(s))
	if err != nil {
		return remenv.PlanStatus{}, planSignInErr(err)
	}
	return remenv.PlanStatus{Output: r.GetOutput(), Code: int(r.GetCode()), Said: r.GetSaid()}, nil
}

func planSignIn(s remenv.PlanSignIn) *remenvv1.ClaudeSignInRequest {
	return &remenvv1.ClaudeSignInRequest{Account: s.Account, ClaudeVersion: s.ClaudeVersion, ClaudeSha256: s.ClaudeSHA256, SignOut: s.SignOut,
		Cols: uint32(max(s.Cols, 1)), Rows: uint32(max(s.Rows, 1))}
}

func planSignInErr(err error) error {
	switch status.Code(err) {
	case codes.Unimplemented:
		return remenv.ErrNoPlanSignIn
	case codes.NotFound:
		return fmt.Errorf("%w: %s", remenv.ErrNoClaude, status.Convert(err).Message())
	}
	return serverWords(err)
}

func (a *api) CreateTerminal(ctx context.Context, spec remenv.TermSpec) (string, error) {
	r, err := remenvv1.NewTerminalsClient(a.cc).Create(ctx, &remenvv1.CreateTerminalRequest{Cwd: spec.Dir, Argv: spec.Argv, Env: spec.Env, EnvExact: spec.EnvExact, AppKept: spec.AppKept, Command: spec.Command, ShellIntegration: spec.ShellIntegration, Cols: uint32(max(spec.Cols, 1)), Rows: uint32(max(spec.Rows, 1))})
	if err != nil {
		return "", err
	}
	return r.GetId(), nil
}

func (a *api) ResizeTerminal(ctx context.Context, id string, cols, rows int) (bool, error) {
	r, err := remenvv1.NewTerminalsClient(a.cc).Resize(ctx, &remenvv1.ResizeTerminalRequest{Id: id, Cols: uint32(max(cols, 1)), Rows: uint32(max(rows, 1))})
	if status.Code(err) == codes.NotFound {
		return false, remenv.ErrNoTerminal
	}
	if err != nil {
		return false, err
	}
	return r.GetExited(), nil
}

func (a *api) TypeItem(ctx context.Context, id, item string, parts [][]byte) (bool, error) {
	r, err := remenvv1.NewTerminalsClient(a.cc).Type(ctx, &remenvv1.TypeRequest{Id: id, Item: item, Parts: parts})
	if status.Code(err) == codes.Unimplemented {
		return false, remenv.ErrNoType
	}
	if err != nil {
		return false, err
	}
	return r.GetTyped(), nil
}

func (a *api) CloseTerminal(ctx context.Context, id string) error {
	r, err := remenvv1.NewTerminalsClient(a.cc).Close(ctx, &remenvv1.CloseTerminalRequest{Id: id})
	if a.rev < remenvapi.CloseWaitsSince {
		return err
	}
	switch {
	case status.Code(err) == codes.NotFound:
		return remenv.ErrNoTerminal
	case err != nil:
		return err
	case !r.GetExited():
		return remenv.ErrStillRuns
	}
	return nil
}

func (l Link) AttachHooks(ctx context.Context, name string, t remenv.Target, rev uint64, id string, app remenv.HookApp) error {
	c, err := l.SSH.Dial(ctx, name, t, rev)
	if err != nil {
		return err
	}
	return hooksOn(ctx, c, id, app)
}

const maxOthersAsks = 64

func hooksOn(ctx context.Context, c net.Conn, id string, app remenv.HookApp) error {
	defer c.Close()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	crash.Go("link", func() {
		<-ctx.Done()
		_ = c.Close()
	})
	if _, err := c.Write([]byte(remenvapi.StreamMagic)); err != nil {
		return err
	}
	attach := &remenvv1.AttachHooks{TerminalId: id}
	if app.Device != "" {
		attach.Device = &remenvv1.Device{Id: app.Device, Name: app.Name}
	}
	open := &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Open{Open: &remenvv1.OpenStream{Target: &remenvv1.OpenStream_Hooks{Hooks: attach}}}}
	if err := remenvapi.WriteFrame(c, open); err != nil {
		return err
	}
	br := bufio.NewReader(c)
	var wmu sync.Mutex
	write := func(f *remenvv1.ClientFrame) error {
		wmu.Lock()
		defer wmu.Unlock()
		return remenvapi.WriteFrame(c, f)
	}
	if app.Later != nil {
		kept := app.Later.Take()
		for i, x := range kept {
			if err := write(askAnswerFrame(x)); err != nil {
				for _, y := range kept[i:] {
					app.Later.Keep(y)
				}
				return err
			}
		}
	}
	if app.Asks != nil {
		crash.Go("link", func() { postAsks(ctx, app.Asks, write) })
	}
	if app.State != nil {
		crash.Go("link", func() { postState(ctx, app.State, write) })
	}
	var cmu sync.Mutex
	asked := map[uint64]context.CancelFunc{}
	others := map[remenv.AskKey]context.CancelFunc{}
	for {
		var f remenvv1.ServerFrame
		if err := remenvapi.ReadFrame(br, &f); err != nil {
			return err
		}
		switch k := f.Kind.(type) {
		case *remenvv1.ServerFrame_Error:
			if k.Error.GetMessage() == noAgentWords {
				return nil
			}
			return errors.New(k.Error.GetMessage())
		case *remenvv1.ServerFrame_Hook:
			call := k.Hook
			cctx, cancel := context.WithCancel(ctx)
			cmu.Lock()
			asked[call.GetId()] = cancel
			cmu.Unlock()
			crash.Go("link", func() {
				defer func() {
					cmu.Lock()
					delete(asked, call.GetId())
					cmu.Unlock()
					cancel()
				}()
				body := app.Answer(cctx, call.GetEvent(), call.GetBody())
				err := write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_HookReply{HookReply: &remenvv1.HookReply{Id: call.GetId(), Body: body}}})
				if err != nil && len(body) > 0 && app.Unsent != nil {
					app.Unsent(call.GetEvent())
				}
			})
		case *remenvv1.ServerFrame_Settled:
			cmu.Lock()
			cancel := asked[k.Settled.GetId()]
			cmu.Unlock()
			if cancel != nil {
				cancel()
			}
			if app.Settled != nil {
				app.Settled(k.Settled.GetBy(), k.Settled.GetBody())
			}
		case *remenvv1.ServerFrame_Ask:
			asker, name, ok := remenv.CheckMac(k.Ask.GetAsker(), k.Ask.GetAskerName())
			a, err := remenv.CheckOwnAsk(ownAskOf(k.Ask.GetAsk()))
			if app.Ask == nil || !ok || err != nil || asker == app.Device {
				continue
			}
			key := remenv.AskKey{Asker: asker, ID: a.ID}
			cctx, cancel := context.WithCancel(ctx)
			cmu.Lock()
			if others[key] != nil || len(others) >= maxOthersAsks {
				cmu.Unlock()
				cancel()
				continue
			}
			others[key] = cancel
			cmu.Unlock()
			crash.Go("link", func() {
				defer func() {
					cmu.Lock()
					delete(others, key)
					cmu.Unlock()
					cancel()
				}()
				allow, answered := app.Ask(cctx, asker, name, a)
				if !answered || ctx.Err() == nil && cctx.Err() != nil {
					return
				}
				x := remenv.AnswerLater{Asker: asker, ID: a.ID, Allow: allow}
				if ctx.Err() != nil || write(askAnswerFrame(x)) != nil {
					if app.Later != nil {
						app.Later.Keep(x)
					}
				}
			})
		case *remenvv1.ServerFrame_State:
			st := k.State.GetState()
			if app.StateBy == nil || st != remenv.AgentWorking && st != remenv.AgentAsking && st != remenv.AgentIdle {
				continue
			}
			app.StateBy(st, remenv.MacName(k.State.GetByName()))
		case *remenvv1.ServerFrame_AskAnswered:
			by, byName, ok := remenv.CheckMac(k.AskAnswered.GetBy(), k.AskAnswered.GetByName())
			if app.Answered == nil || !ok || by == app.Device {
				continue
			}
			app.Answered(k.AskAnswered.GetId(), by, byName, k.AskAnswered.GetAllow())
		case *remenvv1.ServerFrame_AskSettled:
			asker, _, ok := remenv.CheckMac(k.AskSettled.GetAsker(), "")
			if !ok {
				continue
			}
			key := remenv.AskKey{Asker: asker, ID: k.AskSettled.GetId()}
			cmu.Lock()
			cancel := others[key]
			cmu.Unlock()
			if cancel == nil {
				continue
			}
			cancel()
			if app.AskSettled != nil {
				out := remenv.CheckOutcome(remenv.AskOutcome(k.AskSettled.GetOutcome()))
				by := ""
				if out != remenv.AskEnded {
					by = remenv.MacName(k.AskSettled.GetByName())
				}
				app.AskSettled(asker, key.ID, by, out)
			}
		}
	}
}

func askAnswerFrame(x remenv.AnswerLater) *remenvv1.ClientFrame {
	return &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_AskAnswer{AskAnswer: &remenvv1.OwnAskAnswer{Asker: x.Asker, Id: x.ID, Allow: x.Allow}}}
}

func postAsks(ctx context.Context, box *remenv.AskBox, write func(*remenvv1.ClientFrame) error) {
	sent := map[uint64]bool{}
	first := true
	for {
		open := box.Open()
		for _, a := range open {
			if !sent[a.ID] {
				if write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_AskPost{AskPost: ownAskFrame(a)}}) != nil {
					return
				}
				sent[a.ID] = true
			}
		}
		for _, e := range box.TakeEnded() {
			delete(sent, e.ID)
			if write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_AskEnd{AskEnd: &remenvv1.OwnAskEnd{Id: e.ID, Outcome: remenvv1.AskOutcome(e.Out)}}}) != nil {
				return
			}
		}
		if first {
			first = false
			ids := make([]uint64, 0, len(open))
			for _, a := range open {
				ids = append(ids, a.ID)
			}
			if write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_AsksOpen{AsksOpen: &remenvv1.OwnAsksOpen{Ids: ids}}}) != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-box.Changed():
		}
	}
}

func postState(ctx context.Context, box *remenv.StateBox, write func(*remenvv1.ClientFrame) error) {
	sent := ""
	for {
		st, changed := box.Now()
		if st != "" && st != sent {
			if write(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_State{State: &remenvv1.AgentState{State: st}}}) != nil {
				return
			}
			sent = st
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
	}
}

func ownAskFrame(x remenv.OwnAsk) *remenvv1.OwnAsk {
	return &remenvv1.OwnAsk{Id: x.ID, Kind: x.Kind, Server: x.Server, Tool: x.Tool, Object: x.Object, Args: x.Args, Why: x.Why}
}

func ownAskOf(f *remenvv1.OwnAsk) remenv.OwnAsk {
	return remenv.OwnAsk{ID: f.GetId(), Kind: f.GetKind(), Server: f.GetServer(), Tool: f.GetTool(), Object: f.GetObject(), Args: f.GetArgs(), Why: f.GetWhy()}
}

const noAgentWords = "no such agent"

func (l Link) AttachTerminal(ctx context.Context, name string, t remenv.Target, rev uint64, id string) (remenv.TermStream, error) {
	c, err := l.SSH.Dial(ctx, name, t, rev)
	if err != nil {
		return nil, err
	}
	return AttachTerminalOn(ctx, c, id, nil)
}

func (l Link) AttachTerminalFront(ctx context.Context, name string, t remenv.Target, rev uint64, id string, front func(remenv.Front)) (remenv.TermStream, error) {
	c, err := l.SSH.Dial(ctx, name, t, rev)
	if err != nil {
		return nil, err
	}
	return AttachTerminalOn(ctx, c, id, front)
}

var _ remenv.FromAttacher = Link{}

func (l Link) AttachTerminalFrom(ctx context.Context, name string, t remenv.Target, rev uint64, id string, from *uint64, front func(remenv.Front)) (remenv.TermStream, error) {
	c, err := l.SSH.Dial(ctx, name, t, rev)
	if err != nil {
		return nil, err
	}
	return CountedAttachOn(ctx, c, id, from, front)
}

func AttachTerminalOn(ctx context.Context, c net.Conn, id string, foreground func(remenv.Front)) (remenv.TermStream, error) {
	return attachOn(ctx, c, &remenvv1.AttachTerminal{TerminalId: id, MovedOn: true, Foreground: foreground != nil}, foreground)
}

func CountedAttachOn(ctx context.Context, c net.Conn, id string, from *uint64, foreground func(remenv.Front)) (remenv.TermStream, error) {
	return attachOn(ctx, c, &remenvv1.AttachTerminal{TerminalId: id, MovedOn: true, Foreground: foreground != nil, From: from, Positions: true}, foreground)
}

func attachOn(ctx context.Context, c net.Conn, at *remenvv1.AttachTerminal, foreground func(remenv.Front)) (remenv.TermStream, error) {
	opened := remenvapi.Opening(ctx, c)
	fail := func(err error) (remenv.TermStream, error) {
		_ = c.Close()
		if cerr := opened(); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	if _, err := c.Write([]byte(remenvapi.StreamMagic)); err != nil {
		return fail(err)
	}
	open := &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Open{Open: &remenvv1.OpenStream{Target: &remenvv1.OpenStream_Terminal{Terminal: at}}}}
	if err := remenvapi.WriteFrame(c, open); err != nil {
		return fail(err)
	}
	s := &termStream{c: c, r: bufio.NewReader(c), foreground: foreground}
	var f remenvv1.ServerFrame
	if err := remenvapi.ReadFrame(s.r, &f); err != nil {
		return fail(err)
	}
	if e := f.GetError(); e != nil {
		return fail(errors.New(e.GetMessage()))
	}
	if err := opened(); err != nil {
		return fail(err)
	}
	s.replay = f.GetOpened().GetReplay()
	if f.GetOpened().Start != nil {
		s.start, s.counted = f.GetOpened().GetStart(), true
	}
	return s, nil
}

type termStream struct {
	c          net.Conn
	r          *bufio.Reader
	mu         sync.Mutex
	replay     bool
	foreground func(remenv.Front)
	start      uint64
	counted    bool
}

func (s *termStream) Start() (uint64, bool) { return s.start, s.counted }

func (s *termStream) Recv() ([]byte, bool, int, error) {
	if s.replay {
		s.replay = false
		return nil, false, 0, remenv.ErrTermReplay
	}
	for {
		var f remenvv1.ServerFrame
		if err := remenvapi.ReadFrame(s.r, &f); err != nil {
			return nil, false, 0, err
		}
		switch k := f.Kind.(type) {
		case *remenvv1.ServerFrame_Output:
			return k.Output, false, 0, nil
		case *remenvv1.ServerFrame_MovedOn:
			return nil, false, 0, remenv.ErrTermMovedOnBy{Skipped: k.MovedOn.GetSkipped()}
		case *remenvv1.ServerFrame_Modes:
			return nil, false, 0, remenv.ErrTermModes{VT: k.Modes}
		case *remenvv1.ServerFrame_ReplayEnded:
			return nil, false, 0, remenv.ErrTermLive
		case *remenvv1.ServerFrame_ReplaySize:
			if c, r := int(k.ReplaySize.GetCols()), int(k.ReplaySize.GetRows()); c > 0 && r > 0 {
				return nil, false, 0, remenv.ErrTermReplaySize{Cols: c, Rows: r}
			}
		case *remenvv1.ServerFrame_Foreground:
			if s.foreground != nil {
				fg := k.Foreground
				s.foreground(remenv.Front{Argv: fg.GetArgv(), PID: int(fg.GetPid()), Program: int(fg.GetProgramPid()), Cwd: fg.GetCwd(), Password: fg.GetPasswordPrompt(), PasswordKnown: fg.PasswordPrompt != nil})
			}
		case *remenvv1.ServerFrame_Exited:
			return nil, true, int(k.Exited.GetCode()), nil
		case *remenvv1.ServerFrame_Error:
			return nil, false, 0, errors.New(k.Error.GetMessage())
		}
	}
}

func (s *termStream) send(f *remenvv1.ClientFrame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return remenvapi.WriteFrame(s.c, f)
}

func (s *termStream) Input(b []byte) error {
	return s.send(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Input{Input: b}})
}

func (s *termStream) Resize(cols, rows int) error {
	return s.send(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Resize{Resize: &remenvv1.Size{Cols: uint32(max(cols, 1)), Rows: uint32(max(rows, 1))}}})
}

func (s *termStream) Close() error {
	_ = s.send(&remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Close{Close: &remenvv1.CloseStream{}}})
	return s.c.Close()
}

func (a *api) Hello(ctx context.Context) (remenv.Hello, error) {
	r, err := remenvv1.NewSessionClient(a.cc).Hello(ctx, &remenvv1.HelloRequest{Major: remenvapi.Major, Build: "bento", Client: a.client})
	if err != nil {
		return remenv.Hello{}, err
	}
	return remenv.Hello{
		Majors: r.GetMajors(), Revision: r.GetServer().GetRevision(), Version: remenvapi.ServerVersion(r.GetServer()), SHA256: r.GetServer().GetSha256(),
		Capabilities: r.GetCapabilities(), InstallID: r.GetInstallId(), BootID: r.GetBootId(),
		Started: r.GetStarted().AsTime(), Account: r.GetAccount(),
	}, nil
}

func (a *api) ListAgents(ctx context.Context) ([]remenv.RemEnvAgent, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).List(ctx, &remenvv1.ListAgentsRequest{})
	if err != nil {
		return nil, err
	}
	out := make([]remenv.RemEnvAgent, 0, min(len(r.GetAgents()), remenv.MaxListedAgents))
	for _, g := range r.GetAgents() {
		if len(out) == remenv.MaxListedAgents {
			break
		}
		out = append(out, remenv.RemEnvAgent{TerminalID: g.GetTerminalId(), Device: g.GetDevice().GetId(), DeviceName: g.GetDevice().GetName(), Agent: g.GetAgent(), SignIn: g.GetSignIn(),
			WorktreeDir: g.GetWorktreeDir(), Branch: g.GetBranch(), Origin: g.GetOrigin(), Status: g.GetStatus(), StateFrom: g.GetStateFrom(), StateAway: g.GetStateAway()})
	}
	return out, nil
}

func (a *api) Stats(ctx context.Context, docker remenv.DockerAnswer) (remenv.Stats, error) {
	r, err := remenvv1.NewRemEnvClient(a.cc).Stats(ctx, &remenvv1.StatsRequest{Docker: string(docker), Device: a.dev()})
	if err != nil {
		return remenv.Stats{}, err
	}
	return remenv.Stats{
		ServerMemory: int64(r.GetServerMemory()), Agents: int(r.GetAgents()), Load: r.GetLoad(), Cores: int(r.GetCores()),
		MemoryTotal: int64(r.GetMemoryTotal()), MemoryAvailable: int64(r.GetMemoryAvailable()), Started: r.GetStarted().AsTime(),
		DiskFree: int64(r.GetDiskFree()), DiskTotal: int64(r.GetDiskTotal()),
		OwnAgents: int(r.GetOwnAgents()), OtherDevices: r.GetOtherDevices(),
	}, nil
}

func (a *api) Listening(ctx context.Context) ([]remenv.Listener, error) {
	r, err := remenvv1.NewRemEnvClient(a.cc).Listening(ctx, &remenvv1.ListeningRequest{})
	if err != nil {
		return nil, err
	}
	var out []remenv.Listener
	for _, l := range r.GetListeners() {
		out = append(out, remenv.Listener{Port: l.GetPort(), Address: l.GetAddress(), Protocol: l.GetProtocol(), Program: l.GetProgram(), UID: l.GetUid()})
	}
	return out, nil
}

func progressStream(recv func() (*remenvv1.Progress, error), progress func(remenv.Progress)) error {
	for {
		p, err := recv()
		if errors.Is(err, io.EOF) {
			return errors.New("bento's server ended the call without its end")
		}
		if err != nil {
			return err
		}
		if p.GetFinished() {
			if p.GetFailed() != "" {
				return errors.New(p.GetFailed())
			}
			return nil
		}
		progress(remenv.Progress{Step: p.GetStep(), Text: p.GetText(), Done: int64(p.GetDone()), Total: int64(p.GetTotal())})
	}
}

func (a *api) InstallDocker(ctx context.Context, version string, progress func(remenv.Progress)) error {
	s, err := remenvv1.NewRemEnvClient(a.cc).InstallDocker(ctx, &remenvv1.InstallDockerRequest{Version: version})
	if err != nil {
		return err
	}
	return progressStream(s.Recv, progress)
}

func (a *api) AddWorktree(ctx context.Context, w remenv.WorktreeSpec, progress func(remenv.Progress)) error {
	r := &remenvv1.AddWorktreeRequest{Origin: w.Origin, RepoDir: w.RepoDir, WorktreeDir: w.WorktreeDir, Branch: w.Branch, Base: w.Base, Seed: w.Seed,
		Start: w.Start, StartSeed: w.StartSeed, Existing: w.Existing}
	var s interface {
		Recv() (*remenvv1.Progress, error)
	}
	var err error
	if w.From() {
		s, err = remenvv1.NewGitClient(a.cc).AddWorktreeFrom(ctx, r)
	} else {
		s, err = remenvv1.NewGitClient(a.cc).AddWorktree(ctx, r)
	}
	if err != nil {
		return err
	}
	return serverWords(progressStream(s.Recv, progress))
}

func serverWords(err error) error { return statusWords(err) }

func (a *api) PrepareImage(ctx context.Context, tag, dockerfile string, docker remenv.DockerAnswer, progress func(remenv.Progress)) error {
	s, err := remenvv1.NewAgentsClient(a.cc).PrepareImage(ctx, &remenvv1.PrepareImageRequest{Tag: tag, Dockerfile: dockerfile, Docker: string(docker)})
	if err != nil {
		return err
	}
	var printed string
	err = progressStream(s.Recv, func(p remenv.Progress) {
		if printed += p.Text + "\n"; len(printed) > 2*remenv.MaxOutput {
			printed = remenv.KeptOutput(printed)
		}
		progress(p)
	})
	if status.Code(err) == codes.Aborted {
		return remenv.NoDocker(status.Convert(err).Message())
	}
	if status.Code(err) == codes.FailedPrecondition {
		return buildFailed(tag, status.Convert(err).Message(), printed)
	}
	return serverWords(err)
}

func buildFailed(tag, msg, printed string) error {
	line, ours := strings.CutPrefix(msg, "building "+tag+": ")
	if !ours {
		_, line, ours = strings.Cut(msg, " didn't build. docker said: ")
	}
	if !ours && !strings.Contains(msg, " didn't build. docker ") {
		return &remenv.Failed{Sentence: remenv.Capital(msg), Output: remenv.KeptOutput(printed)}
	}
	f := remenv.FailedBy(remenv.Capital(remenv.ImageName(tag))+" didn't build.", "docker", printed, nil)
	if f.Line == "" {
		f.Line = remenv.Line(said.Why(line), remenv.MaxDetail)
	}
	if f.Line != "" {
		return f
	}
	if _, ended, ok := strings.Cut(msg, " didn't build. docker "); ok {
		f.Ended = "it " + strings.TrimSuffix(ended, " and said nothing.")
	} else {
		f.Ended = said.Of(errors.New(line))
	}
	return f
}

func (a *api) InstallTools(ctx context.Context, in remenv.ToolsInstall, progress func(remenv.Progress)) error {
	s, err := remenvv1.NewAgentsClient(a.cc).InstallTools(ctx, &remenvv1.InstallToolsRequest{Docker: string(in.Docker), Image: in.Image, Lock: in.Lock, Names: in.Names, Frozen: in.Frozen, Scripts: in.Scripts})
	if err != nil {
		return err
	}
	if err := progressStream(s.Recv, progress); err != nil {
		if st, ok := status.FromError(err); ok {
			if st.Code() == codes.NotFound {
				var names []string
				for _, n := range strings.Split(st.Message(), ",") {
					if n = strings.TrimSpace(n); n != "" && len(names) < 64 {
						names = append(names, n)
					}
				}
				return &remenv.ToolsToSend{Names: names}
			}
			return serverWords(err)
		}
		return err
	}
	return nil
}

func (a *api) PutToolFile(ctx context.Context, tool, version, sum string, file io.Reader, size int64) error {
	st, err := remenvv1.NewAgentsClient(a.cc).PutToolFile(ctx)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	first := true
	for {
		k, rerr := io.ReadFull(file, buf)
		if k > 0 || first {
			c := &remenvv1.ToolFileChunk{Data: buf[:k]}
			if first {
				c.Tool, c.Version, c.Sha256 = tool, version, sum
				first = false
			}
			if err := st.Send(c); err != nil {
				return err
			}
		}
		if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if _, err := st.CloseAndRecv(); err != nil {
		return serverWords(err)
	}
	return nil
}

func (a *api) StartAgent(ctx context.Context, sp remenv.AgentSpec) (string, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).Start(ctx, &remenvv1.StartAgentRequest{WorktreeDir: sp.WorktreeDir, Image: sp.Image,
		ClaudeVersion: sp.ClaudeVersion, ClaudeSha256: sp.ClaudeSHA256, CodexVersion: sp.CodexVersion, CodexSha256: sp.CodexSHA256, CodexHelperSha256: sp.CodexHelperSHA256, Args: sp.Args, Docker: string(sp.Docker), ImageUser: sp.ImageUser,
		Cols: uint32(max(sp.Cols, 1)), Rows: uint32(max(sp.Rows, 1)), Volume: sp.Volume, ClaudeJson: sp.ClaudeJSON,
		Git: sp.Git, NoNetwork: sp.NoNetwork, MemoryMb: uint32(max(sp.MemoryMB, 0)), Cpus: sp.CPUs, RepoDir: sp.RepoDir,
		Device: a.dev(), StartId: sp.StartID, Network: netRule(sp.Network), Account: agentAccount(sp.Account), ToolsPort: sp.ToolsPort, Providers: providers(sp.Providers),
		Agent: sp.Agent, OpencodeVersion: sp.OpencodeVersion, OpencodeSha256: sp.OpencodeSHA256, OpencodeConfig: sp.OpencodeConfig, OpencodePassword: sp.OpencodePassword, OpencodeSignIn: sp.OpencodeSignIn, OpencodeAccount: sp.OpencodeAccount, CodexSettings: sp.CodexSettings, SettingsJson: sp.SettingsJSON, McpConfigJson: sp.MCPConfigJSON,
		ToolsLock: sp.ToolsLock, Tools: sp.Tools, Env: sp.Env, Shell: sp.Shell, Setup: sp.Setup, OauthAccount: sp.OAuthAccount})
	if status.Code(err) == codes.NotFound && sp.Agent == "opencode" {
		return "", fmt.Errorf("%w: %s", remenv.ErrNoOpencode, status.Convert(err).Message())
	}
	if status.Code(err) == codes.NotFound {
		return "", fmt.Errorf("%w: %s", remenv.ErrNoClaude, status.Convert(err).Message())
	}
	if err != nil {
		return "", serverWords(err)
	}
	return r.GetTerminalId(), nil
}

func (a *api) RemoveDocker(ctx context.Context, progress func(remenv.Progress)) error {
	s, err := remenvv1.NewRemEnvClient(a.cc).RemoveDocker(ctx, &remenvv1.RemoveDockerRequest{})
	if err != nil {
		return err
	}
	return progressStream(s.Recv, progress)
}

func (a *api) Probe(ctx context.Context, dir, imageUser string, docker remenv.DockerAnswer, step func(remenv.ProbeStep)) error {
	s, err := remenvv1.NewRemEnvClient(a.cc).Probe(ctx, &remenvv1.ProbeRequest{Dir: dir, ImageUser: imageUser, Docker: string(docker)})
	if err != nil {
		return err
	}
	for {
		p, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return errors.New("the probe ended without its end")
		}
		if err != nil {
			return err
		}
		ps := remenv.ProbeStep{ID: p.GetStep(), Text: p.GetText(), OK: p.GetOk(), Failed: p.GetFailed(), SandboxUID: p.GetSandboxUid(), Took: time.Duration(p.GetTookMs()) * time.Millisecond, Finished: p.GetFinished()}
		step(ps)
		if ps.Finished {
			return ps.Err()
		}
	}
}

func (a *api) StopServer(ctx context.Context) error {
	_, err := remenvv1.NewRemEnvClient(a.cc).Stop(ctx, &remenvv1.StopRequest{})
	return err
}

func (a *api) TakeBack(ctx context.Context, device string) (int, error) {
	r, err := remenvv1.NewAccountsClient(a.cc).TakeBack(ctx, &remenvv1.TokenStateRequest{Device: &remenvv1.Device{Id: device}, By: a.dev()})
	return int(r.GetNotEnded()), takeBackErr(err)
}

func (a *api) LetBack(ctx context.Context, device string) error {
	_, err := remenvv1.NewAccountsClient(a.cc).LetBack(ctx, &remenvv1.TokenStateRequest{Device: &remenvv1.Device{Id: device}, By: a.dev()})
	return takeBackErr(err)
}

func (a *api) TakenBack(ctx context.Context) ([]remenv.TakenMac, error) {
	r, err := remenvv1.NewAccountsClient(a.cc).TakenBackList(ctx, &remenvv1.TakenBackRequest{})
	if err := takeBackErr(err); err != nil {
		return nil, err
	}
	var out []remenv.TakenMac
	by := r.GetBy()
	for i, d := range r.GetDevices() {
		m := remenv.TakenMac{Device: d.GetId(), Name: d.GetName()}
		if i < len(by) {
			m.By = by[i].GetName()
		}
		out = append(out, m)
	}
	return out, nil
}

func takeBackErr(err error) error {
	if status.Code(err) == codes.Unimplemented {
		return remenv.ErrNoTakeBack
	}
	if err != nil {
		return serverWords(err)
	}
	return nil
}

func (a *api) PutKey(ctx context.Context, k remenv.RemEnvKey) error {
	req := &remenvv1.PutKeyRequest{Device: a.dev(), Account: k.Account, Kind: k.Kind, Agent: k.Agent, Key: k.Key, GatewayUrl: k.GatewayURL,
		RefreshToken: k.Refresh, IdToken: k.IDToken, AccountId: k.AccountID}
	if !k.LastRefresh.IsZero() {
		req.LastRefresh = timestamppb.New(k.LastRefresh)
	}
	if !k.Expires.IsZero() {
		req.Expires = timestamppb.New(k.Expires)
	}
	_, err := remenvv1.NewAccountsClient(a.cc).PutKey(ctx, req)
	if status.Code(err) == codes.Unimplemented {
		return remenv.ErrNoKeys
	}
	if err != nil {
		return serverWords(err)
	}
	return nil
}

func (a *api) ForgetKey(ctx context.Context, account string) (bool, error) {
	r, err := remenvv1.NewAccountsClient(a.cc).ForgetKey(ctx, &remenvv1.KeyRequest{Device: a.dev(), Account: account})
	if status.Code(err) == codes.Unimplemented {
		return false, remenv.ErrNoKeys
	}
	return r.GetRevoked(), err
}

func (a *api) WatchUsage(ctx context.Context, each func(remenv.UsageReport)) error {
	st, err := remenvv1.NewAccountsClient(a.cc).WatchUsage(ctx, &remenvv1.UsageFrom{Device: a.dev(), Totals: true})
	if err != nil {
		return err
	}
	for {
		r, err := st.Recv()
		if status.Code(err) == codes.Unimplemented {
			return remenv.ErrNoUsage
		}
		if err != nil {
			return err
		}
		u := remenv.UsageReport{Seq: r.GetSeq(), TerminalID: r.GetTerminalId(), Account: r.GetAccount(), Model: r.GetModel(),
			Input: r.GetInput(), Output: r.GetOutput(), CacheRead: r.GetCacheRead(), CacheWrite: r.GetCacheWrite(), Cost: r.GetCost(),
			Failed: r.GetFailed(), Unread: r.GetUnread(), At: r.GetAt().AsTime(), Lost: r.GetLost(),
			Answers: r.GetAnswers(), FailedAnswers: r.GetFailedAnswers(), Org: remenv.Line(r.GetOrg(), 128), Refused: r.GetRefused(),
			Hold: remenv.HoldWord(r.GetHold())}
		for _, l := range r.GetLimits() {
			u.Limits = append(u.Limits, remenv.RemEnvLimit{Kind: l.GetKind(), Scope: l.GetScope(), Percent: l.GetPercent(), ResetsAt: l.GetResetsAt().AsTime()})
		}
		each(u)
	}
}

func (a *api) TakeUsage(ctx context.Context, seq uint64) error {
	_, err := remenvv1.NewAccountsClient(a.cc).TakeUsage(ctx, &remenvv1.UsageFrom{Device: a.dev(), After: seq})
	if status.Code(err) == codes.Unimplemented {
		return remenv.ErrNoUsage
	}
	return err
}

func (a *api) SetAllowance(ctx context.Context, al remenv.Allowance) error {
	_, err := remenvv1.NewAccountsClient(a.cc).SetAllowance(ctx, &remenvv1.Allowance{Device: a.dev(), TerminalId: al.TerminalID, Held: al.Held, Sentence: al.Sentence,
		Limitless: al.Limitless, Left: al.Left, AtLimit: al.AtLimit, Ended: al.Ended})
	if status.Code(err) == codes.Unimplemented {
		return remenv.ErrNoUsage
	}
	if err != nil {
		return serverWords(err)
	}
	return nil
}

func (a *api) WatchKeys(ctx context.Context, each func(remenv.KeyRenewed)) error {
	st, err := remenvv1.NewAccountsClient(a.cc).WatchKeys(ctx, &remenvv1.TokenStateRequest{Device: a.dev()})
	if err != nil {
		return err
	}
	for {
		r, err := st.Recv()
		if status.Code(err) == codes.Unimplemented {
			return remenv.ErrNoKeys
		}
		if err != nil {
			return err
		}
		k := remenv.KeyRenewed{Account: r.GetAccount(), Access: r.GetAccessToken(), Refresh: r.GetRefreshToken(), IDToken: r.GetIdToken(), Gone: r.GetGone()}
		if r.GetLastRefresh() != nil {
			k.LastRefresh = r.GetLastRefresh().AsTime()
		}
		if r.GetExpires() != nil {
			k.Expires = r.GetExpires().AsTime()
		}
		each(k)
	}
}

func (a *api) HeldKeys(ctx context.Context) ([]string, error) {
	r, err := remenvv1.NewAccountsClient(a.cc).HeldKeys(ctx, &remenvv1.TokenStateRequest{Device: a.dev()})
	if status.Code(err) == codes.Unimplemented {
		return nil, remenv.ErrNoKeys
	}
	if err != nil {
		return nil, err
	}
	return r.GetAccounts(), nil
}

func fileErr(err error) error {
	switch status.Code(err) {
	case codes.OK:
		return nil
	case codes.NotFound:
		return fmt.Errorf("%s: %w", status.Convert(err).Message(), fs.ErrNotExist)
	case codes.AlreadyExists:
		return fmt.Errorf("%s: %w", status.Convert(err).Message(), fs.ErrExist)
	case codes.PermissionDenied:
		if out, ok := outsideOf(status.Convert(err)); ok {
			return out
		}
		return fmt.Errorf("%s: %w", status.Convert(err).Message(), fs.ErrPermission)
	}
	return err
}

func outsideOf(st *status.Status) (*remenv.OutsideError, bool) {
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == remenv.OutsideReason {
			if out, ok := remenv.OutsideOf(st.Message()); ok {
				return out, true
			}
			return &remenv.OutsideError{Path: st.Message()}, true
		}
	}
	return remenv.OutsideOf(st.Message())
}

func fileInfoOf(fi *remenvv1.FileInfo) remenv.FileInfo {
	return remenv.FileInfo{Name: fi.GetName(), Size: fi.GetSize(), Mode: fs.FileMode(fi.GetMode()), ModTime: time.Unix(0, fi.GetMtimeUnixNano()), LinkTarget: fi.GetLinkTarget(), ID: fi.GetId()}
}

func (a *api) ReadFile(ctx context.Context, path string) ([]byte, error) {
	r, err := remenvv1.NewFilesClient(a.cc).Read(ctx, &remenvv1.FilePath{Path: path})
	if err != nil {
		return nil, fileErr(err)
	}
	return r.GetData(), nil
}

func (a *api) WriteFile(ctx context.Context, path string, data []byte, mode fs.FileMode) error {
	_, err := remenvv1.NewFilesClient(a.cc).Write(ctx, &remenvv1.WriteFileRequest{Path: path, Data: data, Mode: uint32(mode.Perm())})
	return fileErr(err)
}

func (a *api) WriteFileCompressed(ctx context.Context, path string, data []byte, mode fs.FileMode) (int64, error) {
	buf := gzipped(data)
	_, err := remenvv1.NewFilesClient(a.cc).WriteCompressed(ctx, &remenvv1.WriteFileRequest{Path: path, Data: buf.Bytes(), Mode: uint32(mode.Perm())})
	if status.Code(err) == codes.Unimplemented {
		return int64(len(data)), a.WriteFile(ctx, path, data, mode)
	}
	return int64(buf.Len()), fileErr(err)
}

func (a *api) StatFile(ctx context.Context, path string, lstat bool) (remenv.FileInfo, error) {
	r, err := remenvv1.NewFilesClient(a.cc).Stat(ctx, &remenvv1.StatRequest{Path: path, Lstat: lstat})
	if err != nil {
		return remenv.FileInfo{}, fileErr(err)
	}
	return fileInfoOf(r), nil
}

func (a *api) ListDir(ctx context.Context, path string) ([]remenv.FileInfo, error) {
	r, err := remenvv1.NewFilesClient(a.cc).List(ctx, &remenvv1.FilePath{Path: path})
	if err != nil {
		return nil, fileErr(err)
	}
	out := make([]remenv.FileInfo, 0, len(r.GetEntries()))
	for _, e := range r.GetEntries() {
		out = append(out, fileInfoOf(e))
	}
	return out, nil
}

func (a *api) MakeDir(ctx context.Context, path string) error {
	_, err := remenvv1.NewFilesClient(a.cc).MakeDir(ctx, &remenvv1.FilePath{Path: path})
	return fileErr(err)
}

func (a *api) RemoveFile(ctx context.Context, path string, all bool) error {
	_, err := remenvv1.NewFilesClient(a.cc).Remove(ctx, &remenvv1.RemoveFileRequest{Path: path, All: all})
	return fileErr(err)
}

func (a *api) RemoveNoFollow(ctx context.Context, dir, rel string) error {
	_, err := remenvv1.NewFilesClient(a.cc).RemoveNoFollow(ctx, &remenvv1.RemoveNoFollowRequest{Dir: dir, Rel: rel})
	if status.Code(err) == codes.Unimplemented {
		return remenv.ErrNoRemoveNoFollow
	}
	return fileErr(err)
}

func (a *api) Fenced(ctx context.Context, c remenv.FencedCall) (remenv.FencedResult, error) {
	req := &remenvv1.FencedRequest{Dir: c.Dir, Deny: c.Deny, Op: string(c.Op), Name: c.Name, To: c.To, Mode: uint32(c.Mode.Perm())}
	if c.Op == remenv.FencedWrite {
		req.Data = gzipped(c.Data).Bytes()
	}
	r, err := remenvv1.NewFilesClient(a.cc).Fenced(ctx, req)
	if status.Code(err) == codes.Unimplemented {
		return remenv.FencedResult{}, remenv.ErrNoFenced
	}
	if err != nil {
		if fencedRefusal(status.Convert(err)) {
			return remenv.FencedResult{}, fmt.Errorf("%s: %w", status.Convert(err).Message(), files.ErrFenced)
		}
		return remenv.FencedResult{}, fileErr(err)
	}
	out := remenv.FencedResult{Data: r.GetData(), Link: r.GetLink()}
	if r.GetInfo() != nil {
		out.Info = fileInfoOf(r.GetInfo())
	}
	for _, e := range r.GetEntries() {
		out.Entries = append(out.Entries, fileInfoOf(e))
	}
	return out, nil
}

func fencedRefusal(st *status.Status) bool {
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == remenv.FencedReason {
			return true
		}
	}
	return false
}

func (a *api) RenameFile(ctx context.Context, from, to string) error {
	_, err := remenvv1.NewFilesClient(a.cc).Rename(ctx, &remenvv1.RenameFileRequest{From: from, To: to})
	return fileErr(err)
}

func (l Link) GitArgv(name string, t remenv.Target, rev uint64, req remenv.GitRequest) (string, []string, []string, error) {
	word, err := req.Encode()
	if err != nil {
		return "", nil, nil, err
	}
	return l.SSH.BatchArgv(t, "~/"+remenv.ProgramPath(rev), "git", word)
}

const readPiece = 8 << 20

func (a *api) ReadFileAt(ctx context.Context, path string, offset int64) ([]byte, int64, error) {
	req := &remenvv1.FilePath{Path: path, Offset: offset}
	if offset == 0 && a.rev >= remenvapi.ReadPieceSince {
		req.Most = readPiece
	}
	r, err := remenvv1.NewFilesClient(a.cc).Read(ctx, req)
	if err != nil {
		return nil, 0, fileErr(err)
	}
	return r.GetData(), r.GetInfo().GetSize(), nil
}

func (a *api) ReadFilePiece(ctx context.Context, path string, offset, most int64) ([]byte, int64, error) {
	r, err := remenvv1.NewFilesClient(a.cc).Read(ctx, &remenvv1.FilePath{Path: path, Offset: offset, Most: most})
	if err != nil {
		return nil, 0, fileErr(err)
	}
	return r.GetData(), r.GetInfo().GetSize(), nil
}

func (a *api) AgentConfig(ctx context.Context, name string) (string, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).ConfigFolder(ctx, &remenvv1.ConfigFolderRequest{Name: name})
	if err != nil {
		return "", serverWords(err)
	}
	return r.GetPath(), nil
}

func (a *api) AgentConfigs(ctx context.Context) ([]string, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).ConfigFolders(ctx, &remenvv1.ConfigFoldersRequest{})
	if status.Code(err) == codes.Unimplemented {
		return nil, remenv.ErrNoAgentConfigs
	}
	if err != nil {
		return nil, serverWords(err)
	}
	return r.GetNames(), nil
}

func (a *api) RunGit(ctx context.Context, r remenv.GitRequest, stdin []byte) (remenv.GitResult, error) {
	s, err := remenvv1.NewGitClient(a.cc).Run(ctx, &remenvv1.GitRunRequest{Dir: r.Dir, Args: r.Args, Env: r.Env, Prefix: r.Prefix, Stdin: stdin})
	if err != nil {
		return remenv.GitResult{}, gitRunErr(err)
	}
	var res remenv.GitResult
	var written int64
	for {
		m, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return res, errors.New("bento's server ended the git without its exit code")
		}
		if err != nil {
			return res, gitRunErr(err)
		}
		if written+int64(len(res.Stdout)+len(m.GetStdout())) > remenv.MaxGitOutput || len(res.Stderr)+len(m.GetStderr()) > remenv.MaxGitOutput {
			return remenv.GitResult{}, fmt.Errorf("a git in the remote environment wrote more than %d MiB", remenv.MaxGitOutput>>20)
		}
		if r.Stdout != nil {
			if _, err := r.Stdout.Write(m.GetStdout()); err != nil {
				return remenv.GitResult{}, err
			}
			written += int64(len(m.GetStdout()))
		} else {
			res.Stdout = append(res.Stdout, m.GetStdout()...)
		}
		res.Stderr = append(res.Stderr, m.GetStderr()...)
		if m.GetExited() {
			res.Code = int(m.GetCode())
			return res, nil
		}
	}
}

func gitRunErr(err error) error {
	if status.Code(err) == codes.Unimplemented {
		return remenv.ErrNoGitRun
	}
	return err
}

func (a *api) Watch(ctx context.Context, roots []string, batch func([]remenv.WatchEvent)) error {
	s, err := remenvv1.NewFilesClient(a.cc).Watch(ctx, &remenvv1.WatchRequest{Roots: roots})
	if err != nil {
		return err
	}
	for {
		b, err := s.Recv()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		evs := make([]remenv.WatchEvent, 0, len(b.GetEvents()))
		for _, ev := range b.GetEvents() {
			evs = append(evs, remenv.WatchEvent{Path: ev.GetPath(), Op: ev.GetOp()})
		}
		batch(evs)
	}
}

func (a *api) ReadMany(ctx context.Context, paths []string, maxSize int64) ([]remenv.ManyFile, error) {
	s, err := remenvv1.NewFilesClient(a.cc).ReadMany(ctx, &remenvv1.ReadManyRequest{Paths: paths, MaxSize: maxSize})
	if err != nil {
		return nil, readManyErr(err)
	}
	out := make([]remenv.ManyFile, 0, len(paths))
	for {
		m, err := s.Recv()
		if errors.Is(err, io.EOF) {
			if len(out) != len(paths) {
				return out, errors.New("bento's server ended the read before its last file")
			}
			return out, nil
		}
		if err != nil {
			return out, readManyErr(err)
		}
		f := remenv.ManyFile{Path: m.GetPath(), Data: m.GetData(), TooLarge: m.GetTooLarge()}
		if m.GetInfo() != nil {
			f.Info = fileInfoOf(m.GetInfo())
		}
		switch {
		case m.GetError() == "":
		case m.GetNotExist():
			f.Err = fmt.Errorf("%s: %w", m.GetError(), fs.ErrNotExist)
		case m.GetNotAllowed():
			f.Err = fmt.Errorf("%s: %w", m.GetError(), fs.ErrPermission)
		default:
			f.Err = errors.New(m.GetError())
		}
		out = append(out, f)
	}
}

func readManyErr(err error) error {
	if status.Code(err) == codes.Unimplemented {
		return remenv.ErrNoReadMany
	}
	return err
}

func (a *api) AgentPorts(ctx context.Context, id string) ([]forward.Listening, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).Ports(ctx, &remenvv1.PortsRequest{TerminalId: id})
	if err != nil {
		return nil, err
	}
	return listeningOf(r), nil
}

func (a *api) AgentProcesses(ctx context.Context, id string) ([]remenv.AgentProc, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).Processes(ctx, &remenvv1.ProcessesRequest{TerminalId: id})
	if status.Code(err) == codes.Unimplemented {
		return nil, remenv.ErrNoProcesses
	}
	if err != nil {
		return nil, err
	}
	return agentProcsOf(r, time.Now()), nil
}

func agentProcsOf(r *remenvv1.ProcessesReply, now time.Time) []remenv.AgentProc {
	var out []remenv.AgentProc
	for _, p := range r.GetProcesses() {
		out = append(out, remenv.AgentProc{Pid: int(p.GetPid()), Parent: int(p.GetParent()),
			Started: now.Add(-time.Duration(p.GetElapsedSeconds()) * time.Second), Args: p.GetArgs()})
	}
	return out
}

func listeningOf(r *remenvv1.PortsReply) []forward.Listening {
	var out []forward.Listening
	seen := map[uint32]bool{}
	for _, l := range r.GetListening() {
		if p := l.GetPort(); p > 0 && p < 65536 && !seen[p] {
			seen[p] = true
			out = append(out, forward.Listening{Port: int(p), Program: forward.CleanProgram(l.GetProgram())})
		}
	}
	for _, p := range r.GetPorts() {
		if p > 0 && p < 65536 && !seen[p] {
			seen[p] = true
			out = append(out, forward.Listening{Port: int(p)})
		}
	}
	slices.SortFunc(out, func(a, b forward.Listening) int { return a.Port - b.Port })
	return out
}

func (l Link) AttachPort(ctx context.Context, name string, t remenv.Target, rev uint64, id string, port uint32) (io.ReadWriteCloser, error) {
	c, err := l.SSH.Dial(ctx, name, t, rev)
	if err != nil {
		return nil, err
	}
	return attachPortOn(ctx, c, id, port)
}

func attachPortOn(ctx context.Context, c net.Conn, id string, port uint32) (io.ReadWriteCloser, error) {
	opened := remenvapi.Opening(ctx, c)
	fail := func(err error) (io.ReadWriteCloser, error) {
		_ = c.Close()
		if cerr := opened(); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	if _, err := c.Write([]byte(remenvapi.StreamMagic)); err != nil {
		return fail(err)
	}
	open := &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Open{Open: &remenvv1.OpenStream{Target: &remenvv1.OpenStream_Port{Port: &remenvv1.AttachPort{TerminalId: id, Port: port}}}}}
	if err := remenvapi.WriteFrame(c, open); err != nil {
		return fail(err)
	}
	r := bufio.NewReader(c)
	var f remenvv1.ServerFrame
	if err := remenvapi.ReadFrame(r, &f); err != nil {
		return fail(err)
	}
	if e := f.GetError(); e != nil {
		if e.GetMessage() == remenvapi.OwnPortRefused {
			return fail(forward.ErrOwnPort)
		}
		return fail(errors.New(e.GetMessage()))
	}
	if err := opened(); err != nil {
		return fail(err)
	}
	return &portStream{c: c, r: r}, nil
}

type portStream struct {
	c    net.Conn
	r    *bufio.Reader
	mu   sync.Mutex
	left []byte
}

func (p *portStream) Read(b []byte) (int, error) {
	for len(p.left) == 0 {
		var f remenvv1.ServerFrame
		if err := remenvapi.ReadFrame(p.r, &f); err != nil {
			return 0, err
		}
		switch {
		case f.GetExited() != nil, f.GetError() != nil:
			return 0, io.EOF
		}
		p.left = f.GetOutput()
	}
	n := copy(b, p.left)
	p.left = p.left[n:]
	return n, nil
}

func (p *portStream) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := remenvapi.WriteFrame(p.c, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Input{Input: b}}); err != nil {
		return 0, err
	}
	return len(b), nil
}

func (p *portStream) Close() error {
	p.mu.Lock()
	_ = remenvapi.WriteFrame(p.c, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Close{Close: &remenvv1.CloseStream{}}})
	p.mu.Unlock()
	return p.c.Close()
}

func agentAccount(a *remenv.AgentAccount) *remenvv1.AgentAccount {
	if a == nil {
		return nil
	}
	return &remenvv1.AgentAccount{Id: a.ID, Kind: a.Kind, Opus: a.Opus, Sonnet: a.Sonnet, Haiku: a.Haiku, Agent: a.Agent}
}

func providers(ps []remenv.ProviderAccount) []*remenvv1.ProviderAccount {
	var out []*remenvv1.ProviderAccount
	for _, p := range ps {
		out = append(out, &remenvv1.ProviderAccount{Provider: p.Provider, Account: agentAccount(p.Account), Models: p.Models})
	}
	return out
}

func netRule(r *remenv.NetRule) *remenvv1.NetworkRule {
	if r == nil {
		return nil
	}
	return &remenvv1.NetworkRule{Mode: r.Mode, Allow: r.Allow}
}

func (a *api) VerifyIsolation(ctx context.Context, sp remenv.AgentSpec) ([]remenv.IsolationCheck, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).Verify(ctx, &remenvv1.VerifyRequest{WorktreeDir: sp.WorktreeDir, Image: sp.Image, ImageUser: sp.ImageUser,
		Docker: string(sp.Docker), Git: sp.Git, NoNetwork: sp.NoNetwork, RepoDir: sp.RepoDir, Network: netRule(sp.Network)})
	if err != nil {
		return nil, serverWords(err)
	}
	var out []remenv.IsolationCheck
	for _, c := range r.GetChecks() {
		out = append(out, remenv.IsolationCheck{Name: c.GetName(), Detail: c.GetDetail(), Held: c.GetHeld()})
	}
	return out, nil
}

func (a *api) VerifyIsolationLive(ctx context.Context, sp remenv.AgentSpec, on func(remenv.VerifyEvent)) error {
	s, err := remenvv1.NewAgentsClient(a.cc).VerifyStream(ctx, &remenvv1.VerifyRequest{WorktreeDir: sp.WorktreeDir, Image: sp.Image, ImageUser: sp.ImageUser,
		Docker: string(sp.Docker), Git: sp.Git, NoNetwork: sp.NoNetwork, RepoDir: sp.RepoDir, Network: netRule(sp.Network)})
	if err != nil {
		return serverWords(err)
	}
	for {
		e, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return errors.New("the checks ended without their end")
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return serverWords(err)
		}
		if e.GetFinished() {
			if e.GetFailed() != "" {
				return errors.New(e.GetFailed())
			}
			return nil
		}
		ev := remenv.VerifyEvent{IDs: e.GetIds(), Preparing: e.GetPreparing()}
		if c := e.GetCheck(); c != nil {
			ev.Check = &remenv.IsolationCheck{Name: c.GetName(), Detail: c.GetDetail(), Held: c.GetHeld(), ID: c.GetId(), Why: c.GetWhy(), Place: c.GetPlace()}
		}
		on(ev)
	}
}

func (a *api) DiskUse(ctx context.Context, docker remenv.DockerAnswer) (remenv.DiskUse, error) {
	r, err := remenvv1.NewRemEnvClient(a.cc).DiskUse(ctx, &remenvv1.DiskUseRequest{Docker: string(docker)})
	if err != nil {
		return remenv.DiskUse{}, err
	}
	return diskOf(r), nil
}

func (a *api) FreeUpSpace(ctx context.Context, docker remenv.DockerAnswer) (remenv.DiskUse, error) {
	r, err := remenvv1.NewRemEnvClient(a.cc).FreeUpSpace(ctx, &remenvv1.DiskUseRequest{Docker: string(docker)})
	if err != nil {
		return remenv.DiskUse{}, err
	}
	return diskOf(r), nil
}

func (a *api) Compose(ctx context.Context, dir string, docker remenv.DockerAnswer) (remenv.ComposeUp, error) {
	r, err := remenvv1.NewRemEnvClient(a.cc).Compose(ctx, &remenvv1.ComposeRequest{Dir: dir, Docker: string(docker)})
	if err != nil {
		return remenv.ComposeUp{}, err
	}
	return composeOf(r), nil
}

func (a *api) ComposeStop(ctx context.Context, dir string, docker remenv.DockerAnswer) (remenv.ComposeUp, error) {
	r, err := remenvv1.NewRemEnvClient(a.cc).ComposeStop(ctx, &remenvv1.ComposeRequest{Dir: dir, Docker: string(docker)})
	if err != nil {
		return remenv.ComposeUp{}, err
	}
	return composeOf(r), nil
}

func (a *api) ComposeList(ctx context.Context, docker remenv.DockerAnswer) ([]remenv.ComposeContainer, error) {
	r, err := remenvv1.NewRemEnvClient(a.cc).ComposeList(ctx, &remenvv1.ComposeListRequest{Docker: string(docker)})
	if err != nil {
		return nil, err
	}
	var out []remenv.ComposeContainer
	for _, c := range r.GetContainers() {
		out = append(out, remenv.ComposeContainer{ID: c.GetId(), Name: c.GetName(), Service: c.GetService(), Project: c.GetProject(),
			State: c.GetState(), Health: c.GetHealth(), ExitCode: int(c.GetExitCode()), Status: c.GetStatus(), Ports: c.GetPorts(), Image: c.GetImage(), ConfigFiles: c.GetConfigFiles()})
	}
	return out, nil
}

func (a *api) ComposeRun(ctx context.Context, dir string, args []string, docker remenv.DockerAnswer, onLine func(string)) error {
	st, err := remenvv1.NewRemEnvClient(a.cc).ComposeRun(ctx, &remenvv1.ComposeRunRequest{Dir: dir, Args: args, Docker: string(docker)})
	if err != nil {
		return err
	}
	for {
		l, err := st.Recv()
		if err != nil {
			return err
		}
		if l.GetDone() {
			if e := l.GetError(); e != "" {
				return errors.New(e)
			}
			return nil
		}
		if onLine != nil {
			onLine(l.GetLine())
		}
	}
}

func composeOf(r *remenvv1.ComposeReply) remenv.ComposeUp {
	names := func(in []string) []string {
		var out []string
		for _, n := range in[:min(len(in), 50)] {
			if n = remenv.Line(n, 80); n != "" {
				out = append(out, n)
			}
		}
		return out
	}
	return remenv.ComposeUp{Services: names(r.GetServices()), Volumes: names(r.GetVolumes()), Projects: names(r.GetProjects())}
}

func diskOf(r *remenvv1.DiskUseReply) remenv.DiskUse {
	return remenv.DiskUse{Images: r.GetImages(), BuildCache: r.GetBuildCache(), Reclaimable: r.GetReclaimable(), Free: r.GetFree()}
}

func (a *api) AppendFileCompressed(ctx context.Context, path string, at int64, data []byte) (int64, error) {
	if at <= 0 {
		return 0, errors.New("an append starts after the file's first byte")
	}
	buf := gzipped(data)
	_, err := remenvv1.NewFilesClient(a.cc).WriteCompressed(ctx, &remenvv1.WriteFileRequest{Path: path, Data: buf.Bytes(), AppendAt: at})
	if err != nil {
		return 0, serverWords(err)
	}
	return int64(buf.Len()), nil
}

func gzipped(data []byte) *bytes.Buffer {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return &buf
}

func (a *api) Seed(ctx context.Context, bundle io.Reader, sum string, sent func(int64)) (string, error) {
	r, err := a.seed(ctx, "", bundle, sum, sent)
	return r.GetId(), err
}

func (a *api) SeedInto(ctx context.Context, path string, bundle io.Reader, sum string, sent func(int64)) error {
	_, err := a.seed(ctx, path, bundle, sum, sent)
	return err
}

func (a *api) seed(ctx context.Context, path string, bundle io.Reader, sum string, sent func(int64)) (*remenvv1.SeedReply, error) {
	st, err := remenvv1.NewGitClient(a.cc).Seed(ctx)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 1<<20)
	var n int64
	for first := true; ; first = false {
		k, rerr := io.ReadFull(bundle, buf)
		last := errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF)
		if rerr != nil && !last {
			return nil, rerr
		}
		c := &remenvv1.SeedChunk{Data: buf[:k], Last: last}
		if first {
			c.Path = path
		}
		if last {
			c.Sha256 = sum
		}
		if err := st.Send(c); err != nil {
			return nil, err
		}
		n += int64(k)
		sent(n)
		if last {
			break
		}
	}
	r, err := st.CloseAndRecv()
	if err != nil {
		return nil, serverWords(err)
	}
	return r, nil
}

func (a *api) HasOpencode(ctx context.Context, version, sum string) (bool, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).HasOpencode(ctx, &remenvv1.HasOpencodeRequest{Version: version, Sha256: sum})
	if err != nil {
		return false, err
	}
	return r.GetThere(), nil
}

func (a *api) HasClaude(ctx context.Context, version, sum string) (bool, error) {
	r, err := remenvv1.NewAgentsClient(a.cc).HasClaude(ctx, &remenvv1.HasClaudeRequest{Version: version, Sha256: sum})
	if err != nil {
		return false, err
	}
	return r.GetThere(), nil
}
