package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/adapters/boxports"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/gpuprobe"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

func main() {
	httppool.CheckHealth()
	name := filepath.Base(os.Args[0])
	args := os.Args[1:]
	switch name {
	case "xclip", "xsel", "wl-paste", "wl-copy", "pbpaste", "pbcopy":
		os.Exit(clipboard(name, args))
	case mcp.BrowserShim:
		os.Exit(openPage(os.Getenv("BENTO_HOOK_URL"), args, os.Stderr))
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: bento-agent agent|shell|typed-agent|hook <event>|check-hooks|statusline|key|whoami|prepare|firewall|opencode-control|opencode-typed|version")
		os.Exit(2)
	}
	var err error
	switch args[0] {
	case "agent", "shell", "verify", "typed-agent", "codex-controlled", agentinit.TypedCommand:
		if err := ensureForward(os.Getenv); err != nil {
			os.Exit(launcherEnded(args[0], failed(launchnote.CauseOther, "", err)))
		}
	}
	switch args[0] {
	case "forward":
		err = forwardCmd(os.Getenv)
	case "codex-controlled":
		err = agent.RunControlledCodexFromEnv(files.OS{}, args[1:], os.Environ(), os.Stdin, os.Stdout, os.Stderr)
	case "typed-agent":
		c, ok := agent.ParseTypedCommand(args[1:])
		if !ok {
			err = fmt.Errorf("usage: bento-agent %s", agent.TypedUsage)
			break
		}
		dir, _ := os.Getwd()
		if err := agent.RunTyped(c.Name, c.Args, agent.TypedRun{Files: files.OS{}, Environ: os.Environ(), Dir: dir, As: c.As}); err != nil {
			fmt.Fprintln(os.Stderr, agent.TypedFailedLine(c.Name, err))
			os.Exit(127)
		}
		return
	case "agent", "shell", "verify":
		if err := start(args[0], realEnv{}, syscallExec); err != nil {
			os.Exit(launcherEnded(args[0], err))
		}
		return
	case PasswordWatchCommand:
		err = watchPasswordCmd(args[1:])
	case "hook":
		event := "hook"
		if len(args) > 1 {
			event = args[1]
		}
		post(os.Getenv("BENTO_HOOK_URL"), event, os.Stdin)
		return
	case statusline.HelperArg:
		statusLine(os.Getenv("BENTO_HOOK_URL"), statusline.ParseArgs(args[1:]), os.Stdin, os.Stdout)
		return
	case agent.HelperCheck:
		toBento(func() error { return ensureForward(os.Getenv) }, func() {
			err = checkHooks(os.Getenv("BENTO_HOOK_URL"))
		})
	case "key":
		toBento(func() error { return ensureForward(os.Getenv) }, func() {
			err = fetchKey(os.Getenv("BENTO_HOOK_URL"), os.Stdout)
		})
	case "whoami":
		err = whoami(os.Stdout)
	case "gpu":
		var gpu sandbox.GPU
		if gpu, err = gpuprobe.Inspect(gpuprobe.DeviceRoot); err == nil {
			err = json.NewEncoder(os.Stdout).Encode(gpu)
		}
	case "gid":
		if len(args) < 2 {
			err = fmt.Errorf("gid needs a path")
			break
		}
		err = printGID(args[1])
	case "prepare":
		err = prepare(args[1:])
	case "firewall":
		err = firewallCmd(args[1:])
	case "measure":
		if len(args) != 2 {
			err = fmt.Errorf("measure needs its arguments")
			break
		}
		var a measure.Args
		if a, err = measure.DecodeArgs(args[1]); err == nil {
			fmt.Println(measure.ResultLine(measure.RunStep(context.Background(), a)))
		}
	case "measure-versions":
		fmt.Println(measure.Versions(context.Background()))
		return
	case "measure-idle":
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
		<-stop
		return
	case boxports.TunnelCommand:
		if len(args) != 2 {
			err = fmt.Errorf("usage: bento-agent %s PORT", boxports.TunnelCommand)
			break
		}
		err = boxports.Tunnel(args[1], os.Stdin, os.Stdout)
	case agentinit.TypedCommand:
		err = agentinit.BoxOpencode{Program: filepath.Join(sandbox.OpencodeDir, "opencode"), Env: os.Environ(), Settings: sandbox.OpencodeSettings,
			Keyless: os.Getenv(agentinit.KeylessEnv), Carried: sandbox.OpencodeCarried + "/opencode.json", ScreenArgs: args[1:]}.Start()
	case agentinit.ControlCommand:
		var c net.Conn
		if c, err = agentinit.DialControl(); err == nil {
			agentinit.Pipe(c, os.Stdin, os.Stdout)
			_ = c.Close()
		}
	case boxports.PortsCommand:
		own, _ := strconv.Atoi(os.Getenv(envReceiverPort))
		err = boxports.Ports(os.Stdout, own, agentinit.ServerPort())
	case "version":
		fmt.Println(version)
		return
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bento: "+err.Error())
		var filter filterError
		if errors.As(err, &filter) {
			os.Exit(filter.code)
		}
		os.Exit(1)
	}
}

func launcherEnded(kind string, err error) int {
	n := noteOf(err)
	note(n)
	if kind != "agent" {
		fmt.Fprintln(out, "bento: "+launcherWords(n))
	}
	return 1
}

func launcherWords(n launchnote.Note) string {
	switch {
	case n.Words != "":
		return n.Words
	case n.Cause == launchnote.CauseNoAnswer:
		return "the shell didn't start: bento didn't answer when its container asked what to run. Open it again."
	}
	return "the shell didn't start: bento's launcher in its container stopped before it ran. Open it again."
}

var version = "dev"
