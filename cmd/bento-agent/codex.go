package main

import (
	"context"
	"os"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func runCodex(a sandbox.BootAgent, vars map[string]string, env []string) error {
	program := "codex"
	var args []string
	if len(a.Argv) > 0 {
		program, args = a.Argv[0], a.Argv[1:]
	}
	overrides, err := agent.CodexNativeOverrides(a.Flags)
	if err != nil {
		return err
	}
	program, err = lookPath(program, env)
	if err != nil {
		return err
	}
	return agent.RunControlledCodex(files.OS{}, context.Background(), agent.CodexControlledLaunch{
		Program: program, Args: args, Overrides: overrides, SessionID: a.SessionID, Resume: a.Resume, MustResume: a.MustResume, ForkFrom: a.ForkFrom,
		Mode: a.Mode, HookURL: vars["BENTO_HOOK_URL"], ToolsURL: a.ToolsURL, MCPConfig: a.MCPConfig,
		AskMCP: a.AskMCP, DenyMCP: a.DenyMCP, HomePrepared: true, KeepControl: a.KeepControl,
	}, env, os.Stdin, os.Stdout, os.Stderr)
}
