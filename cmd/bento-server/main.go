package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/boxports"
	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

func main() {
	httppool.CheckHealth()
	if name, ok := remenvserver.IsClipboardShim(os.Args[0]); ok {
		os.Exit(remenvserver.Clipboard(name, os.Args[1:], os.Stdin, os.Stderr))
	}
	if remenvserver.IsBrowserShim(os.Args[0]) {
		os.Exit(remenvserver.Browser(os.Args[1:], os.Stderr))
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bento-server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: bento-server serve | connect | --revision")
	}
	switch args[0] {
	case "--revision", "revision":
		fmt.Println(strconv.FormatUint(revision(), 10))
		return nil
	case "probe-op":
		return remenvserver.ProbeOp(args[1:])
	case "agent-init":
		if err := remenvserver.AgentInit(args[1:]); err != nil {
			remenvserver.SayInitFailed(err)
			if slices.Contains(args, "--shell") {
				fmt.Fprint(os.Stdout, "bento: "+remenvserver.InitWords(err)+"\r\n")
			}
			os.Exit(1)
		}
		return nil
	case "tools-init":
		return remenvserver.ToolsInit(args[1:])
	case "program-init":
		return remenvserver.ProgramInit(args[1:])
	case "hook":
		if len(args) != 2 {
			return fmt.Errorf("usage: bento-server hook EVENT")
		}
		return remenvserver.AgentHook(args[1], os.Stdin, os.Stdout)
	case statusline.HelperArg:
		remenvserver.StatusLine(statusline.ParseArgs(args[1:]), os.Stdin, os.Stdout)
		return nil
	case "typed-agent":
		if len(args) < 2 || !slices.Contains(agent.TypedAgents, args[1]) {
			return fmt.Errorf("usage: bento-server typed-agent %s [arguments]", strings.Join(agent.TypedAgents, "|"))
		}
		dir, _ := os.Getwd()
		if err := agent.RunTyped(args[1], args[2:], agent.TypedRun{Files: files.OS{}, Environ: os.Environ(), Dir: dir, Ask: remenvserver.AskTyped}); err != nil {
			fmt.Fprintln(os.Stderr, agent.TypedFailedLine(args[1], err))
			os.Exit(127)
		}
		return nil
	case "opencode-typed":
		if err := remenvserver.OpencodeTyped(args[1:]); err != nil {
			fmt.Fprint(os.Stderr, "bento: opencode didn't start: "+remenvserver.InitWords(err)+"\r\n")
			os.Exit(1)
		}
		return nil
	case "agent-tunnel":
		if len(args) != 2 {
			return fmt.Errorf("usage: bento-server agent-tunnel PORT")
		}
		return remenvserver.AgentTunnel(args[1])
	case boxports.PortsCommand:
		return boxports.Ports(os.Stdout)
	}
	if err := remenvserver.NotDumpable(); err != nil {
		return fmt.Errorf("keeping its memory private: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	switch args[0] {
	case "connect":
		return remenvserver.Connect(home, self, os.Stdin, os.Stdout)
	case "serve":
		if (len(args) == 3 || len(args) == 4) && args[1] == "--handover" {
			fd, err := strconv.Atoi(args[2])
			sfd := -1
			if err == nil && len(args) == 4 {
				sfd, err = strconv.Atoi(args[3])
			}
			if err != nil || fd < 3 || len(args) == 4 && sfd < 3 {
				return fmt.Errorf("usage: bento-server serve [--handover FD [SECRETS_FD]]")
			}
			return serveHanded(home, self, fd, sfd)
		}
		return serve(home, self)
	case "setup":
		if len(args) != 2 && len(args) != 3 {
			return fmt.Errorf("usage: bento-server setup FROM [SHA256]")
		}
		sum := ""
		if len(args) == 3 {
			sum = args[2]
		}
		return remenvserver.Setup(home, self, args[1], sum, time.Now(), os.Stdout)
	case "uninstall":
		return remenvserver.Uninstall(context.Background(), home, os.Stdout)
	case "git":
		if len(args) != 2 {
			return fmt.Errorf("usage: bento-server git REQUEST")
		}
		os.Exit(remenvserver.GitCLI(home, args[1], os.Stdin, os.Stdout, os.Stderr))
	}
	return fmt.Errorf("no command %q: serve, connect or --revision", args[0])
}

func serveHanded(home, self string, fd, sfd int) error {
	logf, err := os.OpenFile(filepath.Join(home, remenv.StateDir, remenv.LogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	lg := log.New(logf, "", log.LstdFlags)
	serving := remenvserver.WatchServing(remenvserver.HandedServeLimit, func() {
		lg.Printf("handed over, but not serving after %s: ending, for a server to start again", remenvserver.HandedServeLimit)
		os.Exit(1)
	})
	s, l, err := remenvserver.Resume(home, revision(), self, fd, sfd, lg)
	if err != nil {
		return err
	}
	s.Serving = serving
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	s.Log.Printf("serving revision %d on %s, handed over", revision(), l.Addr())
	err = s.Serve(ctx, l)
	s.EndBoot(remenvserver.StopLimit)
	return err
}

func serve(home, self string) error {
	logf, err := os.OpenFile(filepath.Join(home, remenv.StateDir, remenv.LogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		if err := os.MkdirAll(filepath.Join(home, remenv.StateDir), 0o700); err != nil {
			return err
		}
		if logf, err = os.OpenFile(filepath.Join(home, remenv.StateDir, remenv.LogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err != nil {
			return err
		}
	}
	defer logf.Close()
	s := &remenvserver.Server{Home: home, Revision: revision(), Program: self, Log: log.New(logf, "", log.LstdFlags), NewWatcher: hostWatcher}
	if err := s.Open(); err != nil {
		return err
	}
	l, err := remenvserver.Listen(home)
	if err != nil {
		return err
	}
	remenvserver.SweepAgents(s)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	s.Log.Printf("serving revision %d on %s", revision(), l.Addr())
	err = s.Serve(ctx, l)
	s.EndBoot(remenvserver.StopLimit)
	return err
}

var revisionOverride string

func revision() uint64 {
	if n, err := strconv.ParseUint(revisionOverride, 10, 64); err == nil && n > 0 {
		return n
	}
	return remenvapi.Revision
}

func hostWatcher(roots []string) (fswatch.Source, error) {
	return fswatch.New(files.OS{}, roots, fswatch.Options{})
}
