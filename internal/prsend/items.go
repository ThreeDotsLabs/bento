package prsend

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/github"
)

type ItemKind int

const (
	ItemCheck ItemKind = iota
	ItemGroup
	ItemUnnamed
	ItemConflict
	ItemNews
	ItemThread
	ItemComment
)

type ItemState int

const (
	ItemAsRead ItemState = iota
	ItemNew
	ItemPassed
	ItemEdited
)

type Item struct {
	Key    string
	Kind   ItemKind
	Label  string
	Note   string
	Lines  string
	Lead   string
	Checks []github.Check
	Post   Post
	On     bool
	State  ItemState
}

func (it Item) ShownNote() string {
	switch it.State {
	case ItemNew:
		return "new"
	case ItemPassed:
		return "passed now"
	case ItemEdited:
		return "edited: its lines stay"
	}
	return it.Note
}

func (it Item) IsCheck() bool { return it.Kind == ItemCheck || it.Kind == ItemGroup }

func Items(f Facts) []Item {
	pr := fmt.Sprintf("PR #%d: ", f.Number)
	items := checkItems(f, pr)
	if f.Unnamed {
		line := pr + "checks failed"
		if f.Unread != "" {
			line = pr + "checks failed; which block the merge is unknown (" + f.Unread + ")"
		}
		items = append(items, Item{Key: "unnamed", Kind: ItemUnnamed, Label: "Checks failed", Note: "blocks the merge", Lines: line, Lead: pr + "checks failed"})
	}
	if f.Conflict != "" {
		items = append(items, Item{Key: "conflict", Kind: ItemConflict, Label: "Conflicts with " + f.Conflict, Note: "blocks the merge", Lines: pr + "conflicts with " + f.Conflict, Lead: pr + "conflicts with " + f.Conflict})
	}
	posts := len(f.Threads) + len(f.Comments)
	if f.News != "" && (len(items) == 0 || posts == 0) {
		items = append(items, Item{Key: "news", Kind: ItemNews, Label: f.News, Lines: pr + f.News, Lead: pr + f.News})
	}
	for _, p := range f.Threads {
		items = append(items, Item{Key: "thread:" + p.Thread, Kind: ItemThread, Label: p.Author + " on " + path.Base(p.Where), Note: "thread", Post: p,
			Lines: p.Author + " on " + p.Where + ": " + strconv.Quote(strings.TrimSpace(p.Body)), Lead: p.Author + " on " + p.Where + ": "})
	}
	for _, p := range f.Comments {
		items = append(items, Item{Key: "comment:" + p.Author + "@" + p.At.Format(time.RFC3339), Kind: ItemComment, Label: p.Author + " on the conversation", Note: "comment", Post: p,
			Lines: p.Author + " on the conversation: " + strconv.Quote(strings.TrimSpace(p.Body)), Lead: p.Author + " on the conversation: "})
	}
	return items
}

func checkItems(f Facts, pr string) []Item {
	failed := map[string]github.Check{}
	for _, c := range f.Checks {
		failed[c.Name] = c
	}
	done := map[string]bool{}
	var out []Item
	rows := func(tree []github.CheckNode) {
		for _, n := range tree {
			var jobs []github.Check
			for _, c := range n.Leaves() {
				if fc, ok := failed[c.Name]; ok && !done[c.Name] {
					jobs = append(jobs, fc)
					done[c.Name] = true
				}
			}
			switch len(jobs) {
			case 0:
			case 1:
				it := checkItem(pr, jobs[0])
				it.Key = "check:" + n.Path
				out = append(out, it)
			default:
				note := github.GroupSummary(n.Leaves())
				if slices.ContainsFunc(jobs, func(c github.Check) bool { return c.Required }) {
					note += " · blocks the merge"
				}
				var lines []string
				for _, c := range jobs {
					lines = append(lines, checkLines(pr, c))
				}
				out = append(out, Item{Key: "check:" + n.Path, Kind: ItemGroup, Label: n.Name, Note: note, Checks: jobs, Lines: strings.Join(lines, "\n"), Lead: checkLead(pr, jobs[0])})
			}
		}
	}
	rows(github.CheckTree(f.Latest))
	var rest []github.Check
	for _, c := range f.Checks {
		if !done[c.Name] {
			rest = append(rest, c)
		}
	}
	rows(github.CheckTree(rest))
	return out
}

func checkItem(pr string, c github.Check) Item {
	it := Item{Key: "check:" + c.Name, Kind: ItemCheck, Label: c.Name, Checks: []github.Check{c}, Lines: checkLines(pr, c), Lead: checkLead(pr, c)}
	if c.Required {
		it.Note = "blocks the merge"
	}
	return it
}

func checkLead(pr string, c github.Check) string { return pr + "check " + c.Name + " failed" }

func checkLines(pr string, c github.Check) string {
	line := checkLead(pr, c)
	if c.Required {
		line += " (required, blocks the merge)"
	}
	if c.Why != "" {
		line += ": " + c.Why
	}
	lines := []string{line}
	if c.URL != "" {
		lines = append(lines, c.URL)
	}
	if logs := CheckLogs(c); logs != "" {
		lines = append(lines, logs)
	}
	return strings.Join(lines, "\n")
}

func Running(f Facts) string {
	if len(f.Running) == 0 {
		return ""
	}
	return "Still running: " + strings.Join(f.Running, ", ")
}

func Compose(items []Item, running string) string {
	var blocks []string
	for _, it := range items {
		if it.On {
			blocks = append(blocks, it.Lines)
		}
	}
	if running != "" {
		blocks = append(blocks, running)
	}
	return strings.Join(blocks, "\n")
}

func findBlock(text, block string) (start, end int, ok bool) {
	if block == "" {
		return 0, 0, false
	}
	for from := 0; from <= len(text); {
		i := strings.Index(text[from:], block)
		if i < 0 {
			return 0, 0, false
		}
		i += from
		end := i + len(block)
		if (i == 0 || text[i-1] == '\n') && (end == len(text) || text[end] == '\n') {
			return i, end, true
		}
		from = i + 1
	}
	return 0, 0, false
}

func removeBlock(text, block string) (string, bool) {
	i, end, ok := findBlock(text, block)
	if !ok {
		return text, false
	}
	switch {
	case end < len(text):
		end++
	case i > 0:
		i--
	}
	return text[:i] + text[end:], true
}

func replaceBlock(text, block, next string) (string, bool) {
	i, end, ok := findBlock(text, block)
	if !ok {
		return text, false
	}
	return text[:i] + next + text[end:], true
}

func Edited(text string, items []Item, i int) bool {
	it := items[i]
	if _, _, ok := findBlock(text, it.Lines); ok {
		return false
	}
	for _, l := range strings.Split(it.Lines, "\n") {
		if _, _, ok := findBlock(text, l); ok && strings.TrimSpace(l) != "" {
			return true
		}
	}
	if it.Lead == "" {
		return false
	}
	for j, o := range items {
		if j != i && o.On {
			text, _ = removeBlock(text, o.Lines)
		}
	}
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, it.Lead) {
			return true
		}
	}
	return false
}

func placeBlock(text, block string, before, after []string) string {
	for i := len(before) - 1; i >= 0; i-- {
		if _, end, ok := findBlock(text, before[i]); ok {
			return text[:end] + "\n" + block + text[end:]
		}
	}
	for _, b := range after {
		if start, _, ok := findBlock(text, b); ok {
			return text[:start] + block + "\n" + text[start:]
		}
	}
	if text == "" || strings.HasSuffix(text, "\n") {
		return text + block
	}
	return text + "\n" + block
}

func place(text string, items []Item, i int, running string) string {
	var before, after []string
	for j, it := range items {
		if !it.On || j == i {
			continue
		}
		if j < i {
			before = append(before, it.Lines)
		} else {
			after = append(after, it.Lines)
		}
	}
	if running != "" {
		after = append(after, running)
	}
	return placeBlock(text, items[i].Lines, before, after)
}

func TickWhatIsIn(text string, items []Item) {
	for i := range items {
		_, _, ok := findBlock(text, items[i].Lines)
		items[i].On = ok
	}
	for i := range items {
		if !items[i].On && Edited(text, items, i) {
			items[i].On = true
		}
	}
}

func Untick(text string, items []Item, i int) string {
	it := &items[i]
	it.On = false
	if t, ok := removeBlock(text, it.Lines); ok {
		return t
	}
	if Edited(text, items, i) && it.State != ItemPassed {
		it.State = ItemEdited
	}
	return text
}

func Tick(text string, items []Item, i int, running string) string {
	it := &items[i]
	it.On = true
	if it.State == ItemEdited {
		it.State = ItemAsRead
		return text
	}
	if _, _, ok := findBlock(text, it.Lines); ok {
		return text
	}
	return place(text, items, i, running)
}

func Merge(text string, old []Item, oldRunning string, next []Item, running string, wasRead bool, passed func(name string) bool) (string, []Item) {
	inNext := map[string]int{}
	for i, it := range next {
		inNext[it.Key] = i
	}
	inOld := map[string]int{}
	for i, it := range old {
		inOld[it.Key] = i
	}
	var out []Item
	below := func(text, block string) string {
		var after []string
		if oldRunning != "" {
			after = []string{oldRunning}
		}
		return placeBlock(text, block, nil, after)
	}
	keep := func(o, n Item) Item {
		n.On, n.State = o.On, o.State
		if o.On {
			text, _ = replaceBlock(text, o.Lines, n.Lines)
		}
		return n
	}
	if wasRead {
		for i, o := range old {
			j, ok := inNext[o.Key]
			switch {
			case ok && o.State == ItemPassed:
				n := next[j]
				n.On, n.State = true, ItemNew
				if t, ok := replaceBlock(text, o.Lines, n.Lines); ok {
					text = t
				} else if !Edited(text, old, i) {
					text = below(text, n.Lines)
				}
				out = append(out, n)
			case ok:
				out = append(out, keep(o, next[j]))
			case o.IsCheck() && o.State != ItemPassed && allPassed(o.Checks, passed):
				if o.On {
					text, _ = removeBlock(text, o.Lines)
				}
				o.On, o.State = false, ItemPassed
				out = append(out, o)
			default:
				out = append(out, o)
			}
		}
		for _, n := range next {
			if _, ok := inOld[n.Key]; ok {
				continue
			}
			n.On, n.State = true, ItemNew
			out = append(out, n)
			text = below(text, n.Lines)
		}
	} else {
		for _, o := range old {
			if _, ok := inNext[o.Key]; !ok && o.On {
				text, _ = removeBlock(text, o.Lines)
			}
		}
		for _, n := range next {
			if i, ok := inOld[n.Key]; ok {
				out = append(out, keep(old[i], n))
				continue
			}
			n.On = true
			out = append(out, n)
		}
		for i := range out {
			if _, ok := inOld[out[i].Key]; !ok {
				text = place(text, out, i, oldRunning)
			}
		}
	}
	switch {
	case oldRunning == running:
	case oldRunning == "":
		if running != "" {
			text = placeBlock(text, running, nil, nil)
		}
	case running == "":
		text, _ = removeBlock(text, oldRunning)
	default:
		text, _ = replaceBlock(text, oldRunning, running)
	}
	return text, out
}

func allPassed(cs []github.Check, passed func(name string) bool) bool {
	if len(cs) == 0 || passed == nil {
		return false
	}
	for _, c := range cs {
		if !passed(c.Name) {
			return false
		}
	}
	return true
}

func Refill(text string, old []Item, oldRunning string, next []Item, running string) string {
	for _, o := range old {
		if o.On {
			text, _ = removeBlock(text, o.Lines)
		}
	}
	if oldRunning != "" {
		text, _ = removeBlock(text, oldRunning)
	}
	own := strings.Trim(text, "\n")
	fresh := Compose(next, running)
	switch {
	case own == "":
		return fresh
	case fresh == "":
		return own
	}
	return fresh + "\n" + own
}
