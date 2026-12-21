package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
)

func keptServer() int {
	spec, err := agent.KeptServerStartOf(os.Environ())
	if err != nil {
		fmt.Fprintln(os.Stderr, "bento:", err)
		return 2
	}
	srv, screen, argv, env := spec.Commands(os.Environ())
	err = agentinit.KeptServer{
		Server: srv, Screen: screen, ScreenArgv: argv, ScreenEnv: env,
		Dir: spec.ControlDir, Socket: agent.KeptControlSocket,
	}.Start()
	if err == nil {
		return 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	fmt.Fprintln(os.Stderr, "bento:", err)
	return 1
}
