package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/gpuprobe"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
)

func main() {
	name := filepath.Base(os.Args[0])
	args := os.Args[1:]
	switch name {
	case "xclip", "xsel", "wl-paste", "wl-copy", "pbpaste", "pbcopy":
		os.Exit(clipboard(name, args))
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: bento-agent agent|shell|typed-agent|hook <event>|statusline|key|whoami|prepare|firewall|version")
		os.Exit(2)
	}
	var err error
	switch args[0] {
	case "agent", "shell", "verify", "typed-agent", "codex-controlled":
		if err := ensureForward(os.Getenv); err != nil {
			fmt.Fprintln(os.Stderr, "bento: "+err.Error())
			os.Exit(1)
		}
	}
	switch args[0] {
	case "forward":
		err = forwardCmd(os.Getenv)
	case "codex-controlled":
		err = agent.RunControlledCodexFromEnv(files.OS{}, args[1:], os.Environ(), os.Stdin, os.Stdout, os.Stderr)
	case "typed-agent":
		if len(args) < 2 || !slices.Contains(agent.TypedAgents, args[1]) {
			err = fmt.Errorf("usage: bento-agent typed-agent %s [arguments]", strings.Join(agent.TypedAgents, "|"))
			break
		}
		dir, _ := os.Getwd()
		err = agent.RunTyped(args[1], args[2:], agent.TypedRun{Files: files.OS{}, Environ: os.Environ(), Dir: dir})
	case "agent", "shell", "verify":
		err = start(args[0], realEnv{}, syscallExec)
	case "hook":
		event := "hook"
		if len(args) > 1 {
			event = args[1]
		}
		post(os.Getenv("BENTO_HOOK_URL"), event, os.Stdin)
		return
	case "statusline":
		post(os.Getenv("BENTO_HOOK_URL"), "statusline", os.Stdin)
		return
	case "key":
		err = fetchKey(os.Getenv("BENTO_HOOK_URL"), os.Stdout)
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
	case "version":
		fmt.Println(version)
		return
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bento: "+err.Error())
		os.Exit(1)
	}
}

var version = "dev"
