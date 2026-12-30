package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/adapters/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/adapters/machelper"
	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

func helperCommand(args []string) int {
	fs := flag.NewFlagSet(machelper.Command, flag.ContinueOnError)
	dir := fs.String("dir", "", "the daemon's folder, in Bento's state folder")
	state := fs.String("state", "", "Bento's state file, to start Bento on it again")
	noDesk := fs.Bool("no-desk", false, "show nothing on the screen (no mark, alert or notification): a test's daemon")
	sayRevision := fs.Bool("revision", false, "say this program's daemon revision, its hand-over's shape and its build, and end")
	handState := fs.Int("handover-state", -1, "the descriptor the daemon before handed its state over on")
	handSecrets := fs.Int("handover-secrets", -1, "the descriptor the daemon before handed its keys and tokens over on")
	update := fs.Bool("update", false, "ask the daemon that runs in --dir to hand over to this program in its place, and end")
	reap := fs.String("reap", "", "the exits folder: wait for each program given as pid=terminal, a child of this process, say its exit code there, and end (a retired daemon)")
	if err := fs.Parse(args); err != nil || *dir == "" || !filepath.IsAbs(*dir) {
		fmt.Fprintln(os.Stderr, "usage: bento daemon --dir /absolute/folder")
		return 2
	}
	build := "bento " + version()
	if *sayRevision {
		fmt.Print(machelper.SayRevision(remenvapi.Revision, build))
		return 0
	}
	if *update {
		return updateHelperCommand(*dir, build)
	}
	base := []string{machelper.Command, "--dir", *dir, "--state", *state}
	if *noDesk {
		base = append(base, "--no-desk")
	}
	var handed *machelper.Handover
	if *handState >= 0 && *handSecrets >= 0 {
		handed = &machelper.Handover{State: *handState, Secrets: *handSecrets}
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	lg := log.New(machelper.BoundedLog(os.Stderr, filepath.Join(*dir, machelper.LogName)), "", log.LstdFlags)
	if *reap != "" {
		return machelper.ReapCommand(*reap, fs.Args(), lg)
	}
	if f, err := macFiles.OpenFile(filepath.Join(*dir, machelper.CrashLogName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		if of, ok := f.(*os.File); ok {
			if err := debug.SetCrashOutput(of, debug.CrashOptions{}); err != nil {
				lg.Printf("bento's helper: its crash's trace goes to its standard error alone: %v", err)
			}
		}
		_ = f.Close()
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ends := make(chan os.Signal, 1)
	signal.Notify(ends, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		sig := <-ends
		lg.Printf("bento's helper %d: ending, asked by %v", os.Getpid(), sig)
		stop()
	}()
	if why := raiseThreads(ctx); why != "" {
		lg.Printf("bento's helper: its threads stay at the default priority: %s", why)
	}
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	go func() {
		for range hup {
		}
	}()
	desk, ui := newHelperDesk(exe, *state, lg)
	if *noDesk {
		desk, ui = machelper.LogDesk(lg), nil
	}
	served := make(chan error, 1)
	go func() {
		o := machelper.Options{Dir: *dir, Program: exe, Log: lg, Desk: desk, Build: build, Args: base, Handover: handed}
		if runtime.GOOS == "darwin" {
			marks := ""
			if *state != "" {
				marks = filepath.Dir(*state)
			}
			o.ClearLid = func() error { return computerawake.ClearLid(macFiles, marks) }
			o.HoldIdle = computerawake.HoldIdle
		}
		if *state != "" {
			o.KeepSignIn = app.SignInKeeper(macFiles, app.RealPrograms(macFiles), filepath.Dir(*state))
			o.ReadKey = app.KeyReader(macFiles, app.RealPrograms(macFiles), filepath.Dir(*state))
		}
		served <- machelper.Serve(ctx, o)
	}()
	end := func(err error) int {
		if err != nil {
			lg.Printf("bento's helper %d ends: %v", os.Getpid(), err)
			return 1
		}
		lg.Printf("bento's helper %d ends", os.Getpid())
		return 0
	}
	select {
	case err := <-served:
		return end(err)
	case <-ui:
		go func() { os.Exit(end(<-served)) }()
		runUI()
		return 0
	}
}

func helperLink(root, statePath string) helper.Link {
	dir := filepath.Join(root, helper.DirName)
	exe, err := os.Executable()
	if err == nil {
		if resolved, err := macFiles.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
	}
	return machelper.Link{Dir: dir, Program: exe, Args: []string{machelper.Command, "--dir", dir, "--state", statePath}, Client: "bento " + version(), Build: "bento " + version(),
		Installed: appVersion != "" && appBundle(exe) != "" && !updateHeld(exe).EachStart()}
}

func updateHelperCommand(dir, build string) int {
	exe, err := os.Executable()
	if err == nil {
		exe, err = macFiles.EvalSymlinks(exe)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	link := machelper.Link{Dir: dir, Program: exe, Client: build, Build: build}
	up, err := link.Update(context.Background(), false)
	switch {
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		return 1
	case up.Handed:
		fmt.Printf("Bento daemon (%s) handed over to %s\n", up.From, build)
	case up.From == "":
		fmt.Println("no daemon from another build is running there")
	}
	return 0
}
