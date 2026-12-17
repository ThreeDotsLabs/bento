package remenvserver

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const lspLabel = "bento.lsp=1"

var errNoLangServer = errors.New("no such language server")

const noProgramExit = 127

func (s *Server) checkProgram(r *remenvv1.AttachProgram) ([]string, error) {
	argv, ok := remenv.LangServers[r.GetServer()]
	switch {
	case !ok:
		return nil, errNoLangServer
	case r.GetDocker() != "account" && r.GetDocker() != "machine":
		return nil, errors.New("which Docker: account or machine")
	case !imageTagRe.MatchString(r.GetImage()):
		return nil, fmt.Errorf("%q is no image's tag", r.GetImage())
	case !imageUserRe.MatchString(r.GetImageUser()):
		return nil, errors.New("the image's user is uid:gid")
	case !remenv.GitLevel(r.GetGit()):
		return nil, fmt.Errorf("%q is no git level", r.GetGit())
	}
	wt := filepath.Clean(r.GetWorktreeDir())
	if !filepath.IsAbs(wt) || !slices.Contains(s.Roots(), wt) {
		return nil, fmt.Errorf("%s is no worktree bento made here", wt)
	}
	return argv, nil
}

func (s *Server) serveProgram(c net.Conn, br *bufio.Reader, r *remenvv1.AttachProgram) {
	var wmu sync.Mutex
	write := func(f *remenvv1.ServerFrame) error {
		wmu.Lock()
		defer wmu.Unlock()
		return remenvapi.WriteFrame(c, f)
	}
	fail := func(msg string) {
		_ = write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: remenv.Line(msg, remenv.MaxDetail)}}})
	}
	argv, err := s.checkProgram(r)
	if err != nil {
		fail(err.Error())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wt := filepath.Clean(r.GetWorktreeDir())
	g, err := s.gitOf(ctx, wt, r.GetRepoDir())
	if err != nil {
		fail(err.Error())
		return
	}
	which, iu := r.GetDocker(), r.GetImageUser()
	uid, err := s.letSandboxIn(ctx, which, iu, wt, g.Common, s.Program)
	if err != nil {
		fail(err.Error())
		return
	}
	netRun, netInit, _, netDone, err := s.agentNet(uid, r.GetNetwork(), nil, nil)
	if err != nil {
		fail(err.Error())
		return
	}
	defer netDone()
	empty, err := s.emptyFile()
	if err != nil {
		fail(err.Error())
		return
	}
	name := "bento-lsp-" + randomHex(8)
	args := runArgs("--rm", "-i", "--init", "--name", name,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--user", iu, "--workdir", wt,
		"--label", lspLabel, "--label", "bento.boot="+s.bootID, "--label", s.installLabel(),
		"--mount", "type=bind,src="+s.Program+",dst="+AgentInitPath+",readonly")
	for _, m := range agentGitMounts(wt, g, hooksPathOf(ctx, wt, g), r.GetGit(), empty) {
		args = append(args, "--mount", m)
	}
	args = append(args, sandboxArgs(&remenvv1.StartAgentRequest{NoNetwork: r.GetNoNetwork(), Network: r.GetNetwork()})...)
	args = append(args, netRun...)
	toolsArgs, toolsVol, err := s.toolsMount(r.GetToolsLock(), r.GetTools())
	if err == nil && toolsVol != "" {
		err = s.toolsVolumeReady(ctx, r.GetDocker(), toolsVol)
	}
	if err != nil {
		fail(err.Error())
		return
	}
	args = append(args, toolsArgs...)
	args = append(args, r.GetImage(), AgentInitPath, "program-init")
	args = append(args, netInit...)
	args = append(args, "--")
	args = append(args, argv...)
	cmd := s.dockerCmd(ctx, which, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		fail(err.Error())
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fail(err.Error())
		return
	}
	tail := &stderrTail{}
	cmd.Stderr = tail
	if r.GetStderr() {
		cmd.Stderr = io.MultiWriter(tail, programStderr(func(b []byte) {
			_ = write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Stderr{Stderr: b}})
		}))
	}
	if err := cmd.Start(); err != nil {
		fail(err.Error())
		return
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.containerRemoveTime())
		defer cancel()
		_ = s.dockerCmd(ctx, which, "rm", "-f", name).Run()
	}()
	if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Opened{Opened: &remenvv1.Opened{}}}); err != nil {
		return
	}
	go func() {
		defer s.recovered("a program's input", func() { cancel() })
		defer stdin.Close()
		for {
			var f remenvv1.ClientFrame
			if err := remenvapi.ReadFrame(br, &f); err != nil {
				cancel()
				return
			}
			switch k := f.GetKind().(type) {
			case *remenvv1.ClientFrame_Input:
				if _, err := stdin.Write(k.Input); err != nil {
					return
				}
			case *remenvv1.ClientFrame_Close:
				return
			}
		}
	}()
	buf := make([]byte, 32<<10)
	for {
		n, err := stdout.Read(buf)
		if n > 0 {
			if werr := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Output{Output: append([]byte(nil), buf[:n]...)}}); werr != nil {
				cancel()
				break
			}
		}
		if err != nil {
			break
		}
	}
	err = cmd.Wait()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == noProgramExit:
		fail(remenv.ErrNoProgram.Error() + ": " + argv[0])
	case err != nil && ctx.Err() == nil:
		fail(programStopped(argv[0], tail.String(), err))
	default:
		_ = write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Exited{Exited: &remenvv1.Exited{}}})
	}
}

func programStopped(program, stderr string, err error) string {
	return program + " stopped: " + cmpOr(said.Why(stderr), err.Error())
}

type programStderr func([]byte)

func (w programStderr) Write(b []byte) (int, error) {
	w(b)
	return len(b), nil
}

type stderrTail struct {
	mu  sync.Mutex
	buf []byte
}

func (l *stderrTail) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, b...)
	if len(l.buf) > remenv.MaxOutput {
		l.buf = l.buf[len(l.buf)-remenv.MaxOutput:]
	}
	return len(b), nil
}

func (l *stderrTail) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(l.buf)
}

func ProgramInit(args []string) error {
	if len(args) > 1 && args[0] == "--net-port" {
		if p, err := strconv.ParseUint(args[1], 10, 16); err != nil || p == 0 {
			return errors.New("program-init: --net-port is 1 to 65535")
		}
		ln, err := net.Listen("tcp", "127.0.0.1:"+args[1])
		if err != nil {
			return fmt.Errorf("the network's port in this container: %w", err)
		}
		go forwardNet(context.Background(), ln, AgentNetSocket)
		args = args[2:]
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return errors.New("program-init: no program")
	}
	env := withToolsPath(os.Environ())
	for _, kv := range env {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			_ = os.Setenv("PATH", p)
		}
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "bento: %s isn't in this image\n", args[0])
		os.Exit(noProgramExit)
	}
	return runChild(path, args, env)
}
