package ui

import (
	"sort"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
)

type searchKind int

const (
	searchCommand searchKind = iota
	searchSpace
	searchWorktree
	searchTab
	searchAgent
	searchFile
	searchAction
	searchAsk
	searchLink
	searchSetting
)

func (k searchKind) String() string {
	switch k {
	case searchAsk:
		return "Ask"
	case searchSpace:
		return "Spaces"
	case searchWorktree:
		return "Worktrees"
	case searchTab:
		return "Tabs"
	case searchAgent:
		return "Agents"
	case searchFile:
		return "Files"
	case searchAction:
		return "Actions"
	}
	return ""
}

type searchItem struct {
	kind     searchKind
	id       string
	title    string
	detail   string
	cmd      core.Command
	action   keymap.Action
	sentence string
	setting  *core.SettingChange
	steps    []core.TypedStep
	runs     []func()
	lines    []commandLine
	ask      *agentAsk
	names    []commandName
	task     string
	agent    *askedAgent
	counts   []statusCount
	score    int
	whole    bool
	about    string
	partial  bool
}

func (u *UI) searchIndex() []searchItem {
	var items []searchItem
	for _, sp := range u.state.Spaces {
		items = append(items, searchItem{kind: searchSpace, id: "space:" + sp.Name, title: sp.Name, detail: sp.Path, cmd: core.SelectSpace{ID: sp.ID}})
		for _, wt := range sp.Worktrees {
			items = append(items, searchItem{kind: searchWorktree, id: "worktree:" + sp.Name + "/" + wt.Branch, title: wt.DisplayName(), detail: sp.Name, cmd: core.OpenWorktree{ID: wt.ID}})
			for _, t := range wt.Tabs {
				items = append(items, searchItem{kind: searchTab, id: "tab:" + string(t.ID), title: t.Title, detail: sp.Name + " · " + wt.DisplayName(), cmd: core.SelectTab{ID: t.ID}})
			}
		}
	}
	for _, ag := range u.state.Agents {
		sp, _ := u.state.Space(ag.SpaceID)
		name := ag.Name
		if _, _, p, ok := u.state.Pane(ag.PaneID); ok && p.Name != "" {
			name = p.Name
		}
		items = append(items, searchItem{kind: searchAgent, id: "agent:" + string(ag.ID), title: name, detail: sp.Name + " · " + u.state.AgentStatus(&ag).String(), cmd: core.FocusAgent{ID: ag.ID}})
	}
	km := u.km()
	named := map[string]int{}
	for _, info := range keymap.Actions {
		named[info.Label]++
	}
	for _, info := range keymap.Actions {
		if info.ID == keymap.Prefix || !u.actionOn(info.ID) {
			continue
		}
		if info.ID == keymap.SpaceSettingsInSpaces {
			continue
		}
		it := searchItem{kind: searchAction, id: "action:" + string(info.ID), title: info.Label, detail: km.Hint(info.ID), action: info.ID}
		if named[info.Label] > 1 {
			it.about = info.Group
			it.detail = strings.TrimSpace(info.Group + "  " + it.detail)
		}
		if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok && info.ID == keymap.SpaceSettings {
			it.title = spaceSettingsName(sp) + "…"
		}
		if info.ID == keymap.NewAgentTab {
			sp, _ := u.state.Space(u.state.ActiveSpaceID)
			it.title = u.newAgentTabLabel(sp)
			it.detail = strings.TrimSpace(info.Label + " · the space's agent " + km.Hint(info.ID))
		}
		items = append(items, it)
	}
	items = append(items, u.agentActions()...)
	items = append(items, u.mcpActions()...)
	return append(items, u.accountActions()...)
}

func (u *UI) accountActions() []searchItem {
	var items []searchItem
	for _, kind := range u.accountGroups() {
		accts := u.state.MacAccounts(kind)
		if len(accts) < 2 {
			continue
		}
		def, _ := u.state.DefaultAccount(kind)
		for _, a := range accts {
			if a.ID == def.ID {
				continue
			}
			items = append(items, searchItem{kind: searchAction, id: "action:account-use:" + string(a.ID), title: "Use " + a.Name + " for New " + u.state.AgentTypeName(kind) + " Agents", detail: u.state.AccountSummary(a.ID, u.now), cmd: core.SetDefaultAccount{Agent: kind, ID: a.ID}})
		}
	}
	if ag, ok := u.usageAgent(); ok {
		for _, r := range u.usageAccountRows() {
			if r.off || r.current || r.waiting {
				continue
			}
			title := "Move This Agent to " + r.acc.Name
			if r.restart {
				title = "Restart This Agent on " + r.acc.Name
			}
			items = append(items, searchItem{kind: searchAction, id: "action:account-move:" + string(r.acc.ID), title: title, detail: r.hint + " · " + u.state.AccountSummary(r.acc.ID, u.now),
				cmd: core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: r.acc.ID}})
		}
	}
	return items
}

func searchRank(items []searchItem, query string) []searchItem {
	q := strings.ToLower(strings.TrimSpace(query))
	var out, partial []searchItem
	for i, it := range items {
		if q == "" {
			if it.kind == searchAction {
				continue
			}
			it.score = 1000 - i
			out = append(out, it)
			continue
		}
		s, ok := matchScore(strings.ToLower(it.title), q)
		it.whole = ok
		if !ok {
			s2, ok2 := matchScore(strings.ToLower(it.detail), q)
			s, ok = s2/2, ok2
		}
		loose := !ok
		if loose {
			s, it.whole, ok = looseScore(strings.TrimSpace(it.title+" "+it.about), q, false)
		}
		if !ok {
			continue
		}
		it.score = s
		if loose && !it.whole {
			if !destructive(it.title) {
				it.partial = true
				partial = append(partial, it)
			}
			continue
		}
		out = append(out, it)
	}
	if len(out) == 0 {
		out = partial
	}
	if len(out) == 0 && q != "" {
		for _, it := range items {
			if destructive(it.title) {
				continue
			}
			if s, _, ok := looseScore(strings.TrimSpace(it.title+" "+it.about), q, true); ok {
				it.score, it.partial = s, true
				out = append(out, it)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	return out
}

var searchAround = map[string]bool{
	"open": true, "show": true, "go": true, "goto": true, "to": true, "view": true, "display": true,
	"switch": true, "focus": true, "jump": true, "bring": true, "up": true, "toggle": true, "see": true,
	"the": true, "a": true, "an": true, "my": true, "me": true, "please": true, "pls": true, "this": true, "that": true,
	"window": true, "tool": true, "panel": true, "pane": true, "tab": true, "agent": true, "view's": true,
	"here": true, "now": true,
	"otwórz": true, "otworz": true, "pokaż": true, "pokaz": true, "przejdź": true, "przejdz": true, "do": true, "okno": true,
}

func looseScore(title, q string, far bool) (score int, whole, ok bool) {
	var asked, around []string
	for _, w := range searchWords(q) {
		if searchAround[w] {
			around = append(around, w)
		} else {
			asked = append(asked, w)
		}
	}
	name := searchWords(title)
	if len(asked) == 0 || len(name) == 0 {
		return 0, false, false
	}
	said, saidAll := 0.0, true
	used := make([]bool, len(name))
	for _, w := range asked {
		best, at := localcmd.WordNot, -1
		for j, n := range name {
			if k := saysWord(w, n); !used[j] && k > best {
				best, at = k, j
			}
		}
		switch best {
		case localcmd.WordSame:
			said++
		case localcmd.WordStart:
			said += 0.85
		case localcmd.WordTypo:
			said += 0.7
		default:
			if at = farWord(w, name, used); far && at >= 0 {
				said += 0.5
				break
			}
			saidAll = false
			continue
		}
		used[at] = true
	}
	if said == 0 {
		return 0, false, false
	}
	score = 10 + int(25*said/float64(len(asked)))
	for _, w := range around {
		for j, n := range name {
			if !used[j] && n == w {
				used[j] = true
				score++
				break
			}
		}
	}
	for j, n := range name {
		if !used[j] && !searchAround[n] {
			score -= 2
		}
	}
	return min(max(score, 1), 39), saidAll, true
}

func destructive(title string) bool {
	w := searchWords(title)
	return len(w) > 0 && takesAway[w[0]]
}

var takesAway = map[string]bool{
	"delete": true, "remove": true, "close": true, "kill": true, "discard": true, "rollback": true,
	"revert": true, "reset": true, "drop": true, "force": true, "clear": true, "stop": true,
}

var sameWords = map[string][]string{
	"delete": {"remove"}, "remove": {"delete"}, "rm": {"remove", "delete"},
	"kill": {"close", "stop"}, "quit": {"close"}, "exit": {"close"},
	"terminal": {"shell"}, "console": {"shell", "terminal"}, "shell": {"terminal"},
	"claude": {"agent"}, "finished": {"done"}, "done": {"finished"},
	"preferences": {"settings"}, "prefs": {"settings"}, "options": {"settings"},
}

func saysWord(typed, word string) int {
	if k := localcmd.WordLike(typed, word, 3); k != localcmd.WordNot {
		return k
	}
	for _, same := range sameWords[typed] {
		if same == word {
			return localcmd.WordSame
		}
	}
	return localcmd.WordNot
}

func farWord(typed string, name []string, used []bool) int {
	t := []rune(typed)
	for j, n := range name {
		r := []rune(n)
		if used[j] || len(t) < 4 || len(r) < 4 || t[0] != r[0] {
			continue
		}
		if localcmd.Slips(typed, n) <= max(len(t), len(r))/3 {
			return j
		}
	}
	return -1
}

func searchWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
}

func matchScore(text, q string) (int, bool) {
	switch {
	case text == q:
		return 100, true
	case strings.HasPrefix(text, q):
		return 80, true
	}
	if idx := strings.Index(text, q); idx >= 0 {
		return max(60-idx, 41), true
	}
	words := strings.Fields(q)
	if len(words) > 1 {
		for _, w := range words {
			if !strings.Contains(text, w) {
				return 0, false
			}
		}
		return 40, true
	}
	return 0, false
}

func filterOptions(options []string, query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return options
	}
	type scored struct {
		option string
		score  int
	}
	var hits []scored
	for _, o := range options {
		text := strings.ToLower(o)
		s, ok := matchScore(text, q)
		if !ok {
			s, ok = subsequenceScore(text, q)
		}
		if ok {
			hits = append(hits, scored{o, s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.option
	}
	return out
}

func subsequenceScore(text, q string) (int, bool) {
	score, j := 20, 0
	for i := 0; i < len(text) && j < len(q); i++ {
		if text[i] != q[j] {
			continue
		}
		if i == 0 || strings.IndexByte("/-_.", text[i-1]) >= 0 {
			score++
		}
		j++
	}
	if j < len(q) {
		return 0, false
	}
	return min(score, 40), true
}

func (u *UI) searchFiles(query string, limit int) []searchItem {
	text, line, col := fuzzy.ParseQuery(query)
	if strings.TrimSpace(text) == "" || u.editorSrc == nil {
		return nil
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return nil
	}
	paths, _, ok := u.editorSrc.FileList(wt.ID)
	if !ok {
		return nil
	}
	var out []searchItem
	for _, r := range fuzzy.Match(text, paths, fuzzy.Options{Limit: limit}) {
		p := paths[r.Index]
		out = append(out, searchItem{kind: searchFile, id: "file:" + p, title: p, cmd: core.OpenFile{WorktreeID: wt.ID, Path: p, Line: line, Col: max(col-1, 0)}})
	}
	return out
}

func looksLikeAFile(query string) bool {
	return strings.ContainsAny(strings.TrimSpace(query), "./")
}
