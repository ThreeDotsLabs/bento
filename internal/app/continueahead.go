package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

type aheadCopy struct {
	n   int64
	sum [32]byte
}

func aheadKey(remEnv core.ID, session string) string { return string(remEnv) + "/" + session }

type aheadPass struct {
	mu sync.Mutex
	aheadDid
	there func(head string)
}

func (p *aheadPass) did() aheadDid {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.aheadDid
}

type aheadDid struct {
	ref, head string
	macDir    string
	conv      aheadCopy
	convFile  string
	memory    map[string][32]byte
	left      core.AheadLeft
}

func (p *aheadPass) note(f func(l *core.AheadLeft)) {
	p.mu.Lock()
	f(&p.left)
	p.mu.Unlock()
}

type aheadWords struct {
	mu    sync.Mutex
	steps map[string]string
	say   func(string)
	agent string
}

const aheadFailedKey = "9"

func (w *aheadWords) set(step, words string) {
	w.mu.Lock()
	if words == "" {
		delete(w.steps, step)
	} else {
		w.steps[step] = words
	}
	var keys []string
	for k := range w.steps {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts, failed []string
	for _, k := range keys {
		if strings.HasPrefix(k, aheadFailedKey) {
			failed = append(failed, w.steps[k])
			continue
		}
		parts = append(parts, w.steps[k])
	}
	w.mu.Unlock()
	line := strings.Join(parts, " · ")
	if len(failed) > 0 {
		if line != "" {
			line += " · "
		}
		line += strings.Join(failed, " ")
	}
	w.say(line)
}

func (w *aheadWords) failed(ctx context.Context, key, later string, err error) {
	if err == nil || ctx.Err() != nil {
		return
	}
	w.set(aheadFailedKey+key, AheadLaterWords(later, cmp.Or(w.agent, string(core.AgentClaude)), err))
}

func AheadLaterWords(later, agent string, err error) string {
	var over aheadOverError
	if errors.As(err, &over) {
		return over.what + " is over " + core.SizeWords(remenv.MaxWholeWrite) + ": bento sends it after " + agent + " stops, not ahead"
	}
	why := strings.TrimSuffix(remenv.Line(err.Error(), remenv.MaxDetail/2), ".")
	return later + " after " + agent + " stops, not ahead (" + why + ")"
}

type aheadOverError struct {
	what string
	size int64
}

func (e aheadOverError) Error() string {
	return e.what + " is " + core.SizeWords(e.size) + ", over the " + core.SizeWords(remenv.MaxWholeWrite) + " bento's server takes in one write"
}

type aheadSend struct {
	h           core.RemEnv
	remote      string
	volume      string
	docker      remenv.DockerAnswer
	pkgs        []string
	kind        core.AgentKind
	agent       string
	session     string
	macDir, ref string
	commits     int
	files       int
	space       core.Space
	settings    core.SandboxSettings
	syncOf      claudeSyncOf
	keys        []keyBinding
	before      string
	branch      string
	along       []string
}

type aheadBring struct {
	h               core.RemEnv
	copies          []remEnvCopy
	mine            remEnvCopy
	session         string
	src, macDir, to string
	dst             string
	image           *sandboxStart
	last            bool
}

func (a *App) sendAhead(run *continueRun, target core.Worktree) (step string) {
	link := a.RemEnvs.Link
	sp, own, caller, cok := a.State.Pane(run.caller)
	if !cok || link == nil || own.RemEnv == target.RemEnv {
		return ""
	}
	agentName := a.callerAgentName(run.caller)
	inTurn := ""
	if slices.ContainsFunc(append([]core.ID{run.caller}, run.ask.along...), a.State.TurnHeld) {
		inTurn = agentName
	}
	fresh := run.ask.pc.Fresh()
	var send *aheadSend
	var bring *aheadBring
	var wait, who string
	if target.RemEnv != "" {
		h, ok := a.State.RemEnv(target.RemEnv)
		if !ok {
			return ""
		}
		_, remote, ok := remenv.SplitRemEnvPath(target.Path)
		if !ok {
			return ""
		}
		docker := h.Docker
		if docker == "" {
			docker = remenv.AnswerAccount
		}
		send = &aheadSend{h: h, remote: remote, volume: target.AgentFolder(), docker: docker, pkgs: remEnvPackages(sp.Sandbox.Packages),
			kind: a.paneAgentKind(run.caller), agent: agentName, session: caller.SessionID, macDir: expandHome(a.Files, own.Path), ref: "HEAD",
			files: len(run.ask.pc.Files), space: sp, settings: a.startSettings(run.caller), syncOf: a.claudeSyncHeld(sp, a.startSettings(run.caller)),
			before: "before moving " + agentName + " to " + h.Name, branch: target.Branch}
		if fresh {
			send.session = ""
		}
		if fr, ok := a.Freshness(own.ID); ok {
			send.commits = fr.Ahead
		}
		if acc, _, ok := a.State.AccountFor(run.caller, send.kind); ok {
			send.keys = a.startKeyBindings(h, acc)
		}
		for _, pane := range run.ask.along {
			if _, _, p, ok := a.State.Pane(pane); ok && core.PlainSessionID(p.SessionID) {
				send.along = append(send.along, p.SessionID)
			}
		}
		step = stepAhead(h.Name, inTurn)
		wait, who = aheadWait(h.Name, inTurn)
	}
	if a.State.WorktreePlace(own).CopiesConversationsToThisMac() {
		h, c, ok := a.remEnvCopyOfMove(run.caller, fresh)
		if !ok {
			return ""
		}
		bring = &aheadBring{h: h, mine: c, session: caller.SessionID, src: own.Path, macDir: expandHome(a.Files, macDirOf(a.State, own.ID)), dst: expandHome(a.Files, target.Path)}
		if !fresh {
			bring.copies = append(bring.copies, c)
		}
		for _, pane := range run.ask.along {
			if _, ac, ok := a.remEnvCopyOf(pane); ok && ac.mac != c.mac {
				bring.copies = append(bring.copies, ac)
			}
		}
		if send != nil {
			send.macDir = bring.macDir
		} else {
			bring.last = true
			bring.image = a.macImageStart(run.caller, target)
			step = stepBringAhead(h.Name, inTurn)
			wait, who = bringWait(h.Name, inTurn)
		}
	}
	pass := &aheadPass{}
	if bring != nil {
		pass.ref, pass.macDir = fromRemEnvRefs+randomRunID(), bring.macDir
	}
	if chk := a.aheadOwnCheckOf(run, own, target); chk != nil {
		pass.there = func(head string) { a.post(func() { a.startAheadOwn(run, chk, head) }) }
	}
	callerID := run.caller
	words := &aheadWords{steps: map[string]string{}, agent: agentName, say: func(w string) {
		a.post(func() {
			_ = a.Dispatch(a.now(), core.ContinueGoing{PaneID: callerID, Words: w, Step: step, Detail: w, Wait: wait, Who: who})
		})
	}}
	done := make(chan struct{})
	ctx, stop := moveContext()
	run.ahead, run.aheadStop, run.pass = done, stop, pass
	a.background(func() {
		defer close(done)
		brought := make(chan struct{})
		var wg sync.WaitGroup
		if send != nil {
			wg.Add(1)
			crash.Go("continueahead", func() {
				defer wg.Done()
				a.sendAheadTo(ctx, send, pass, words, brought, bring != nil)
			})
		}
		if bring != nil {
			a.bringAhead(ctx, bring, pass, words)
		}
		close(brought)
		wg.Wait()
	})
	return step
}

func (a *App) sendAheadTo(ctx context.Context, s *aheadSend, pass *aheadPass, words *aheadWords, brought <-chan struct{}, second bool) {
	h := s.h
	if api, release, err := a.remEnvAPIAsked(h); err == nil {
		_, done, err := a.remEnvServerFirst(ctx, h, api, serverFirstSay{
			before:     s.before,
			updating:   func(_ uint64, detail string) { words.set("0server", "bento's server on "+h.Name+" · "+detail) },
			notUpdated: func(why string) { words.failed(ctx, "0server", "bento updates its server on "+h.Name, errors.New(why)) },
		})
		words.set("0server", "")
		words.failed(ctx, "0server", "bento updates its server on "+h.Name, err)
		if done != nil {
			done()
		}
		release()
	} else {
		words.failed(ctx, "0link", "bento reaches "+h.Name, err)
		return
	}
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Add(1)
		crash.Go("continueahead", func() {
			defer wg.Done()
			f()
		})
	}
	switch s.kind {
	case core.AgentClaude:
		run(func() { a.claudeAhead(ctx, h, words) })
	case core.AgentOpencode:
		run(func() { a.opencodeAhead(ctx, h, words) })
	}
	run(func() {
		if second {
			<-brought
			pass.mu.Lock()
			s.ref = pass.ref
			ok := pass.head != ""
			pass.mu.Unlock()
			if !ok {
				return
			}
		}
		words.set("1code", "its commits to "+h.Name)
		var went int64
		head, err := a.bringRefToRemEnv(ctx, s.macDir, remenv.RemEnvPath(string(h.ID), s.remote), s.ref, func(n int64) {
			went = n
			words.set("1code", "its commits to "+h.Name+" · "+remenv.MB(n))
		})
		if s.session != "" {
			a.noteForkCode(s.session, codeWords(h.Name, s.commits, s.files, went))
		}
		words.set("1code", "")
		if err == nil {
			pass.note(func(l *core.AheadLeft) { l.Commits = s.branch })
			if pass.there != nil && ctx.Err() == nil {
				pass.there(head)
			}
		}
		words.failed(ctx, "1code", "bento sends its commits", err)
	})
	run(func() {
		if second {
			<-brought
		}
		for _, session := range append([]string{s.session}, s.along...) {
			wrote, err := a.conversationAhead(ctx, h, s.volume, s.remote, session, words)
			if err != nil {
				words.failed(ctx, "2conv", "bento sends the conversation", err)
			}
			if wrote {
				pass.note(func(l *core.AheadLeft) { l.Conversations++ })
			}
		}
	})
	run(func() {
		words.set("3sandbox", "bento's image on "+h.Name)
		img, err := a.imageAhead(ctx, h, s.docker, s.pkgs)
		words.set("3sandbox", "")
		if err != nil {
			words.failed(ctx, "3sandbox", "bento readies its image on "+h.Name, err)
			return
		}
		if len(s.space.Sandbox.Toolchains) == 0 {
			return
		}
		words.set("4tools", "the space's tools on "+h.Name)
		defer words.set("4tools", "")
		api, release, err := a.remEnvAPIAsked(h)
		if err != nil {
			words.failed(ctx, "4tools", "bento installs the space's tools", err)
			return
		}
		defer release()
		_, _, err = a.remEnvSpaceTools(ctx, api, h, s.space, s.settings, img, s.docker, io.Discard, false)
		words.failed(ctx, "4tools", "bento installs the space's tools", err)
	})
	if s.kind == core.AgentClaude {
		run(func() {
			words.set("5claude", "~/.claude to "+h.Name)
			defer words.set("5claude", "")
			api, release, err := a.remEnvAPIAsked(h)
			if err != nil {
				words.failed(ctx, "5claude", "bento copies ~/.claude", err)
				return
			}
			defer release()
			cfg, err := api.AgentConfig(ctx, s.volume)
			wrote := 0
			if err == nil {
				_, wrote, err = a.syncRemEnvConfigWrote(ctx, rawAPI(api), cfg, h.Name, s.syncOf, nil)
			}
			if wrote > 0 {
				pass.note(func(l *core.AheadLeft) { l.ClaudeFiles = true })
			}
			words.failed(ctx, "5claude", "bento copies ~/.claude", err)
		})
	}
	if len(s.keys) > 0 {
		run(func() {
			words.set("6keys", "the keys to "+h.Name)
			defer words.set("6keys", "")
			api, release, err := a.remEnvAPIAsked(h)
			if err != nil {
				words.failed(ctx, "6keys", "bento hands over the keys", err)
				return
			}
			defer release()
			handed, err := a.freshenRemEnvKeysN(ctx, api, h, s.keys, false)
			if handed > 0 {
				pass.note(func(l *core.AheadLeft) { l.Keys = true })
			}
			words.failed(ctx, "6keys", "bento hands over the keys", err)
		})
	}
	wg.Wait()
}

func (a *App) conversationAhead(ctx context.Context, h core.RemEnv, volume, remote, session string, words *aheadWords) (wrote bool, err error) {
	if !core.PlainSessionID(session) {
		return false, nil
	}
	conv := a.macTranscript(session)
	if conv == "" {
		return false, nil
	}
	b, err := readTranscript(a.Files, conv)
	if err != nil {
		return false, err
	}
	if len(b) > remenv.MaxWholeWrite {
		return false, aheadOverError{what: "the conversation", size: int64(len(b))}
	}
	words.set("2conv", "its conversation to "+h.Name+" · "+remenv.MB(int64(len(b))))
	defer words.set("2conv", "")
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return false, err
	}
	defer release()
	cfg, err := api.AgentConfig(ctx, volume)
	if err != nil {
		return false, err
	}
	dir := path.Join(cfg, "projects", sandbox.ProjectDirName(remote))
	if err := api.MakeDir(ctx, dir); err != nil && !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	if keepThereApart(ctx, api, path.Join(dir, session+".jsonl"), b, h.Name) != nil {
		return false, nil
	}
	if _, err := api.WriteFileCompressed(ctx, path.Join(dir, session+".jsonl"), b, 0o600); err != nil {
		if strings.Contains(err.Error(), "unpacked, the data is over") {
			return false, aheadOverError{what: "the conversation", size: int64(len(b))}
		}
		return false, err
	}
	st := a.remEnvsState()
	st.mu.Lock()
	if st.ahead == nil {
		st.ahead = map[string]aheadCopy{}
	}
	st.ahead[aheadKey(h.ID, session)] = aheadCopy{n: int64(len(b)), sum: sha256.Sum256(b)}
	st.mu.Unlock()
	return true, nil
}

func (a *App) imageAhead(ctx context.Context, h core.RemEnv, docker remenv.DockerAnswer, pkgs []string) (string, error) {
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return "", err
	}
	defer release()
	if err := api.PrepareImage(ctx, image.Tag(), image.Dockerfile(), docker, func(remenv.Progress) {}); err != nil {
		return "", err
	}
	if len(pkgs) == 0 {
		return image.Tag(), nil
	}
	tag := image.PackagesTag(image.Tag(), pkgs)
	return tag, api.PrepareImage(ctx, tag, image.PackagesDockerfile(image.Tag(), pkgs), docker, func(remenv.Progress) {})
}

func (a *App) bringAhead(ctx context.Context, b *aheadBring, pass *aheadPass, words *aheadWords) {
	h := b.h
	var wg sync.WaitGroup
	if b.image != nil {
		wg.Add(1)
		crash.Go("continueahead", func() {
			defer wg.Done()
			words.set("3macimage", "the sandbox's image on This Mac")
			defer words.set("3macimage", "")
			_, err := a.macImageAhead(ctx, b.image)
			words.failed(ctx, "3macimage", "bento readies the sandbox's image on This Mac", err)
		})
	}
	if len(b.copies) > 0 {
		wg.Add(1)
		crash.Go("continueahead", func() {
			defer wg.Done()
			words.set("2conv", "its conversation from "+h.Name)
			defer words.set("2conv", "")
			for _, c := range b.copies {
				if err := a.copyRemEnvConversations(ctx, h, c); err != nil {
					words.failed(ctx, "2conv", "bento brings the conversation", err)
					return
				}
				pass.note(func(l *core.AheadLeft) { l.Conversations++ })
			}
			mine := b.copies[0]
			if file := filepath.Join(mine.mac, b.session+".jsonl"); !mine.codex && core.PlainSessionID(b.session) {
				if data, err := readTranscript(a.Files, file); err == nil {
					pass.mu.Lock()
					pass.conv, pass.convFile = aheadCopy{n: int64(len(data)), sum: sha256.Sum256(data)}, file
					pass.mu.Unlock()
				}
			}
			if mine.codex {
				return
			}
			words.set("2conv", "its memory from "+h.Name)
			wrote, err := a.memoryAhead(ctx, h, mine, b.dst)
			pass.mu.Lock()
			pass.memory = wrote
			pass.left.Memory = pass.left.Memory || len(wrote) > 0
			pass.mu.Unlock()
			words.failed(ctx, "2memory", "bento brings its memory", err)
		})
	}
	words.set("1code", "its commits from "+h.Name)
	head, err := a.bringToMacRef(ctx, b.src, b.macDir, "HEAD", pass.ref, func(s bringSeen) {
		if s.packing {
			words.set("1code", "its commits from "+h.Name+" · "+h.Name+" is packing them")
			return
		}
		words.set("1code", "its commits from "+h.Name+" · "+remenv.MB(s.done))
	})
	words.set("1code", "")
	if err == nil {
		pass.mu.Lock()
		pass.head = head
		pass.mu.Unlock()
		if b.last && pass.there != nil && ctx.Err() == nil {
			pass.there(head)
		}
	} else if ctx.Err() == nil {
		a.dropAheadRef(pass)
	}
	words.failed(ctx, "1code", "bento sends its commits", err)
	wg.Wait()
}

func (a *App) memoryAhead(ctx context.Context, h core.RemEnv, c remEnvCopy, dst string) (map[string][32]byte, error) {
	home, err := a.macClaudeHome()
	if err != nil {
		return nil, err
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return nil, err
	}
	defer release()
	m, err := openMacFolder(a.Files, filepath.Join(home, "projects"))
	if err != nil {
		return nil, err
	}
	defer m.Close()
	return a.mergeMemoryOver(ctx, api, path.Join(c.cfg, "projects", c.folder, "memory"), m, filepath.Join(home, "projects", sandbox.ProjectDirName(dst), "memory"), h.Name, nil)
}

func (a *App) dropAheadRef(pass *aheadPass) {
	if pass == nil || pass.ref == "" || pass.macDir == "" {
		return
	}
	mac := a.realAt(pass.macDir)
	ctx := context.Background()
	if refs, err := mac.Resolve(ctx, git.Ref(pass.ref)); err == nil {
		if old := refs[git.Ref(pass.ref)]; old != "" {
			_ = mac.UpdateRef(ctx, git.Ref(pass.ref), "", old, "bento: the move ended")
		}
	}
}

func (a *App) aheadOf(remEnv core.ID, session string, b []byte) (rest []byte, at int64) {
	st := a.remEnvsState()
	st.mu.Lock()
	c, ok := st.ahead[aheadKey(remEnv, session)]
	st.mu.Unlock()
	if !ok || c.n <= 0 || c.n > int64(len(b)) || sha256.Sum256(b[:c.n]) != c.sum {
		return b, 0
	}
	return b[c.n:], c.n
}

func (a *App) aheadHad(remEnv core.ID, session string) bool {
	st := a.remEnvsState()
	st.mu.Lock()
	defer st.mu.Unlock()
	_, ok := st.ahead[aheadKey(remEnv, session)]
	return ok
}

func (a *App) claudeAhead(parent context.Context, h core.RemEnv, words *aheadWords) {
	link := a.RemEnvs.Link
	if link == nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	defer cancel()
	store := a.claudeStore()
	version, err := a.agentVersion(ctx, a.claudeRelease())
	if err != nil {
		return
	}
	dir, err := store.Ensure(ctx, version, claudebin.Platform(h.Facts.Arch, false), nil)
	if err != nil {
		words.failed(parent, "0claude", "bento sends Claude Code "+version, err)
		return
	}
	path := filepath.Join(dir, "claude")
	sum, err := a.fileSHA256(path)
	if err != nil {
		return
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return
	}
	there, err := api.HasClaude(ctx, version, sum)
	release()
	if err != nil || there || ctx.Err() != nil {
		return
	}
	program, err := a.Files.ReadFile(path)
	if err != nil {
		return
	}
	words.set("0claude", "Claude Code "+version+" to "+h.Name+" · "+remenv.MB(int64(len(program))))
	defer words.set("0claude", "")
	err = link.PutClaude(ctx, h.Name, h.Target, version, program, sum, func(remenv.Sent) {})
	words.failed(parent, "0claude", "bento sends Claude Code "+version, err)
}

func (a *App) opencodeAhead(parent context.Context, h core.RemEnv, words *aheadWords) {
	link := a.RemEnvs.Link
	if link == nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	defer cancel()
	prog, err := a.remEnvOpencodeProgram(h)(ctx, io.Discard)
	if err != nil {
		return
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return
	}
	there, err := api.HasOpencode(ctx, prog.version, prog.sum)
	release()
	if err != nil || there || ctx.Err() != nil {
		return
	}
	words.set("0opencode", "OpenCode "+prog.version+" to "+h.Name+" · "+remenv.MB(prog.size))
	defer words.set("0opencode", "")
	f, err := a.Files.Open(prog.file)
	if err != nil {
		return
	}
	defer f.Close()
	err = link.PutOpencode(ctx, h.Name, h.Target, prog.version, f, prog.size, prog.sum, func(remenv.Sent) {})
	words.failed(parent, "0opencode", "bento sends OpenCode "+prog.version, err)
}

func codeWords(host string, commits, files int, bytes int64) string {
	words := "only what " + host + " doesn't have"
	var counts []string
	if commits > 0 {
		counts = append(counts, plural(commits, "commit", "commits"))
	}
	if files > 0 {
		counts = append(counts, plural(files, "file", "files"))
	}
	if len(counts) > 0 {
		words += " · " + strings.Join(counts, ", ")
	}
	if bytes > 0 {
		words += " · " + remenv.MB(bytes)
	}
	return words
}

func (a *App) whenAheadEnds(run *continueRun, step string) {
	done := run.ahead
	if done == nil {
		return
	}
	a.background(func() {
		<-done
		a.post(func() {
			if a.continues[run.caller] != run || run.starting || run.ended {
				return
			}
			_ = a.Dispatch(a.now(), core.MoveTargetReady{PaneID: run.caller, Step: step})
		})
	})
}
