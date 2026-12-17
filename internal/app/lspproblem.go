package app

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

const (
	problemAsk     = "ask"
	problemHealth  = "health"
	problemFolder  = "folder:"
	problemMessage = "message"
	problemDeps    = "deps"
	problemRelease = "release"
)

type langProblem struct {
	source string
	verb   string
	said   string
	stops  bool
	ask    []string
	answer func(string)
}

func problemRank(source string) int {
	switch {
	case source == problemAsk:
		return 0
	case source == problemRelease:
		return 1
	case source == problemHealth:
		return 1
	case strings.HasPrefix(source, problemFolder):
		return 2
	}
	return 3
}

func (s *langSession) setProblemLocked(p langProblem) {
	for i := range s.problems {
		if s.problems[i].source == p.source {
			s.problems[i] = p
			return
		}
	}
	s.problems = append(s.problems, p)
}

func (s *langSession) clearProblemLocked(source string) {
	for i := range s.problems {
		if s.problems[i].source == source {
			s.problems = append(s.problems[:i], s.problems[i+1:]...)
			return
		}
	}
}

func (a *App) problemTextLocked(s *langSession, p langProblem) string {
	who := s.adapter.Name()
	if p.ask != nil {
		return who + ": " + fullStop(p.said)
	}
	if p.source == problemRelease {
		return fullStop(p.said)
	}
	cause := langCause(p.said)
	if cause == "" {
		cause = s.cause
	}
	place := "the project"
	if sp, ok := a.State.Space(s.space); ok {
		place = sp.Name
	}
	switch {
	case cause != "":
		return who + " couldn't " + p.verb + " " + place + ": " + fullStop(cause)
	case p.said != "":
		return who + ": " + fullStop(p.said)
	}
	return who + " couldn't " + p.verb + " " + place + ". Its log says what it said."
}

func (a *App) shownProblemLocked(s *langSession) (langProblem, string, bool) {
	var best *langProblem
	var text string
	for i := range s.problems {
		p := &s.problems[i]
		t := a.problemTextLocked(s, *p)
		if s.dismissed[p.source] == t {
			continue
		}
		if best == nil || problemRank(p.source) < problemRank(best.source) {
			best, text = p, t
		}
	}
	if best == nil {
		return langProblem{}, "", false
	}
	return *best, text, true
}

func (a *App) langStatusProblemLocked(st *lang.Status, s *langSession) {
	st.Log = s.log.pathOf()
	if p, text, ok := a.shownProblemLocked(s); ok {
		st.Problem, st.ProblemAsk, st.ProblemSource = text, p.ask, p.source
	}
}

func (a *App) langNotifyLocked(s *langSession, method string, params json.RawMessage) {
	switch method {
	case "language/status":
		var p struct{ Type, Message string }
		if json.Unmarshal(params, &p) != nil || p.Type != "ProjectStatus" {
			return
		}
		s.imported = true
		if p.Message == "OK" {
			s.clearProblemLocked(problemHealth)
			return
		}
		a.raiseLocked(s, langProblem{source: problemHealth, verb: "import", stops: true})
	case "experimental/serverStatus":
		var p struct {
			Health  string `json:"health"`
			Message string `json:"message"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		if p.Health == "ok" || p.Health == "" {
			s.clearProblemLocked(problemHealth)
			return
		}
		a.raiseLocked(s, langProblem{source: problemHealth, verb: "load", said: langFirstLine(p.Message), stops: p.Health == "error"})
	case "intellij/workspaceImportState":
		var p struct {
			Phase   string `json:"phase"`
			Folders []struct {
				Status  string `json:"status"`
				Message string `json:"message"`
			} `json:"folders"`
		}
		if json.Unmarshal(params, &p) != nil || p.Phase != "FINISHED" {
			return
		}
		for _, f := range p.Folders {
			if f.Status == "FAILED" {
				a.raiseLocked(s, langProblem{source: problemHealth, verb: "import", said: f.Message, stops: true})
				return
			}
		}
		if !s.importFailed {
			s.clearProblemLocked(problemHealth)
		}
	case "intellij/importLog":
		var p struct {
			Message string `json:"message"`
			Failed  bool   `json:"failed"`
			Started bool   `json:"started"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		if p.Started {
			s.importFailed = false
			s.clearProblemLocked(problemDeps)
		}
		if p.Failed {
			s.importFailed = true
			a.raiseLocked(s, langProblem{source: problemHealth, verb: "import", said: langFirstLine(p.Message), stops: true})
		}
	}
}

func (a *App) langShowMessageLocked(s *langSession, typ int, msg string) {
	if typ > 2 || langLogOnly(msg) {
		return
	}
	a.raiseLocked(s, langProblem{source: problemMessage, verb: "load", said: msg})
}

func (a *App) langFolderDiagnosticsLocked(s *langSession, uri string, diags []lsp.Diagnostic) {
	source := problemFolder + uri
	for _, d := range diags {
		if d.Severity == 1 || d.Severity == 2 {
			a.raiseLocked(s, langProblem{source: source, verb: "import", said: d.Message})
			return
		}
	}
	s.clearProblemLocked(source)
}

func (a *App) raiseLocked(s *langSession, p langProblem) {
	s.setProblemLocked(p)
	if !p.stops {
		return
	}
	text := a.problemTextLocked(s, p)
	if s.ballooned == text {
		return
	}
	s.ballooned = text
	a.langBalloonLocked(s, s.adapter.Name()+" couldn't "+p.verb+" "+a.spaceNameLocked(s), text)
}

func (a *App) spaceNameLocked(s *langSession) string {
	if sp, ok := a.State.Space(s.space); ok {
		return sp.Name
	}
	return "the project"
}

func (a *App) langBalloonLocked(s *langSession, title, body string) {
	var wt core.ID
	var path string
	for _, d := range s.docs {
		if path == "" || d.path < path {
			wt, path = d.wt, d.path
		}
	}
	if path == "" {
		return
	}
	n := core.Notice{Title: title, Body: body, Line: core.NoticeLineFailed, Kind: core.LangServerNoticeKind, Actions: []core.NoticeAction{
		{Label: "Open the File", Cmd: core.OpenFile{WorktreeID: wt, Path: path}},
		{Label: "Show Log", Cmd: core.LangServerAction{Op: core.LangServerShowLog, WorktreeID: wt, Path: path}},
	}}
	if f := a.langFixLocked(s); f != nil && f.Busy == "" && f.None == "" {
		n.Actions = append([]core.NoticeAction{{Label: f.Label, Cmd: core.LangServerAction{Op: core.LangServerFix, WorktreeID: wt, Path: path}}}, n.Actions...)
	}
	a.post(func() { a.apply(a.now(), core.AddNotice{Notice: n}) })
}

func (a *App) langCauseLocked(s *langSession, text string) {
	c, rule, need := langCauseOf(text)
	switch {
	case c == "", rule.vague && s.cause != "":
	case rule.alone:
		a.raiseLocked(s, langProblem{source: problemDeps, verb: "import", said: text})
	default:
		s.cause = c
		if need != nil {
			a.langNeedLocked(s, need)
		}
	}
}

func (a *App) AnswerServer(wt core.ID, path, title string) {
	a.lang.mu.Lock()
	s := a.langSessionOfLocked(wt, path)
	var answer func(string)
	if s != nil {
		for _, p := range s.problems {
			if p.source == problemAsk {
				answer = p.answer
			}
		}
		s.clearProblemLocked(problemAsk)
		s.log.add(langEntry{At: a.now(), Kind: "ask", Text: "answered: " + cmpOr(title, "none")})
	}
	a.lang.mu.Unlock()
	if answer != nil {
		answer(title)
	}
}

func (a *App) DismissProblem(wt core.ID, path, source string) {
	if source == problemAsk {
		a.AnswerServer(wt, path, "")
		return
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	s := a.langSessionOfLocked(wt, path)
	if s == nil {
		return
	}
	if s.dismissed == nil {
		s.dismissed = map[string]string{}
	}
	if _, w, ok := a.worktreeOf(wt); ok && strings.HasPrefix(source, problemSetup) {
		if p := a.setupOfLocked(w, path); p != nil {
			s.dismissed[source] = p.Missing
		}
		return
	}
	for _, p := range s.problems {
		if p.source == source {
			s.dismissed[source] = a.problemTextLocked(s, p)
		}
	}
}

func (a *App) ServerLog(wt core.ID, path string) string {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if s := a.langSessionOfLocked(wt, path); s != nil {
		return s.log.pathOf()
	}
	return ""
}

func (l *langLog) pathOf() string {
	if l == nil {
		return ""
	}
	return l.path
}

func (a *App) langSessionOfLocked(wt core.ID, path string) *langSession {
	l := lang.ForPath(path)
	sp, w, ok := a.worktreeOf(wt)
	if !ok || l.Server == nil {
		return nil
	}
	return a.lang.sessions[langKey(sp.ID, lang.ServerGroup(l), w.RemEnv)]
}

func (a *App) langSaidHandlers(s *langSession, log *langLog) lsp.Handlers {
	a.lang.mu.Lock()
	run := s.run
	a.lang.mu.Unlock()
	onLoop := func(f func()) {
		a.post(func() {
			a.lang.mu.Lock()
			defer a.lang.mu.Unlock()
			if s.run == run {
				f()
			}
		})
	}
	return lsp.Handlers{
		ShowMessage: func(typ int, msg string) {
			log.add(langEntry{At: a.now(), Kind: "message", Level: langLevel(typ), Text: msg})
			onLoop(func() {
				a.langCauseLocked(s, msg)
				a.langShowMessageLocked(s, typ, msg)
			})
		},
		LogMessage: func(typ int, msg string) {
			log.add(langEntry{At: a.now(), Kind: "log", Level: langLevel(typ), Text: msg})
			again := langDepsAgain.MatchString(msg)
			unsynced := langSyncFailed.MatchString(msg)
			if langCause(msg) == "" && !again && !unsynced {
				return
			}
			onLoop(func() {
				if again {
					s.clearProblemLocked(problemDeps)
				}
				a.langCauseLocked(s, msg)
				if unsynced && s.imported {
					if s.cause == "" {
						s.cause = langTraceCause(msg)
					}
					a.raiseLocked(s, langProblem{source: problemHealth, verb: "import", stops: true})
				}
			})
		},
		Stderr: func(line string) {
			log.add(langEntry{At: a.now(), Kind: "stderr", Text: line})
			if langCause(line) == "" {
				return
			}
			onLoop(func() {
				a.langCauseLocked(s, line)
			})
		},
		Notify: func(method string, params json.RawMessage) {
			kind, text := langSaidText(method, params)
			log.add(langEntry{At: a.now(), Kind: kind, Text: text})
			onLoop(func() {
				a.langCauseLocked(s, text)
				a.langNotifyLocked(s, method, params)
			})
		},
		Ask: func(typ int, msg string, actions []string, answer func(string)) {
			log.add(langEntry{At: a.now(), Kind: "ask", Level: langLevel(typ), Text: msg + "\n[" + strings.Join(actions, "] [") + "]"})
			onLoop(func() {
				if old := s.askOf(); old != nil {
					old("")
				}
				s.setProblemLocked(langProblem{source: problemAsk, said: msg, ask: actions, answer: answer})
				delete(s.dismissed, problemAsk)
			})
		},
		Diagnostics: func(uri string, _ *int, diags []lsp.Diagnostic) {
			path := lsp.Path(uri)
			if path != "" && filepath.Ext(path) != "" {
				a.langDiagnosed(s, run, uri, diags)
				return
			}
			if path != "" && s.remEnv == "" {
				if st, err := a.Files.Stat(path); err != nil || !st.IsDir() {
					a.langDiagnosed(s, run, uri, diags)
					return
				}
			}
			a.post(func() {
				for _, d := range diags {
					log.add(langEntry{At: a.now(), Kind: "diagnostic", Level: langLevel(d.Severity), Text: uri + ": " + d.Message})
				}
				a.lang.mu.Lock()
				defer a.lang.mu.Unlock()
				a.langFolderDiagnosticsLocked(s, uri, diags)
			})
		},
	}
}

func (s *langSession) askOf() func(string) {
	for _, p := range s.problems {
		if p.source == problemAsk {
			return p.answer
		}
	}
	return nil
}
