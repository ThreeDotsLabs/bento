package core

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
)

type ScriptKind string

const (
	ScriptOnCreate   ScriptKind = "on-create"
	ScriptOnRemove   ScriptKind = "on-remove"
	ScriptRun        ScriptKind = "run"
	ScriptAgent      ScriptKind = "agent"
	ScriptAccountKey ScriptKind = "account-key"
	ScriptSandbox    ScriptKind = "sandbox"
	ScriptGenerator  ScriptKind = "generator"
)

var ScriptKinds = []ScriptKind{ScriptOnCreate, ScriptOnRemove, ScriptRun, ScriptAgent, ScriptAccountKey, ScriptSandbox, ScriptGenerator}

func (k ScriptKind) Label() string {
	switch k {
	case ScriptOnCreate:
		return "When a worktree is made"
	case ScriptOnRemove:
		return "When a worktree is removed"
	case ScriptRun:
		return "The Run button"
	case ScriptAgent:
		return "The agent's command"
	case ScriptAccountKey:
		return "An account's key"
	case ScriptSandbox:
		return "A command the sandbox runs on your Mac"
	case ScriptGenerator:
		return "Regenerate and Compare"
	}
	return string(k)
}

type Script struct {
	Kind ScriptKind
	Name string
	Key  string
	Text string
	Mine bool
}

func (s Script) Hash() string { return ScriptHash(s.Kind, s.Text) }

func ScriptHash(kind ScriptKind, text string) string {
	sum := sha256.Sum256([]byte(string(kind) + "\x00" + strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:])
}

type ScriptConsent struct {
	Repo string     `json:"repo"`
	Kind ScriptKind `json:"kind"`
	Name string     `json:"name,omitempty"`
	Hash string     `json:"hash"`
	At   time.Time  `json:"at"`
}

type ScriptRefusal struct {
	Repo  string     `json:"repo"`
	Kind  ScriptKind `json:"kind"`
	Hash  string     `json:"hash"`
	Count int        `json:"count"`
	Never bool       `json:"never,omitempty"`
	At    time.Time  `json:"at"`
}

func (s SandboxSettings) Allows(repo string, kind ScriptKind, text string) (time.Time, bool) {
	if repo == "" || strings.TrimSpace(text) == "" {
		return time.Time{}, false
	}
	h := ScriptHash(kind, text)
	for _, c := range s.Scripts {
		if c.Repo == repo && c.Hash == h {
			return c.At, true
		}
	}
	return time.Time{}, false
}

func (s SandboxSettings) Refusal(repo string, kind ScriptKind, text string) ScriptRefusal {
	h := ScriptHash(kind, text)
	for _, r := range s.Refused {
		if r.Repo == repo && r.Hash == h {
			return r
		}
	}
	return ScriptRefusal{}
}

type ScriptAnswer string

const (
	RunOnce      ScriptAnswer = "once"
	RunAlways    ScriptAnswer = "always"
	DontRun      ScriptAnswer = "dont"
	DontAskAgain ScriptAnswer = "never"
)

func (a ScriptAnswer) Runs() bool { return a == RunOnce || a == RunAlways }

type ScriptAsk struct {
	ID         ID
	SpaceID    ID
	Repo       string
	Script     Script
	Where      string
	WorktreeID ID
	PaneID     ID
	At         time.Time
	Refused    int
	Notice     ID
	Panes      []ID
}

type ScriptAskHolds struct {
	AskID  ID
	PaneID ID
}

const KeysIntroKind = "keys-intro"

const ScriptAskKind = "script-ask"

type AskScript struct{ Ask ScriptAsk }

type AnswerScript struct {
	AskID  ID
	Answer ScriptAnswer
}

type AllowScripts struct {
	Repo    string
	Scripts []Script
	At      time.Time
}

type StopAllowingScript struct {
	Repo string
	Hash string
}

type AskScriptAgain struct {
	Repo string
	Hash string
}

type SettleRepoTrust struct {
	Repo    string
	Scripts []Script
}

type SetSpaceRepo struct {
	SpaceID ID
	Repo    string
}

type MoveRepoKeys struct{ Moves map[string]string }

type AnswerPaneScripts struct {
	PaneID ID
	Answer ScriptAnswer
}

type PaneScriptsAnswered struct {
	PaneID  ID
	PaneIDs []ID
	Texts   []string
	Answer  ScriptAnswer
}

func (s *State) PaneScriptsRefused(pane ID) bool {
	sp := s.spaceOfPane(pane)
	p := s.pane(pane)
	if sp == nil || p == nil {
		return false
	}
	n := 0
	for _, g := range p.Sandbox.Pending {
		if g.Kind != GrantCommand {
			continue
		}
		if s.Sandboxing.Refusal(sp.Repo(), ScriptSandbox, g.Value).Count == 0 {
			return false
		}
		n++
	}
	return n > 0
}

type ScriptAnswered struct {
	Ask    ScriptAsk
	Answer ScriptAnswer
}

func (AskScript) isCommand()          {}
func (ScriptAskHolds) isCommand()     {}
func (AnswerScript) isCommand()       {}
func (AllowScripts) isCommand()       {}
func (StopAllowingScript) isCommand() {}
func (AskScriptAgain) isCommand()     {}
func (SettleRepoTrust) isCommand()    {}
func (SetSpaceRepo) isCommand()       {}
func (MoveRepoKeys) isCommand()       {}
func (ScriptAnswered) isEvent()       {}
func (AnswerPaneScripts) isCommand()  {}
func (PaneScriptsAnswered) isEvent()  {}

func (s *State) ScriptAsk(id ID) (ScriptAsk, bool) {
	for _, a := range s.ScriptAsks {
		if a.ID == id {
			return a, true
		}
	}
	return ScriptAsk{}, false
}

func (s *State) ScriptHolding(pane ID) (ScriptAsk, bool) {
	for _, a := range s.ScriptAsks {
		if pane != "" && slices.Contains(a.Panes, pane) {
			return a, true
		}
	}
	return ScriptAsk{}, false
}

func (s *State) PaneScriptAsk(pane ID) (ScriptAsk, bool) {
	for _, a := range s.ScriptAsks {
		if a.PaneID == pane && pane != "" {
			return a, true
		}
	}
	return ScriptAsk{}, false
}

func (a *applier) applyScripts(cmd Command) error {
	st := &a.s.Sandboxing
	switch c := cmd.(type) {
	case AskScript:
		ask := c.Ask
		if ask.Repo == "" || strings.TrimSpace(ask.Script.Text) == "" {
			return ValidationError{"which script of which repository"}
		}
		ask.ID, ask.At = a.s.newID("ask"), a.now
		ask.Refused = st.Refusal(ask.Repo, ask.Script.Kind, ask.Script.Text).Count
		if ask.PaneID == "" {
			ask.Notice = a.s.newID("notice")
			a.s.Notices = append(a.s.Notices, a.s.scriptNotice(ask))
			a.emit(NoticesChanged{})
		}
		a.s.ScriptAsks = append(a.s.ScriptAsks, ask)
		a.emit(SandboxSettingsChanged{})
		return nil
	case ScriptAskHolds:
		i := slices.IndexFunc(a.s.ScriptAsks, func(x ScriptAsk) bool { return x.ID == c.AskID })
		if i < 0 {
			return NotFoundError{"script ask", c.AskID}
		}
		if c.PaneID != "" && !slices.Contains(a.s.ScriptAsks[i].Panes, c.PaneID) {
			a.s.ScriptAsks[i].Panes = append(slices.Clone(a.s.ScriptAsks[i].Panes), c.PaneID)
			a.emit(SandboxSettingsChanged{})
		}
		return nil
	case AnswerScript:
		i := slices.IndexFunc(a.s.ScriptAsks, func(x ScriptAsk) bool { return x.ID == c.AskID })
		if i < 0 {
			return NotFoundError{"script ask", c.AskID}
		}
		ask := a.s.ScriptAsks[i]
		if c.Answer == DontAskAgain && ask.Refused == 0 {
			return ValidationError{"Don't Ask Again comes with a second Don't Run"}
		}
		a.s.ScriptAsks = slices.Delete(a.s.ScriptAsks, i, i+1)
		switch c.Answer {
		case RunOnce:
		case RunAlways:
			a.allow(ask.Repo, ask.Script, a.now)
		case DontRun, DontAskAgain:
			a.refuse(ask.Repo, ask.Script, c.Answer == DontAskAgain)
		default:
			return ValidationError{"unknown answer " + string(c.Answer)}
		}
		answered := []ScriptAsk{ask}
		a.s.ScriptAsks = slices.DeleteFunc(slices.Clone(a.s.ScriptAsks), func(x ScriptAsk) bool {
			if x.Repo == ask.Repo && x.Script.Hash() == ask.Script.Hash() {
				answered = append(answered, x)
				return true
			}
			return false
		})
		a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool {
			return slices.ContainsFunc(answered, func(x ScriptAsk) bool { return x.Notice != "" && x.Notice == n.ID })
		})
		a.emit(SandboxSettingsChanged{})
		for _, x := range answered {
			a.emit(ScriptAnswered{Ask: x, Answer: c.Answer})
		}
		if c.Answer == RunAlways || c.Answer == DontAskAgain {
			a.settleWaitingStarts(nil)
		}
		return nil
	case AnswerPaneScripts:
		p := a.s.pane(c.PaneID)
		sp := a.s.spaceOfPane(c.PaneID)
		if p == nil || sp == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.Sandbox.Phase != PhaseNeedsGrant {
			return ValidationError{"this start waits for no answer"}
		}
		if c.Answer == DontAskAgain && !a.s.PaneScriptsRefused(c.PaneID) {
			return ValidationError{"Don't Ask Again comes with a second Don't Run"}
		}
		reach := a.s.PanesAskingAlike(c.PaneID)
		texts := commandTexts(p.Sandbox.Pending)
		for _, text := range texts {
			sc := Script{Kind: ScriptSandbox, Text: text}
			switch c.Answer {
			case RunAlways:
				a.allow(sp.Repo(), sc, a.now)
			case DontRun, DontAskAgain:
				a.refuse(sp.Repo(), sc, c.Answer == DontAskAgain)
			case RunOnce:
			default:
				return ValidationError{"unknown answer " + string(c.Answer)}
			}
		}
		if c.Answer == RunOnce || c.Answer == DontRun {
			a.keepBatch(ScriptBatch{SpaceID: sp.ID, Key: PendingKey(p.Sandbox.Pending), Answer: c.Answer, At: a.now})
		}
		a.emit(SandboxSettingsChanged{})
		a.emit(PaneScriptsAnswered{PaneID: c.PaneID, PaneIDs: reach, Texts: texts, Answer: c.Answer})
		if c.Answer == RunAlways || c.Answer == DontAskAgain {
			a.settleWaitingStarts(reach)
		}
		return nil
	case AllowScripts:
		if c.Repo == "" {
			return ValidationError{"which repository"}
		}
		at := c.At
		if at.IsZero() {
			at = a.now
		}
		for _, sc := range c.Scripts {
			if !slices.ContainsFunc(st.Scripts, func(x ScriptConsent) bool { return x.Repo == c.Repo && x.Hash == sc.Hash() }) {
				a.scriptChange(c.Repo, sc.Kind, sc.Name, scriptAsks, scriptRuns)
			}
			a.allow(c.Repo, sc, at)
		}
		a.emit(SandboxSettingsChanged{})
		a.settleWaitingStarts(nil)
		return nil
	case StopAllowingScript:
		if i := slices.IndexFunc(st.Scripts, func(x ScriptConsent) bool { return x.Repo == c.Repo && x.Hash == c.Hash }); i >= 0 {
			a.scriptChange(c.Repo, st.Scripts[i].Kind, st.Scripts[i].Name, scriptRuns, scriptAsks)
		}
		st.Scripts = slices.DeleteFunc(st.Scripts, func(x ScriptConsent) bool { return x.Repo == c.Repo && x.Hash == c.Hash })
		a.emit(SandboxSettingsChanged{})
		return nil
	case AskScriptAgain:
		st.Refused = slices.DeleteFunc(st.Refused, func(x ScriptRefusal) bool { return x.Repo == c.Repo && x.Hash == c.Hash })
		a.emit(SandboxSettingsChanged{})
		return nil
	case SettleRepoTrust:
		i := slices.IndexFunc(st.TrustedRepos, func(t RepoTrust) bool { return t.Repo == c.Repo })
		if i < 0 {
			return nil
		}
		at := st.TrustedRepos[i].At
		st.TrustedRepos = slices.Delete(st.TrustedRepos, i, i+1)
		for _, sc := range c.Scripts {
			if !sc.Mine {
				a.allow(c.Repo, sc, at)
			}
		}
		a.emit(SandboxSettingsChanged{})
		a.settleWaitingStarts(nil)
		return nil
	case SetSpaceRepo:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if sp.RepoPath == c.Repo {
			a.same = true
			return nil
		}
		sp.RepoPath = c.Repo
		return nil
	case MoveRepoKeys:
		move := func(r string) string {
			if to, ok := c.Moves[r]; ok && to != "" {
				return to
			}
			return r
		}
		for i := range st.Scripts {
			st.Scripts[i].Repo = move(st.Scripts[i].Repo)
		}
		for i := range st.Refused {
			st.Refused[i].Repo = move(st.Refused[i].Repo)
		}
		for i := range st.TrustedRepos {
			st.TrustedRepos[i].Repo = move(st.TrustedRepos[i].Repo)
		}
		for i := range st.Records {
			st.Records[i].Repo = move(st.Records[i].Repo)
		}
		st.Records = mergeRecords(st.Records)
		st.Scripts = compactBy(st.Scripts, func(x ScriptConsent) string { return x.Repo + "\x00" + x.Hash })
		st.Refused = compactBy(st.Refused, func(x ScriptRefusal) string { return x.Repo + "\x00" + x.Hash })
		st.TrustedRepos = compactBy(st.TrustedRepos, func(x RepoTrust) string { return x.Repo })
		if len(st.Dismissed) > 0 {
			next := map[string][]string{}
			for repo, keys := range st.Dismissed {
				to := move(repo)
				for _, k := range keys {
					if !slices.Contains(next[to], k) {
						next[to] = append(next[to], k)
					}
				}
			}
			st.Dismissed = next
		}
		a.emit(SandboxSettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) allow(repo string, sc Script, at time.Time) {
	st := &a.s.Sandboxing
	h := sc.Hash()
	if strings.TrimSpace(sc.Text) == "" || repo == "" {
		return
	}
	st.Refused = slices.DeleteFunc(st.Refused, func(x ScriptRefusal) bool { return x.Repo == repo && x.Hash == h })
	if slices.ContainsFunc(st.Scripts, func(x ScriptConsent) bool { return x.Repo == repo && x.Hash == h }) {
		return
	}
	st.Scripts = append(st.Scripts, ScriptConsent{Repo: repo, Kind: sc.Kind, Name: sc.Name, Hash: h, At: at})
}

func (a *applier) refuse(repo string, sc Script, never bool) {
	st := &a.s.Sandboxing
	h := sc.Hash()
	for i := range st.Refused {
		if r := &st.Refused[i]; r.Repo == repo && r.Hash == h {
			r.Count++
			r.Never = r.Never || never
			r.At = a.now
			return
		}
	}
	st.Refused = append(st.Refused, ScriptRefusal{Repo: repo, Kind: sc.Kind, Hash: h, Count: 1, Never: never, At: a.now})
}

func (s *State) scriptNotice(ask ScriptAsk) Notice {
	name := "the space"
	if sp := s.space(ask.SpaceID); sp != nil {
		name = sp.Name
	}
	acts := []NoticeAction{
		{Label: "Run Once", Cmd: AnswerScript{AskID: ask.ID, Answer: RunOnce}},
		{Label: "Always Allow in " + name, Cmd: AnswerScript{AskID: ask.ID, Answer: RunAlways}, Plain: true},
		{Label: "Don't Allow", Cmd: AnswerScript{AskID: ask.ID, Answer: DontRun}, Plain: true},
	}
	if ask.Refused > 0 {
		acts = append(acts, NoticeAction{Label: "Turn Off in " + name, Cmd: AnswerScript{AskID: ask.ID, Answer: DontAskAgain}, Quiet: true})
	}
	return Notice{ID: ask.Notice, Kind: ScriptAskKind, SpaceID: ask.SpaceID, WorktreeID: ask.WorktreeID,
		Title: ScriptAskTitle(name, ask.Script), Code: ask.Script.Text, Body: ScriptMeans(ask.Script, ask.Where), Actions: acts}
}

func ScriptAskTitle(space string, sc Script) string {
	return space + "'s " + sc.Words() + " wants to run on your Mac, as you, outside the sandbox"
}

func (s Script) Words() string {
	switch s.Kind {
	case ScriptOnCreate:
		return "on-create script"
	case ScriptOnRemove:
		return "on-remove script"
	case ScriptRun:
		return "Run command"
	case ScriptAgent:
		return "agent command"
	case ScriptAccountKey:
		if s.Name != "" {
			return "key script for " + s.Name
		}
		return "account key script"
	case ScriptSandbox:
		if s.Name != "" {
			return "command for " + s.Name
		}
		return "sandbox command"
	case ScriptGenerator:
		if s.Name != "" {
			return "command that makes " + s.Name
		}
		return "generator command"
	}
	return "script"
}

func ScriptMeans(sc Script, where string) string {
	from := "From .bento/space.yml › " + sc.Key
	if where != "" {
		from += " · for " + where
	}
	return from + "."
}

func ScriptAlwaysLine(space string) string {
	return "Every run in " + space + " of this exact text, as you, on your Mac, until the text changes or you revoke it in Settings › " + space + " › Runs on your Mac. Not what it runs later, nor any sandbox setting."
}

func compactBy[T any](xs []T, key func(T) string) []T {
	seen := map[string]bool{}
	return slices.DeleteFunc(xs, func(x T) bool {
		k := key(x)
		if seen[k] {
			return true
		}
		seen[k] = true
		return false
	})
}
