package app

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

const promptHead = 128 << 10

const promptRetry = 5 * time.Second

const promptWithin = 30 * time.Second

type convPrompts struct {
	got     map[string]string
	want    []string
	asked   []string
	reading bool
	down    time.Time
	reads   int
}

func (a *App) WantRemEnvConversationPrompts(id core.ID, sessions []string) {
	st := a.remEnvsState()
	if st.prompts == nil {
		st.prompts = map[core.ID]*convPrompts{}
	}
	p := st.prompts[id]
	if p == nil {
		p = &convPrompts{got: map[string]string{}}
		st.prompts[id] = p
	}
	p.want = slices.Clone(sessions)
	a.readPrompts(id)
}

func (a *App) ForgetRemEnvConversationPrompts(id core.ID) {
	st := a.remEnvsState()
	p := st.prompts[id]
	if p == nil {
		return
	}
	if len(p.asked) == 0 {
		delete(st.prompts, id)
		return
	}
	p.want = nil
	for s := range p.got {
		if !slices.Contains(p.asked, s) {
			delete(p.got, s)
		}
	}
}

func (a *App) wantAskedPrompts(id core.ID) {
	st := a.remEnvsState()
	q, ok := st.serverAsks[id]
	l := st.conversations[id]
	if !ok || l == nil {
		return
	}
	paths := map[string]bool{}
	for _, f := range q.Conversations {
		paths[f.Path] = true
	}
	var sessions []string
	for _, r := range l.Rows {
		if slices.ContainsFunc(r.Files, func(f string) bool { return paths[f] }) {
			sessions = append(sessions, r.Session)
		}
	}
	if len(sessions) == 0 {
		return
	}
	if st.prompts == nil {
		st.prompts = map[core.ID]*convPrompts{}
	}
	p := st.prompts[id]
	if p == nil {
		p = &convPrompts{got: map[string]string{}}
		st.prompts[id] = p
	}
	p.asked = sessions
	a.readPrompts(id)
}

func (a *App) forgetAskedPrompts(id core.ID) {
	st := a.remEnvsState()
	p := st.prompts[id]
	if p == nil {
		return
	}
	asked := p.asked
	p.asked = nil
	if len(p.want) == 0 {
		delete(st.prompts, id)
		return
	}
	for _, s := range asked {
		if !slices.Contains(p.want, s) {
			delete(p.got, s)
		}
	}
}

func (a *App) RemEnvConversationPromptReads(id core.ID) int {
	if p := a.remEnvsState().prompts[id]; p != nil {
		return p.reads
	}
	return 0
}

func (a *App) readPrompts(id core.ID) {
	st := a.remEnvsState()
	p := st.prompts[id]
	h, ok := a.State.RemEnv(id)
	l := st.conversations[id]
	if p == nil || p.reading || !ok || l == nil || a.RemEnvs.Link == nil || a.now().Before(p.down) {
		return
	}
	for _, s := range slices.Concat(p.want, p.asked) {
		if _, done := p.got[s]; done {
			continue
		}
		i := slices.IndexFunc(l.Rows, func(r core.RemEnvConversation) bool { return r.Session == s })
		if i < 0 {
			continue
		}
		file, read := promptFile(l.Rows[i])
		if file == "" {
			p.got[s] = ""
			continue
		}
		p.reading = true
		p.reads++
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), promptWithin)
			defer cancel()
			title, err := a.readPrompt(ctx, h, file, read)
			a.post(func() {
				q := a.remEnvsState().prompts[id]
				if q != p {
					return
				}
				p.reading = false
				if errors.Is(err, fs.ErrNotExist) {
					err, title = nil, ""
				}
				if err != nil {
					p.down = a.now().Add(promptRetry)
					a.background(func() {
						time.Sleep(promptRetry)
						a.post(func() { a.readPrompts(id) })
					})
					return
				}
				p.got[s] = title
				a.readPrompts(id)
			})
		})
		return
	}
}

func promptFile(r core.RemEnvConversation) (string, func([]byte) string) {
	read := agent.ConversationTitle(r.Kind)
	if f, ok := sessionInfoFile(r); ok {
		return f, read
	}
	switch r.Kind {
	case core.AgentClaude:
		for _, f := range r.Files {
			if path.Base(f) == r.Session+".jsonl" && !strings.Contains(f, "/"+r.Session+"/") {
				return f, read
			}
		}
	case core.AgentCodex:
		for _, f := range r.Files {
			if codexRolloutID.MatchString(path.Base(f)) {
				return f, read
			}
		}
	}
	return "", nil
}

func sessionInfoFile(r core.RemEnvConversation) (string, bool) {
	for _, f := range r.Files {
		if path.Base(f) == r.Session+".json" && path.Base(path.Dir(path.Dir(f))) == "session" {
			return f, true
		}
	}
	return "", false
}

func (a *App) readPrompt(ctx context.Context, h core.RemEnv, file string, read func([]byte) string) (string, error) {
	api, release, err := a.remEnvAPI(h)
	if err != nil {
		return "", err
	}
	defer release()
	var head []byte
	if h.Revision >= remenvapi.ReadPieceSince {
		head, _, err = api.ReadFilePiece(ctx, file, 0, promptHead)
	} else {
		head, _, err = api.ReadFileAt(ctx, file, 0)
	}
	if err != nil {
		return "", err
	}
	return core.PromptTitle(read(head[:min(len(head), promptHead)])), nil
}
