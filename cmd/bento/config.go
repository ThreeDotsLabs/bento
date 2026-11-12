package main

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func configCommand(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "usage: bento config check [directory] | bento config keys")
		return 2
	}
	switch args[0] {
	case "keys":
		fmt.Fprintln(out, spacefile.Keys)
		return 0
	case "check":
		dir := "."
		if len(args) > 1 {
			dir = args[1]
		}
		return configCheck(dir, out, errOut)
	}
	fmt.Fprintf(errOut, "bento config: unknown command %q (check, keys)\n", args[0])
	return 2
}

func configCheck(dir string, out, errOut io.Writer) int {
	wd, err := macFiles.Getwd()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	root := dir
	if !filepath.IsAbs(root) {
		root = filepath.Join(wd, root)
	}
	f, err := spacefile.Read(macFiles, root)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if !f.Found {
		fmt.Fprintf(errOut, "no %s or %s in %s\n", spacefile.Project.Rel(), spacefile.Mine.Rel(), root)
		return 1
	}
	if typo := f.SandboxTypo(); typo != nil {
		fmt.Fprintln(errOut, typo)
		return 1
	}
	home, _ := macFiles.UserHomeDir()
	place, err := worktree.Place(home, root, f.Worktree.Path, "feat/login")
	if err != nil {
		fmt.Fprintln(errOut, spacefile.Project.Rel()+": "+err.Error())
		return 1
	}
	for _, s := range []struct{ name, script string }{{"on-create", f.Worktree.OnCreate}, {"on-remove", f.Worktree.OnRemove}} {
		if file, ok := worktree.ScriptFile(root, s.script); ok {
			if _, err := macFiles.Stat(file); err != nil {
				fmt.Fprintf(errOut, "worktree.%s names %s, which is not there\n", s.name, s.script)
				return 1
			}
		}
	}
	fmt.Fprintf(out, "ok: runs in %s", f.Sandbox.Type.Name())
	if f.Sandbox.On() {
		fmt.Fprintf(out, ", network %s", sandbox.NetworkName(f.Sandbox.Network))
	}
	fmt.Fprintf(out, "; a worktree of feat/login goes to %s\n", place)
	if cmds := sandbox.Commands(f.Sandbox); len(cmds) > 0 || f.Worktree.OnCreate != "" || f.Worktree.OnRemove != "" {
		fmt.Fprintln(out, "runs on the Mac, once the repository is trusted there:")
		for _, s := range []struct{ name, script string }{{"on-create", f.Worktree.OnCreate}, {"on-remove", f.Worktree.OnRemove}} {
			if s.script != "" {
				fmt.Fprintf(out, "  %s: %s\n", s.name, worktree.ScriptName(s.script))
			}
		}
		for _, c := range cmds {
			fmt.Fprintf(out, "  %s\n", worktree.ScriptName(c))
		}
	}
	return 0
}
