package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/store"
)

type openWorld struct {
	stat      func(string) (fs.FileInfo, error)
	ask       func(statePath, folder string) (agent.OpenReply, error)
	start     func(statePath string) error
	env       func(string) string
	sleep     func(time.Duration)
	startWait time.Duration
}

func realOpenWorld() openWorld {
	return openWorld{
		stat: macFiles.Stat,
		ask: func(statePath, folder string) (agent.OpenReply, error) {
			return app.AskOpen(macFiles, statePath, folder)
		},
		start:     startBentoApart,
		env:       macFiles.Getenv,
		sleep:     time.Sleep,
		startWait: time.Minute,
	}
}

func openFolderCommand(arg, statePath string, out, errOut io.Writer, w openWorld) int {
	folder, err := files.Abs(macFiles, arg)
	if err != nil {
		fmt.Fprintln(errOut, "bento:", err)
		return 1
	}
	st, err := w.stat(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Fprintln(errOut, core.FolderMissing(folderSaid(arg, folder))+".")
		return 1
	case err != nil:
		fmt.Fprintln(errOut, "bento:", err)
		return 1
	case !st.IsDir():
		fmt.Fprintln(errOut, filepath.Base(folder)+" is a file. bento adds folders.")
		return 1
	}
	if isHome(folder) {
		fmt.Fprintln(errOut, core.HomeNoProject)
		return 1
	}
	if statePath == "" {
		p, err := store.DefaultPath(macFiles)
		if err != nil {
			fmt.Fprintln(errOut, "bento:", err)
			return 1
		}
		statePath = p
	}
	reply, err := w.ask(statePath, folder)
	switch {
	case err == nil:
		return printReply(reply, out, errOut)
	case errors.Is(err, app.ErrBentoStarting):
	case errors.Is(err, app.ErrNoBento) || errors.As(err, new(app.UnreachableError)):
		if where := awayFrom(w.env, !errors.Is(err, app.ErrNoBento)); where != "" {
			fmt.Fprintln(errOut, where)
			return 1
		}
		if !errors.Is(err, app.ErrNoBento) {
			fmt.Fprintln(errOut, "bento:", err)
			return 1
		}
		if err := w.start(statePath); err != nil {
			fmt.Fprintln(errOut, "bento: starting bento:", err)
			return 1
		}
	default:
		fmt.Fprintln(errOut, "bento:", err)
		return 1
	}
	return waitForBento(statePath, folder, out, errOut, w)
}

func folderSaid(arg, folder string) string {
	home, err := macFiles.UserHomeDir()
	if err != nil || !filepath.IsAbs(arg) {
		return arg
	}
	return remenv.TildeOf(home, folder)
}

func isHome(folder string) bool {
	home, err := macFiles.UserHomeDir()
	if err != nil {
		return false
	}
	real := func(p string) string {
		if r, err := macFiles.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return real(folder) == real(home)
}

func waitForBento(statePath, folder string, out, errOut io.Writer, w openWorld) int {
	const every = 250 * time.Millisecond
	for waited := time.Duration(0); waited < w.startWait; waited += every {
		w.sleep(every)
		reply, err := w.ask(statePath, folder)
		if err == nil {
			return printReply(reply, out, errOut)
		}
		if !errors.Is(err, app.ErrNoBento) && !errors.Is(err, app.ErrBentoStarting) && !errors.As(err, new(app.UnreachableError)) {
			fmt.Fprintln(errOut, "bento:", err)
			return 1
		}
	}
	fmt.Fprintln(errOut, "bento didn't start within a minute. Open it and add "+filepath.Base(folder)+" with New Space…")
	return 1
}

func printReply(r agent.OpenReply, out, errOut io.Writer) int {
	to := out
	if r.Code != 0 {
		to = errOut
	}
	fmt.Fprintln(to, r.Line)
	return r.Code
}

func awayFrom(env func(string) string, held bool) string {
	switch {
	case env("SSH_CONNECTION") != "" || env("SSH_TTY") != "":
		return "bento runs on your own computer, so this ssh session can't reach it."
	case env(sandbox.InsideEnv) != "", held && env("BENTO_PANE_ID") != "":
		return "bento runs outside this sandbox, so this terminal can't reach it."
	}
	return ""
}

func startBentoApart(statePath string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding the executable: %w", err)
	}
	var args []string
	if def, err := store.DefaultPath(macFiles); err != nil || def != statePath {
		args = []string{"-state", statePath}
	}
	var cmd *exec.Cmd
	if bundle := startedBundle(exe); bundle != "" {
		cmd = exec.Command(openProgram, append([]string{"-a", bundle, "--args"}, args...)...)
	} else {
		cmd = exec.Command(exe, args...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func startedBundle(exe string) string {
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return appBundle(exe)
}
