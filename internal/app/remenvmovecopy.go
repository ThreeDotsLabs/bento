package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

type moveCopy struct {
	pane    core.ID
	remEnv  core.RemEnv
	session string
	file    string
	conv    []byte
	docker  remenv.DockerAnswer
	pkgs    []string
	stepped bool
	log     io.Writer
	step    string
	made    *startMade
	run     *remEnvRun
	checked func(step, outcome string)
}

func (c moveCopy) check(step, outcome string) {
	if c.checked != nil {
		c.checked(step, outcome)
	}
}

func (a *App) copyForStart(ctx context.Context, api remenv.API, c moveCopy) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var convErr, sbErr error
	wg.Add(1)
	crash.Go("app: copying a moved agent's conversation", func() {
		defer wg.Done()
		if convErr = a.copyConversation(ctx, api, c); convErr != nil {
			cancel()
		}
	})
	sbErr = a.readySandbox(ctx, api, c)
	if sbErr != nil && !errors.Is(sbErr, context.Canceled) {
		cancel()
	}
	wg.Wait()
	if convErr != nil && (sbErr == nil || !errors.Is(convErr, context.Canceled)) {
		return failedOn{step: "Conversation", err: convErr}
	}
	if sbErr != nil && c.step != "" {
		return failedOn{step: c.step, err: sbErr}
	}
	return sbErr
}

type failedOn struct {
	step string
	err  error
}

func (f failedOn) Error() string { return f.err.Error() }

func (f failedOn) Unwrap() error { return f.err }

func (a *App) copyConversation(ctx context.Context, api remenv.API, c moveCopy) error {
	if c.session == "" {
		return nil
	}
	h, b := c.remEnv, c.conv
	fmt.Fprintf(c.log, "Copying the conversation to %s (%s)…\r\n", h.Name, remenv.MB(int64(len(b))))
	c.made.madeIfNew(ctx, api, "the conversation's copy", c.file)
	_, at := a.aheadOf(h.ID, c.session, b)
	unlike := ""
	if at > 0 {
		if why, err := copyThereIs(ctx, api, c.file, b[:at]); linkDropped(api, err) {
			return err
		} else if why != "" {
			unlike, at = why, 0
		}
	}
	sent, err := a.sendConversation(ctx, api, c.pane, h, c.session, c.file, b, at)
	if linkDropped(api, err) {
		return err
	}
	if err != nil && at > 0 {
		sent, err = a.sendConversation(ctx, api, c.pane, h, c.session, c.file, b, 0)
		at = 0
	}
	if err != nil {
		return remEnvStepFailed("The conversation wasn't copied to "+h.Name, err)
	}
	fmt.Fprintf(c.log, "  %s sent\r\n", remenv.MB(sent))
	switch {
	case at > 0 && sent == 0:
		c.check("the conversation", "same: "+h.Name+" holds all "+remenv.MB(int64(len(b))))
	case at > 0:
		c.check("the conversation", "sent again: its last "+remenv.MB(int64(len(b))-at))
	case unlike != "":
		c.check("the conversation", "sent again whole: "+unlike+" · "+remenv.MB(sent))
	case a.aheadHad(h.ID, c.session):
		c.check("the conversation", "sent again whole: what went ahead isn't its start any more · "+remenv.MB(sent))
	default:
		c.check("the conversation", "sent whole: none of it went ahead · "+remenv.MB(sent))
	}
	if mac := a.macTranscript(c.session); mac != "" && strings.Contains(c.file, "/projects/") {
		m, err := openMacFolder(a.Files, filepath.Dir(filepath.Dir(mac)))
		if err != nil {
			return remEnvStepFailed("The conversation's subagents and tool results weren't copied to "+h.Name, err)
		}
		defer m.Close()
		if err := a.mergeMemoryToRemEnv(ctx, api, m, filepath.Join(filepath.Dir(mac), "memory"), path.Join(path.Dir(c.file), "memory"), core.ThisMac); err != nil {
			fmt.Fprintf(c.log, "  its memory wasn't copied: %s\r\n", err)
		}
		if err := a.sendSessionTree(ctx, api, m, filepath.Join(filepath.Dir(mac), c.session), path.Join(path.Dir(c.file), c.session), core.ThisMac); err != nil {
			return remEnvStepFailed("The conversation's subagents and tool results weren't copied to "+h.Name, err)
		}
	}
	if c.stepped {
		a.post(func() { a.stepEnd(a.now(), c.pane, "Conversation") })
	}
	return nil
}

func (a *App) readySandbox(ctx context.Context, api remenv.API, c moveCopy) error {
	h := c.remEnv
	step := c.step
	if step == "" && c.stepped {
		step = "Sandbox"
	}
	switch {
	case c.run != nil && step != "":
		c.run.enter(step, "built there once")
	case step == "Sandbox":
		a.post(func() { a.stepBegin(a.now(), c.pane, step, "bento's image on "+h.Name) })
	case step != "":
		a.post(func() { a.startStep(a.now(), c.pane, step, "built there once") })
	}
	build := func(what, tag, dockerfile string) error {
		there := false
		err := api.PrepareImage(ctx, tag, dockerfile, c.docker, func(p remenv.Progress) {
			if p.Text == tag+" is there" {
				there = true
			}
			fmt.Fprintf(c.log, "  %s\r\n", remenv.Line(p.Text, remenv.MaxDetail))
			if done, total, ok := buildCount(p.Text); ok && step != "" {
				words := what
				if step != "Sandbox" {
					words = readiedWords[what]
				}
				a.post(func() { a.stepCount(c.pane, step, words, done, total) })
			}
		})
		switch {
		case err != nil:
		case there:
			c.check(readiedWords[what], "same: "+h.Name+" has "+tag)
		default:
			c.check(readiedWords[what], "built again: "+tag)
		}
		return err
	}
	fmt.Fprintf(c.log, "Readying bento's sandbox image on %s (built there once)…\r\n", h.Name)
	if err := build("image", image.Tag(), image.Dockerfile()); err != nil {
		if errors.Is(err, remenv.ErrNoDocker) {
			fmt.Fprintf(c.log, "%s\r\n%s's tab has the ways to set Docker up there again.\r\n", err.Error(), h.Name)
			a.post(func() { a.remEnvDockerGone(h.ID) })
		}
		return err
	}
	if len(c.pkgs) > 0 {
		fmt.Fprintf(c.log, "Adding the space's packages on %s: %s…\r\n", h.Name, strings.Join(c.pkgs, ", "))
		if err := build("packages", image.PackagesTag(image.Tag(), c.pkgs), image.PackagesDockerfile(image.Tag(), c.pkgs)); err != nil {
			return err
		}
	}
	if step != "" && c.run == nil {
		a.post(func() { a.stepEnd(a.now(), c.pane, step) })
	}
	return nil
}

var readiedWords = map[string]string{"image": "bento's image", "packages": "the space's packages"}

var buildPrefix = regexp.MustCompile(`^#\d+\s+`)

func buildCount(line string) (done, total int, ok bool) {
	m := buildStep.FindStringSubmatch(buildPrefix.ReplaceAllString(strings.TrimSpace(line), ""))
	if m == nil {
		return 0, 0, false
	}
	d, t := m[1], m[2]
	if d == "" {
		d, t = m[3], m[4]
	}
	done, _ = strconv.Atoi(d)
	total, _ = strconv.Atoi(t)
	return done, total, total > 0
}

func (a *App) stepBegin(now time.Time, paneID core.ID, name, detail string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].Name == name && st.Steps[i].State == core.StepTodo {
			st.Steps[i].State, st.Steps[i].Began, st.Steps[i].Detail = core.StepNow, now, detail
		}
	}
	a.setStart(now, paneID, st)
}

func (a *App) stepEnd(now time.Time, paneID core.ID, name string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if s := &st.Steps[i]; s.Name == name && s.State == core.StepNow {
			s.State, s.Took = core.StepDone, now.Sub(s.Began)
		}
	}
	a.setStart(now, paneID, st)
}

func (a *App) stepCount(paneID core.ID, name, what string, done, total int) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if s := &st.Steps[i]; s.Name == name {
			s.Detail, s.Done, s.Total = what, done, total
		}
	}
	a.setStart(a.now(), paneID, st)
}

type startLog struct {
	a    *App
	pane core.ID
}

func (l startLog) Write(b []byte) (int, error) {
	line := strings.ReplaceAll(string(b), "\r", "")
	l.a.post(func() {
		st, ok := l.a.startOf(l.pane)
		if !ok || !st.Active() {
			return
		}
		st.Log += line
		if n := len(st.Log); n > core.StartLogMax {
			st.Log = st.Log[n-core.StartLogMax:]
		}
		l.a.setStart(l.a.now(), l.pane, st)
	})
	return len(b), nil
}

type startMade struct {
	mu     sync.Mutex
	things []madeThing
	term   string
	asked  bool
	dir    string
	root   string
}

type madeThing struct {
	what, path string
	ours       bool
}

func (m *startMade) add(what, p string) {
	if m == nil {
		return
	}
	clean := path.Clean(p)
	ours := m.root != "" && strings.HasPrefix(clean, path.Clean(m.root)+"/")
	m.mu.Lock()
	m.things = append(m.things, madeThing{what, clean, ours})
	m.mu.Unlock()
}

func (m *startMade) madeIfNew(ctx context.Context, api remenv.API, what, path string) {
	if m == nil {
		return
	}
	if _, err := api.StatFile(ctx, path, true); errors.Is(err, fs.ErrNotExist) {
		m.add(what, path)
	}
}

type cancelledStart struct {
	remEnv                  string
	removed, left           []string
	removedShort, leftShort []string
}

func (c *cancelledStart) Sentence() string {
	w := "Cancelled."
	switch {
	case len(c.removedShort) > 0 && len(c.leftShort) > 0:
		w += " Removed on " + c.remEnv + ": " + strings.Join(c.removedShort, ", ") + ". Left there: " + strings.Join(c.leftShort, "; ") + "."
	case len(c.removedShort) > 0:
		w += " Removed on " + c.remEnv + ": " + strings.Join(c.removedShort, ", ") + "."
	case len(c.leftShort) > 0:
		w += " Left on " + c.remEnv + ": " + strings.Join(c.leftShort, "; ") + "."
	default:
		w += " Nothing of it was made on " + c.remEnv + "."
	}
	return w
}

func leftWhy(err error) string {
	if strings.Contains(err.Error(), "not empty") {
		return "which wasn't empty"
	}
	return "which bento couldn't remove"
}

func (c *cancelledStart) Error() string {
	w := "cancelled: nothing runs there"
	if len(c.removed) > 0 {
		w += "; removed on " + c.remEnv + ": " + strings.Join(c.removed, ", ")
	}
	if len(c.left) > 0 {
		w += "; left on " + c.remEnv + ": " + strings.Join(c.left, ", ")
	}
	return remenv.Line(w, remenv.MaxDetail)
}

func (c *cancelledStart) Is(err error) bool { return err == errStartCancelled }

func remEnvLine(s string) string { return remenv.Line(s, remenv.MaxDetail/3) }

func (a *App) undoStart(api remenv.API, h core.RemEnv, m *startMade) error {
	out := &cancelledStart{remEnv: h.Name}
	if m == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	m.mu.Lock()
	term, asked, dir, things := m.term, m.asked, m.dir, slices.Clone(m.things)
	m.mu.Unlock()
	if term == "" && asked {
		if list, err := api.ListAgents(ctx); err == nil {
			for _, ag := range list {
				if ag.WorktreeDir == dir && (ag.Device == "" || ag.Device == h.Device) {
					term = ag.TerminalID
				}
			}
		}
	}
	if term != "" {
		if err := api.CloseTerminal(ctx, term); err != nil && !errors.Is(err, remenv.ErrNoTerminal) {
			out.left = append(out.left, "the agent it started, in "+remEnvLine(dir)+" ("+remEnvLine(err.Error())+")")
			out.leftShort = append(out.leftShort, "the agent it started, which bento couldn't end")
		} else {
			out.removed = append(out.removed, "the agent it started")
			out.removedShort = append(out.removedShort, "the agent it started")
		}
	}
	var unnamed []string
	for i := len(things) - 1; i >= 0; i-- {
		t := things[i]
		if !t.ours {
			unnamed = append(unnamed, t.what)
			continue
		}
		where := remEnvLine(t.path)
		if err := api.RemoveFile(ctx, t.path, false); err != nil && !errors.Is(err, fs.ErrNotExist) {
			out.left = append(out.left, t.what+" at "+where+" ("+remEnvLine(err.Error())+")")
			out.leftShort = append(out.leftShort, t.what+", "+leftWhy(err))
			continue
		}
		out.removed = append(out.removed, t.what+" ("+where+")")
		out.removedShort = append(out.removedShort, t.what)
	}
	if len(unnamed) > 0 {
		out.left = append([]string{unnamedLeft(unnamed, h.Name)}, out.left...)
		out.leftShort = append([]string{unnamedLeft(unnamed, h.Name)}, out.leftShort...)
	}
	return out
}

func unnamedLeft(whats []string, remEnv string) string {
	if len(whats) == 1 {
		return whats[0] + ", in a folder " + remEnv + " named (not removed: bento didn't name it)"
	}
	return strings.Join(whats[:len(whats)-1], ", ") + " and " + whats[len(whats)-1] + ", in folders " + remEnv + " named (not removed: bento didn't name them)"
}

func (a *App) undoStartOn(h core.RemEnv, m *startMade) error {
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		out := &cancelledStart{remEnv: h.Name}
		if m != nil {
			m.mu.Lock()
			for _, t := range m.things {
				where := "in a folder " + h.Name + " named"
				if t.ours {
					where = "at " + remEnvLine(t.path)
				}
				out.left = append(out.left, t.what+" "+where+" ("+h.Name+" doesn't answer)")
				out.leftShort = append(out.leftShort, t.what+", as "+h.Name+" doesn't answer")
			}
			m.mu.Unlock()
		}
		return out
	}
	defer release()
	return a.undoStart(api, h, m)
}
