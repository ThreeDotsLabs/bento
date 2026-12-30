package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

var systemDirs = []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}

const localBin = "/usr/local/bin"

func commandDirs(home, path string) []string {
	var onPath []string
	for _, dir := range filepath.SplitList(path) {
		dir = filepath.Clean(dir)
		if filepath.IsAbs(dir) && !slices.Contains(systemDirs, dir) && !slices.Contains(onPath, dir) {
			onPath = append(onPath, dir)
		}
	}
	var dirs []string
	for _, dir := range []string{localBin, "/opt/homebrew/bin", filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin")} {
		if slices.Contains(onPath, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range onPath {
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func readBentoCommand(fsys files.FS, path, program string, writable func(dir string) bool, held core.UpdateHeld) core.BentoCommand {
	if real, err := fsys.EvalSymlinks(program); err == nil {
		program = real
	}
	c := core.BentoCommand{Program: program}
	for _, dir := range filepath.SplitList(path) {
		at := filepath.Join(dir, "bento")
		if dir == "" || !isProgram(fsys, at) {
			continue
		}
		return standingCommand(fsys, c, at)
	}
	if held.EachStart() {
		c.State, c.Why = core.BentoCommandMoveFirst, held.Body()
		return c
	}
	home, _ := fsys.UserHomeDir()
	dirs := commandDirs(home, path)
	for _, dir := range dirs {
		if st, err := fsys.Stat(dir); err != nil || !st.IsDir() || !writable(dir) {
			continue
		}
		if _, err := fsys.Lstat(filepath.Join(dir, "bento")); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		c.State, c.Link = core.BentoCommandWrites, filepath.Join(dir, "bento")
		return c
	}
	dir := localBin
	if len(dirs) > 0 {
		dir = dirs[0]
	}
	c.Link = filepath.Join(dir, "bento")
	if _, err := fsys.Lstat(c.Link); err == nil {
		return standingCommand(fsys, c, c.Link)
	}
	c.State, c.Line = core.BentoCommandByHand, "sudo ln -s "+shellQuoteApp(program)+" "+shellQuoteApp(c.Link)
	if _, err := fsys.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		c.Line = "sudo mkdir -p " + shellQuoteApp(dir) + " && " + c.Line
	}
	return c
}

func standingCommand(fsys files.FS, c core.BentoCommand, at string) core.BentoCommand {
	c.Link, c.State = at, core.BentoCommandOther
	there, err := fsys.EvalSymlinks(at)
	switch {
	case err == nil && there == c.Program:
		c.State = core.BentoCommandHere
	case err == nil && there != at:
		c.Points = there
	case err != nil:
		c.Points, _ = fsys.Readlink(at)
	}
	return c
}

func (a *App) installsCommand() bool { return a.DirWritable != nil && a.SelfBinary != "" }

func (a *App) bentoCommandNow() core.BentoCommand {
	path := a.Files.Getenv("PATH")
	for _, kv := range a.userShellEnv() {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	return readBentoCommand(a.Files, path, a.SelfBinary, a.DirWritable, a.UpdateHeld)
}

func (a *App) BentoCommand(then func(core.BentoCommand)) {
	a.background(func() {
		c := a.bentoCommandNow()
		a.post(func() { a.sawBentoCommand(c); then(c) })
	})
}

func (a *App) BentoCommandMissing() bool { return a.commandMissing }

func (a *App) sawBentoCommand(c core.BentoCommand) {
	a.commandMissing = c.State != core.BentoCommandHere
}

func (a *App) lookForBentoCommand() {
	if a.installsCommand() {
		a.BentoCommand(func(core.BentoCommand) {})
	}
}

var errCommandChanged = errors.New("what is on your PATH changed since it was shown: choose " + core.BentoCommandLabel + " again")

func (a *App) writeBentoCommand(link string) error {
	if !a.installsCommand() {
		return errNoCommandHere
	}
	c := a.bentoCommandNow()
	if c.State == core.BentoCommandHere {
		return nil
	}
	if c.State != core.BentoCommandWrites || c.Link != link {
		return errCommandChanged
	}
	return a.Files.Symlink(c.Program, link)
}

func (a *App) installBentoCommand(ev core.BentoCommandAsked) {
	a.background(func() {
		err := a.writeBentoCommand(ev.Link)
		c := a.bentoCommandNow()
		a.post(func() {
			a.sawBentoCommand(c)
			n := core.BentoCommandInstalled(ev.Link)
			if err != nil {
				n = core.BentoCommandNotInstalled(errSentence(err))
			}
			a.apply(a.now(), core.AddNotice{Notice: n})
		})
	})
}

var errNoCommandHere = errors.New("bento installs its command on macOS alone: on Linux its package puts bento on the PATH")

func (a *App) commandToInstall(raw json.RawMessage) *core.BentoCommand {
	var args runArgs
	if decode(raw, &args) != nil || args.What != core.RunWhatBento || args.Op != core.RunOpInstallCommand || !a.installsCommand() {
		return nil
	}
	c := a.bentoCommandNow()
	return &c
}

func (a *App) installCommandRow(row *core.ApprovalItem, c *core.BentoCommand) error {
	if c == nil {
		return errNoCommandHere
	}
	if title, body, ok := c.Said(); ok {
		return errors.New(title + ": " + body)
	}
	if c.State == core.BentoCommandByHand {
		return errors.New("no folder on the user's PATH can be written without their password, which bento never asks for: give them this line to run in a terminal: " + c.Line)
	}
	row.Params[core.RunParamOp] = core.RunOpInstallCommand
	row.Params[core.RunParamPath] = c.Link
	row.Params[core.RunParamCommand] = "ln -s " + shellQuoteApp(c.Program) + " " + shellQuoteApp(c.Link)
	row.Params[core.HandParamWhere] = c.Link + " · " + core.AsYouOnTheMac
	row.Title, row.Verb = "Install the bento command", "Install"
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "The command stays until you delete the link"})
	return nil
}

func (a *App) executeInstallCommand(_ time.Time, it core.ApprovalItem, done rowDone) {
	link := it.Param(core.RunParamPath)
	a.background(func() {
		err := a.writeBentoCommand(link)
		c := a.bentoCommandNow()
		a.post(func() {
			a.sawBentoCommand(c)
			if err != nil {
				done.onErr(err)
				return
			}
			done(rowResult{Note: "installed: " + link})
		})
	})
}
