package search

import (
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SearchKind int

const (
	SearchCommand SearchKind = iota
	SearchSpace
	SearchWorktree
	SearchTab
	SearchAgent
	SearchFile
	SearchAction
	SearchAsk
	SearchLink
	SearchSetting
	SearchCommit
	SearchHost
)

type SearchItem struct {
	Kind       SearchKind
	Id         string
	Title      string
	Right      string
	Detail     string
	Keys       string
	Cmd        core.Command
	Action     keymap.Action
	Sentence   string
	Does       string
	Setting    *core.SettingChange
	Steps      []core.TypedStep
	Runs       []func()
	Lines      []CommandLine
	Ask        *AgentAsk
	Names      []CommandName
	Task       string
	Uses, Said []CommandName
	Files      string
	Opens      string
	Agent      *AskedAgent
	Counts     []StatusCount
	Score      int
	Whole      bool
	About      string
	Partial    bool
	Covers     keymap.Action
	InView     bool
	Of         keymap.Action
	Ticked     bool
	Name       string
	Off        bool
	Why        string
}

func (u *Search) SearchIndex() []SearchItem {
	var items []SearchItem
	for _, sp := range u.State().Spaces {
		items = append(items, SearchItem{Kind: SearchSpace, Id: "space:" + sp.Name, Title: sp.Name, Detail: sp.Path, Cmd: core.SelectSpace{ID: sp.ID}})
		for _, wt := range sp.Worktrees {
			items = append(items, SearchItem{Kind: SearchWorktree, Id: "worktree:" + sp.Name + "/" + wt.Branch, Title: wt.DisplayName(), Detail: sp.Name, Cmd: core.OpenWorktree{ID: wt.ID}})
			for _, t := range wt.Tabs {
				items = append(items, SearchItem{Kind: SearchTab, Id: "tab:" + string(t.ID), Title: t.Title, Detail: sp.Name + " · " + wt.DisplayName(), Cmd: core.SelectTab{ID: t.ID}})
			}
		}
	}
	for _, t := range u.State().Terminal.Tabs {
		items = append(items, SearchItem{Kind: SearchTab, Id: "tab:" + string(t.ID), Title: t.Title, Detail: core.TerminalName, Cmd: core.SelectTab{ID: t.ID}})
	}
	for _, ag := range u.State().Agents {
		sp, _ := u.State().Space(ag.SpaceID)
		name := ag.Name
		if _, _, p, ok := u.State().Pane(ag.PaneID); ok && p.Name != "" {
			name = p.Name
		}
		detail := sp.Name + " · " + u.State().AgentStatus(&ag).String()
		if h, _, ok := u.State().AgentRemEnvOf(&ag); ok {
			detail += " · " + core.OnRemEnvWords(h)
		}
		items = append(items, SearchItem{Kind: SearchAgent, Id: "agent:" + string(ag.ID), Title: name, Detail: detail, Cmd: core.FocusAgent{ID: ag.ID}})
	}
	km := u.Km()
	named := map[string]int{}
	for _, info := range keymap.Actions {
		named[info.Label]++
	}
	for _, info := range keymap.Actions {
		if info.ID == keymap.Prefix || !u.ActionOn(info.ID) {
			continue
		}
		if info.ID == keymap.SpaceSettingsInSpaces {
			continue
		}
		it := SearchItem{Kind: SearchAction, Id: "action:" + string(info.ID), Title: info.Label, Keys: km.Hint(info.ID), Action: info.ID}
		if named[info.Label] > 1 {
			it.About = info.Group
			it.Detail = info.Group
		}
		if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok && info.ID == keymap.SpaceSettings {
			it.Title = uiview.SpaceSettingsName(sp) + "…"
		}
		if why := u.ActionWhy(info.ID); why != "" {
			it.Detail, it.Keys, it.Off, it.Why = why, "", true, why
		}
		if info.ID == keymap.SetUpWithConcierge {
			if why := u.SetUpWhy(); why != "" {
				it.Detail, it.Keys = why, ""
			}
		}
		if info.ID == keymap.NewAgentTab {
			sp, _ := u.State().Space(u.State().ActiveSpaceID)
			it.Title = u.NewAgentTabLabel(sp)
			it.Detail = info.Label + " · the space's agent"
		}
		items = append(items, it)
	}
	items = append(items, u.AgentActions()...)
	items = append(items, u.McpActions()...)
	return append(items, u.AccountActions()...)
}

func (u *Search) AccountActions() []SearchItem {
	var items []SearchItem
	for _, kind := range u.AccountGroups() {
		accts := u.State().MacAccounts(kind)
		if len(accts) < 2 {
			continue
		}
		def, _ := u.State().DefaultAccount(kind)
		for _, a := range accts {
			if a.ID == def.ID {
				continue
			}
			items = append(items, SearchItem{Kind: SearchAction, Id: "action:account-use:" + string(a.ID), Title: "Use " + a.Name + " for New " + u.State().AgentTypeName(kind) + " Agents", Detail: u.State().AccountSummary(a.ID, u.Now()), Cmd: core.SetDefaultAccount{Agent: kind, ID: a.ID, From: core.ChoiceFromSearch}})
		}
	}
	if ag, ok := u.UsageAgent(); ok {
		for _, r := range u.UsageAccountRows() {
			if r.Off || r.Current || r.Waiting {
				continue
			}
			title := "Move This Agent to " + r.Acc.Name
			if r.Restart {
				title = "Restart This Agent on " + r.Acc.Name
			}
			items = append(items, SearchItem{Kind: SearchAction, Id: "action:account-move:" + string(r.Acc.ID), Title: title, Detail: r.Hint + " · " + u.State().AccountSummary(r.Acc.ID, u.Now()),
				Cmd: core.RestartOnAccount{PaneIDs: []core.ID{ag.PaneID}, AccountID: r.Acc.ID, From: core.ChoiceFromSearch}})
		}
		for _, p := range u.MovePlaceRows(ag.PaneID) {
			switch {
			case p.Start:
				items = append(items, SearchItem{Kind: SearchAction, Id: "action:start-cancel", Title: "Cancel This Agent's Start", Runs: []func(){p.Open}})
			default:
				items = append(items, SearchItem{Kind: SearchAction, Id: "action:move-place:" + string(p.RemEnv), Title: "Move This Agent to " + p.Place, Runs: []func(){p.Open}})
			}
		}
	}
	return items
}

func SearchRank(items []SearchItem, query string) []SearchItem {
	q := strings.ToLower(strings.TrimSpace(query))
	var out, partial []SearchItem
	for i, it := range items {
		if q == "" {
			if it.Kind == SearchAction {
				continue
			}
			it.Score = 1000 - i
			out = append(out, it)
			continue
		}
		s, ok := kit.MatchScore(strings.ToLower(it.Title), q)
		if !ok && it.Name != "" {
			s, ok = kit.MatchScore(strings.ToLower(it.Name), q)
		}
		it.Whole = ok
		if !ok {
			s2, ok2 := kit.MatchScore(strings.ToLower(strings.TrimSpace(it.Detail+"  "+it.Keys)), q)
			s, ok = s2/2, ok2
		}
		loose := !ok
		if loose {
			s, it.Whole, ok = LooseScore(strings.TrimSpace(it.Title+" "+it.About), q, false)
		}
		if !ok {
			continue
		}
		it.Score = s
		if loose && !it.Whole {
			if !Destructive(it.Title) {
				it.Partial = true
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
			if Destructive(it.Title) {
				continue
			}
			if s, _, ok := LooseScore(strings.TrimSpace(it.Title+" "+it.About), q, true); ok {
				it.Score, it.Partial = s, true
				out = append(out, it)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

func Named(items []SearchItem, query string) int {
	i := slices.IndexFunc(items, func(it SearchItem) bool { return isNamed(it.Title, query) })
	if i < 0 {
		i = slices.IndexFunc(items, func(it SearchItem) bool { return isNamed(it.Name, query) })
	}
	return i
}

func isNamed(name, query string) bool {
	plain := func(s string) string { return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "…")) }
	return plain(query) != "" && strings.EqualFold(plain(name), plain(query))
}

func StartsAsAction(items []SearchItem, query string) (SearchItem, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	var best SearchItem
	for _, it := range items {
		name := actionName(it)
		if it.Kind == SearchAction && it.Action != "" && strings.Contains(name, " ") && strings.HasPrefix(q, name+" ") && len(name) > len(actionName(best)) {
			best = it
		}
	}
	return best, best.Id != ""
}

func CutsTheName(list, action SearchItem) bool {
	return list.Id == "command:not-run" && strings.Contains(actionName(action), " and ")
}

func actionName(it SearchItem) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(it.Title), "…")))
}

var SearchAround = map[string]bool{
	"open": true, "show": true, "go": true, "goto": true, "to": true, "view": true, "display": true,
	"switch": true, "focus": true, "jump": true, "bring": true, "up": true, "toggle": true, "see": true,
	"the": true, "a": true, "an": true, "my": true, "me": true, "please": true, "pls": true, "this": true, "that": true,
	"window": true, "tool": true, "panel": true, "pane": true, "tab": true, "agent": true, "view's": true,
	"here": true, "now": true,
	"otwórz": true, "otworz": true, "pokaż": true, "pokaz": true, "przejdź": true, "przejdz": true, "do": true, "okno": true,
}

func LooseScore(title, q string, far bool) (score int, whole, ok bool) {
	var asked, around []string
	for _, w := range SearchWords(q) {
		if SearchAround[w] {
			around = append(around, w)
		} else {
			asked = append(asked, w)
		}
	}
	name := SearchWords(title)
	if len(asked) == 0 || len(name) == 0 {
		return 0, false, false
	}
	said, saidAll := 0.0, true
	used := make([]bool, len(name))
	for _, w := range asked {
		best, at := localcmd.WordNot, -1
		for j, n := range name {
			if k := SaysWord(w, n); !used[j] && k > best {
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
			if at = FarWord(w, name, used); far && at >= 0 {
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
		if !used[j] && !SearchAround[n] {
			score -= 2
		}
	}
	return min(max(score, 1), 39), saidAll, true
}

func Destructive(title string) bool {
	w := SearchWords(title)
	return len(w) > 0 && TakesAway[w[0]]
}

var TakesAway = map[string]bool{
	"delete": true, "remove": true, "close": true, "kill": true, "discard": true, "rollback": true,
	"revert": true, "reset": true, "drop": true, "force": true, "clear": true, "stop": true,
	"undo": true, "down": true,
}

var SameWords = map[string][]string{
	"delete": {"remove"}, "remove": {"delete"}, "rm": {"remove", "delete"},
	"kill": {"close", "stop"}, "quit": {"close"}, "exit": {"close"},
	"terminal": {"shell"}, "console": {"shell", "terminal"}, "shell": {"terminal"},
	"claude": {"agent"}, "finished": {"done"}, "done": {"finished"},
	"preferences": {"settings"}, "prefs": {"settings"}, "options": {"settings"},
}

func SaysWord(typed, word string) int {
	if k := localcmd.WordLike(typed, word, 3); k != localcmd.WordNot {
		return k
	}
	for _, same := range SameWords[typed] {
		if same == word {
			return localcmd.WordSame
		}
	}
	return localcmd.WordNot
}

func FarWord(typed string, name []string, used []bool) int {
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

func SearchWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
}

func (u *Search) SearchFiles(query string, limit int) []SearchItem {
	text, line, col := fuzzy.ParseQuery(query)
	if strings.TrimSpace(text) == "" || u.EditorSrc() == nil {
		return nil
	}
	wt, ok := u.State().ActiveWorktree()
	if !ok {
		return nil
	}
	paths, _, ok := u.EditorSrc().FileList(wt.ID)
	if !ok {
		return nil
	}
	var out []SearchItem
	for _, r := range fuzzy.Match(text, paths, fuzzy.Options{Limit: limit}) {
		p := paths[r.Index]
		out = append(out, SearchItem{Kind: SearchFile, Id: "file:" + p, Title: p, Cmd: core.OpenFile{WorktreeID: wt.ID, Path: p, Line: line, Col: max(col-1, 0)}})
	}
	return out
}

func LooksLikeAFile(query string) bool {
	return strings.ContainsAny(strings.TrimSpace(query), "./")
}
