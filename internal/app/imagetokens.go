package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
)

const tokenLookEvery = 2 * time.Second

const tokenReadChunk = 8 << 20

const maxTokenLine = 512 << 20

type tokenImages struct {
	session  string
	conv     string
	read     int64
	inConv   map[int]agent.ClaudeImage
	pasted   map[int]string
	opened   map[string]string
	sent     []codexSent
	reading  bool
	lookedAt time.Time
}

type codexSent struct {
	text   string
	images []core.PromptImage
}

func (a *App) tokensOf(pane core.ID, session string) *tokenImages {
	if a.tokens == nil {
		a.tokens = map[core.ID]*tokenImages{}
	}
	ti := a.tokens[pane]
	if ti == nil || ti.session != session {
		var sent []codexSent
		if ti != nil {
			sent = ti.sent
		}
		ti = &tokenImages{session: session, inConv: map[int]agent.ClaudeImage{}, pasted: map[int]string{}, opened: map[string]string{}, sent: sent}
		a.tokens[pane] = ti
	}
	return ti
}

func (a *App) TokenImage(pane core.ID, n int, line string) (img core.TokenImage, found, pending bool) {
	_, _, p, ok := a.State.Pane(pane)
	if !ok {
		return core.TokenImage{}, false, false
	}
	if _, ok := a.State.AgentForPane(pane); !ok {
		return core.TokenImage{}, false, false
	}
	ti := a.tokensOf(pane, p.SessionID)
	kind := a.paneAgentKind(pane)
	if f, _ := core.FactsOf(kind); f.SessionControls {
		path, ok := codexToken(ti.sent, n, line)
		return core.TokenImage{N: n, Key: pictureFileKey(path), Path: path}, ok, false
	}
	if path, ok := ti.pasted[n]; ok {
		return core.TokenImage{N: n, Key: pictureFileKey(path), Path: path}, true, false
	}
	if im, ok := ti.inConv[n]; ok {
		key := convKey(ti.conv, im)
		return core.TokenImage{N: n, Key: key, Path: ti.opened[key]}, true, false
	}
	switch {
	case kind != core.AgentClaude || !core.PlainSessionID(p.SessionID):
		return core.TokenImage{}, false, false
	case ti.reading:
		return core.TokenImage{}, false, true
	case !ti.lookedAt.IsZero() && a.now().Sub(ti.lookedAt) < tokenLookEvery:
		return core.TokenImage{}, false, false
	}
	a.readConversation(pane, ti)
	return core.TokenImage{}, false, ti.reading
}

func (a *App) readConversation(pane core.ID, ti *tokenImages) {
	ti.reading = true
	conv, from, session := ti.conv, ti.read, ti.session
	own := a.ownConversations(pane)
	fetch := a.claimRemEnvFetch(pane)
	a.background(func() {
		if fetch != nil {
			fetch()
		}
		if conv == "" {
			conv = a.macTranscript(session)
			if conv == "" && own != "" {
				if m := agent.TranscriptFiles(a.Files, own, session+".jsonl"); len(m) > 0 {
					conv = m[0]
				}
			}
		}
		var found []agent.ClaudeImage
		read := from
		var err error
		if conv != "" {
			found, read, err = a.readClaudeImages(conv, from)
		}
		a.post(func() {
			ti.reading, ti.lookedAt = false, a.now()
			if a.tokens[pane] != ti {
				return
			}
			if err != nil {
				slog.Warn("image hover: reading claude's conversation", "file", conv, "err", err)
				return
			}
			if read < ti.read {
				clear(ti.inConv)
			}
			ti.conv, ti.read = conv, read
			for _, im := range found {
				ti.inConv[im.N] = im
			}
		})
	})
}

func (a *App) claimRemEnvFetch(pane core.ID) func() {
	h := a.remEnvsState()
	if h.copying {
		return nil
	}
	remEnv, c, ok := a.remEnvCopyOf(pane)
	if !ok || c.codex {
		return nil
	}
	h.copying = true
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), tokenFetchWait)
		defer cancel()
		if err := a.copyRemEnvConversations(ctx, remEnv, c); err != nil {
			slog.Info("image hover: copying the conversation from the host", "host", remEnv.Name, "err", err)
		}
		a.post(func() { h.copying = false })
	}
}

const tokenFetchWait = 30 * time.Second

func (a *App) ownConversations(pane core.ID) string {
	sp, _, p, ok := a.State.Pane(pane)
	if !ok {
		return ""
	}
	if sb := a.paneSandbox(sp, p); sb.On() && sb.Type == core.SandboxMac && sb.Home == core.HomeNone {
		return a.macDirs(sp.ID).claude
	}
	return ""
}

func (a *App) readClaudeImages(conv string, from int64) ([]agent.ClaudeImage, int64, error) {
	f, err := openTranscript(a.Files, conv)
	if err != nil {
		return nil, from, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, from, err
	}
	if st.Size() < from {
		from = 0
	}
	var found []agent.ClaudeImage
	chunk := tokenReadChunk
	for from < st.Size() {
		buf := make([]byte, min(int64(chunk), st.Size()-from))
		n, err := f.ReadAt(buf, from)
		if err != nil && !errors.Is(err, io.EOF) {
			return found, from, err
		}
		more, read := agent.ClaudeImages(buf[:n], from)
		found = append(found, more...)
		if read == from {
			if from+int64(n) >= st.Size() || chunk >= maxTokenLine {
				break
			}
			chunk *= 2
			continue
		}
		from = read
	}
	return found, from, nil
}

func (a *App) notePasted(pane core.ID, session string, paths []string, missed []int, screen string) {
	top := 0
	for _, m := range screenImageToken.FindAllStringSubmatch(screen, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil {
			top = max(top, n)
		}
	}
	var took []string
	for i, p := range paths {
		if !containsInt(missed, i) {
			took = append(took, p)
		}
	}
	if top < len(took) {
		return
	}
	ti := a.tokensOf(pane, session)
	for i, p := range took {
		ti.pasted[top-len(took)+1+i] = p
	}
}

var screenImageToken = regexp.MustCompile(`\[Image #(\d{1,6})\]`)

func containsInt(xs []int, x int) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func (a *App) noteCodexSent(pane core.ID, text string, images []core.PromptImage) {
	if len(images) == 0 {
		return
	}
	_, _, p, ok := a.State.Pane(pane)
	if !ok {
		return
	}
	ti := a.tokensOf(pane, p.SessionID)
	ti.sent = append(ti.sent, codexSent{text: text, images: images})
	if len(ti.sent) > 200 {
		ti.sent = ti.sent[len(ti.sent)-200:]
	}
}

func codexToken(sent []codexSent, n int, line string) (string, bool) {
	words := spoken(line)
	path := ""
	for _, m := range sent {
		if !strings.Contains(spoken(m.text), words) {
			continue
		}
		for _, im := range m.images {
			if im.N != n {
				continue
			}
			if path != "" && path != im.Path {
				return "", false
			}
			path = im.Path
		}
	}
	return path, path != ""
}

func spoken(s string) string {
	s = strings.TrimLeftFunc(s, func(r rune) bool {
		return r != '[' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.Join(strings.Fields(s), " ")
}

func pictureFileKey(path string) string { return "file\x00" + path }

func convKey(conv string, im agent.ClaudeImage) string {
	return fmt.Sprintf("conv\x00%s\x00%d\x00%d\x00%d", conv, im.Offset, im.Len, im.Index)
}

func (a *App) tokenBytes(key string) ([]byte, error) {
	parts := strings.Split(key, "\x00")
	switch {
	case len(parts) == 2 && parts[0] == "file":
		return a.Files.ReadFile(parts[1])
	case len(parts) == 5 && parts[0] == "conv":
		off, err1 := strconv.ParseInt(parts[2], 10, 64)
		n, err2 := strconv.Atoi(parts[3])
		idx, err3 := strconv.Atoi(parts[4])
		if err := errors.Join(err1, err2, err3); err != nil {
			return nil, fmt.Errorf("reading the picture's place %q: %w", key, err)
		}
		f, err := a.Files.Open(parts[1])
		if err != nil {
			return nil, err
		}
		defer f.Close()
		line := make([]byte, n)
		if _, err := f.ReadAt(line, off); err != nil {
			return nil, fmt.Errorf("reading claude's conversation %s: %w", parts[1], err)
		}
		return agent.ClaudeImageIn(line, idx)
	}
	return nil, fmt.Errorf("no picture is kept as %q", key)
}

func (a *App) TokenPicture(key string) (pic diffimage.Picture, ok bool) {
	a.images.mu.Lock()
	e := a.images.entry("token\x00" + key)
	pic, ok = e.neu, e.ok
	start := !e.reading && !e.ok
	if start {
		e.reading = true
	}
	a.images.mu.Unlock()
	if !start {
		return pic, ok
	}
	a.background(func() {
		var p diffimage.Picture
		b, err := a.tokenBytes(key)
		switch {
		case err == nil:
			p = diffimage.Decode(b, false)
		case errors.Is(err, os.ErrNotExist):
			p = diffimage.Picture{Missing: true}
		default:
			p = diffimage.Picture{Err: err.Error()}
		}
		a.post(func() {
			a.images.mu.Lock()
			defer a.images.mu.Unlock()
			e.reading = false
			e.neu, e.ok = p, true
		})
	})
	return pic, ok
}

func (a *App) openTokenImage(pane core.ID, key string, system bool) {
	open := func(path string) {
		a.afterReads(func(l *pathLook) {
			if system || !a.openInEditor(l, pane, path, "") {
				a.openInSystem(l, path, func(string) {})
			}
		})
	}
	if path, ok := strings.CutPrefix(key, "file\x00"); ok {
		open(path)
		return
	}
	ti := a.tokens[pane]
	if ti != nil && ti.opened[key] != "" {
		if _, err := a.Files.Stat(ti.opened[key]); err == nil {
			open(ti.opened[key])
			return
		}
	}
	dir, now := a.promptImagesDir(), a.now()
	a.background(func() {
		b, err := a.tokenBytes(key)
		var path string
		if err == nil {
			if err = a.Files.MkdirAll(dir, 0o700); err == nil {
				path, err = savePicture(a.Files, dir, b, now, 0, "")
				prunePictures(a.Files, dir, keepPromptImages)
			}
		}
		a.post(func() {
			if err != nil {
				a.saidOnPaste(a.now(), "The picture can't be opened", err.Error())
				return
			}
			if ti != nil {
				ti.opened[key] = path
			}
			open(path)
		})
	})
}
