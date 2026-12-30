package localcmd

import (
	"fmt"
	"sort"
	"strings"
)

func norm(s string) string {
	s = unPossessive(strings.ToLower(strings.TrimSpace(s)))
	return strings.NewReplacer("-", " ", "_", " ", ".", " ", "/", " ").Replace(s)
}

func lev(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func similar(typed, name string) float64 {
	t, n := norm(typed), norm(name)
	if t == "" {
		return 0
	}
	if t == n {
		return 1
	}
	whole := 1 - float64(lev(t, n))/float64(max(len([]rune(t)), len([]rune(n))))
	best := whole
	tw, nw := strings.Fields(t), strings.Fields(n)
	if len(tw) < len(nw) {
		head := strings.Join(nw[:len(tw)], " ")
		part := 1 - float64(lev(t, head))/float64(max(len([]rune(t)), len([]rune(head))))
		best = max(best, part*0.95)
	}
	return best
}

func grounded(sentence, value string) bool {
	s := norm(sentence)
	for _, word := range strings.Fields(norm(value)) {
		if !strings.Contains(s, strings.Trim(word, `"':,`)) {
			return false
		}
	}
	return true
}

type match struct {
	name  string
	score float64
}

func best(typed string, names []string) (match, match) {
	var ms []match
	for _, n := range names {
		ms = append(ms, match{n, similar(typed, n)})
	}
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].score > ms[j].score })
	ms = append(ms, match{}, match{})
	return ms[0], ms[1]
}

func resolve(w World, sentence string, c Call) (Call, string) {
	out, problem, _ := place(w, sentence, c)
	return out, problem
}

func place(w World, sentence string, c Call) (Call, string, []Place) {
	if !grounded(sentence, c.Space) {
		c.Space = ""
	}
	if !grounded(sentence, c.Worktree) {
		c.Worktree = ""
	}
	if !grounded(sentence, c.Base) {
		c.Base = ""
	}
	if !grounded(sentence, c.Prompt) {
		c.Prompt = ""
	}
	if c.Action == "new_worktree" {
		c.Branch, c.Worktree = strings.Trim(c.Worktree, "\"'`\u201c\u201d\u201e"), ""
	}
	out := c
	if c.Action == "none" || c.Action == "show" || c.Action == "several" {
		return out, "", nil
	}
	unfinished := func(typed string) bool {
		all, name := strings.Fields(norm(sentence)), strings.Fields(norm(typed))
		return w.Typing && len(all) > 0 && len(name) > 0 && all[len(all)-1] == name[len(name)-1]
	}
	nothing := func(typed, problem string) (Call, string, []Place) {
		if words := strings.Fields(norm(typed)); unfinished(typed) && len([]rune(words[len(words)-1])) < 3 {
			return Call{Action: None}, "", nil
		}
		return out, problem, nil
	}
	if c.Action == "list_agents" {
		out.Worktree, out.Base, out.Prompt, out.Branch = "", "", "", ""
		if out.Space == "" {
			return out, "", nil
		}
		one, _, _ := spacesSaid(w, out.Space, unfinished(out.Space))
		if one == "" {
			return nothing(c.Space, fmt.Sprintf("no space like %q", c.Space))
		}
		out.Space = one
		return out, "", nil
	}
	worktreesOf := func(space string) []string {
		for _, s := range w.Spaces {
			if s.Name == space {
				return s.Worktrees
			}
		}
		return nil
	}
	inSpace := func(space string) string {
		if space == w.Current.Space {
			return w.Current.Worktree
		}
		return worktreesOf(space)[0]
	}
	var spaces []string
	for _, s := range w.Spaces {
		spaces = append(spaces, s.Name)
	}
	blank := func(s string) bool {
		switch norm(s) {
		case "", "here", "this", "this worktree", "current", "tutaj", "tu",
			"terminal", "shell", "agent", "claude", "branch", "worktree", "new", "open":
			return true
		}
		return false
	}
	if blank(c.Space) {
		out.Space = ""
	}
	if blank(c.Worktree) || norm(c.Worktree) == norm(c.Space) {
		out.Worktree = ""
	}

	if out.Worktree == "" && strings.Count(out.Space, "/") == 1 && c.Action != "new_worktree" {
		out.Space, out.Worktree, _ = strings.Cut(out.Space, "/")
		out.Space, out.Worktree = strings.TrimSpace(out.Space), strings.TrimSpace(out.Worktree)
	}
	if out.Space != "" && out.Worktree == "" && c.Action != "new_worktree" {
		if sp, wt, ok := twoNames(w, out.Space); ok {
			out.Space, out.Worktree = sp, wt
		}
	}
	if out.Space != "" && out.Worktree == "" && c.Action != "new_worktree" {
		exactSpace := false
		for _, s := range spaces {
			exactSpace = exactSpace || norm(s) == norm(out.Space)
		}
		for _, s := range w.Spaces {
			for _, wt := range s.Worktrees {
				if !exactSpace && norm(wt) == norm(out.Space) {
					out.Worktree, out.Space = out.Space, ""
				}
			}
		}
	}
	spaceTyped := out.Space
	if out.Space != "" {
		one, several, _ := spacesSaid(w, out.Space, unfinished(out.Space))
		switch {
		case one != "":
			out.Space = one
		case len(several) > 0:
			return out, fmt.Sprintf("%q is %s", spaceTyped, strings.Join(several, " or ")), nil
		case out.Worktree == "" && c.Action != "new_worktree":
			out.Worktree, out.Space = out.Space, ""
		case c.Action != "new_worktree":
			p, _, whole := worktreesSaid(w, spaceTyped+" "+out.Worktree, "", unfinished(out.Worktree))
			if p == (Place{}) || !whole {
				p, _, whole = worktreesSaid(w, spaceTyped, "", unfinished(spaceTyped))
			}
			if p == (Place{}) || !whole {
				return nothing(spaceTyped, fmt.Sprintf("no space like %q", spaceTyped))
			}
			out.Space, out.Worktree, out.Branch, out.Base = p.Space, p.Worktree, "", ""
			return out, "", nil
		default:
			return nothing(spaceTyped, fmt.Sprintf("no space like %q", spaceTyped))
		}
	}
	if c.Action == "new_worktree" {
		if out.Branch == "" {
			return out, "no branch name", nil
		}
		if out.Base != "" {
			if p, _, _ := worktreesSaid(w, out.Base, out.Space, false); p != (Place{}) {
				out.Space, out.Base = p.Space, p.Worktree
			}
		}
		if out.Space == "" {
			out.Space = w.Current.Space
		}
		out.Worktree = ""
		return out, "", nil
	}
	out.Branch, out.Base = "", ""
	fits := func(several []Place) string {
		return fmt.Sprintf("%q fits %d worktrees", c.Worktree, len(several))
	}
	switch {
	case out.Space == "" && out.Worktree == "":
		if c.Action == "open_worktree" && !hereRe.MatchString(sentence) {
			return Call{Action: None}, "", nil
		}
		out.Space, out.Worktree = w.Current.Space, w.Current.Worktree
	case out.Worktree == "":
		out.Worktree = inSpace(out.Space)
	case out.Space != "":
		p, several, _ := worktreesSaid(w, out.Worktree, out.Space, unfinished(out.Worktree))
		switch {
		case p != (Place{}):
			out.Worktree = p.Worktree
		case len(several) > 0:
			return out, fits(several), several
		default:
			if q, _, whole := worktreesSaid(w, spaceTyped+" "+c.Worktree, "", unfinished(c.Worktree)); q != (Place{}) && whole {
				out.Space, out.Worktree = q.Space, q.Worktree
			} else if q, _ := worktreeAmong(w, c.Worktree, out.Space); q != (Place{}) {
				out.Worktree = q.Worktree
			} else {
				return nothing(c.Worktree, fmt.Sprintf("no worktree like %q in %s", c.Worktree, out.Space))
			}
		}
	default:
		p, several, whole := worktreesSaid(w, out.Worktree, "", unfinished(out.Worktree))
		sp, _, spaceWhole := spacesSaid(w, out.Worktree, unfinished(out.Worktree))
		switch {
		case sp != "" && spaceWhole && !whole:
			out.Space, out.Worktree = sp, inSpace(sp)
		case p != (Place{}):
			out.Space, out.Worktree = p.Space, p.Worktree
		case len(several) > 0:
			if named := inSaidSpace(w, sentence, several); len(named) == 1 {
				out.Space, out.Worktree = named[0].Space, named[0].Worktree
				break
			}
			return out, fits(several), several
		case sp != "":
			out.Space, out.Worktree = sp, inSpace(sp)
		default:
			q, many := worktreeAmong(w, out.Worktree, "")
			switch {
			case q != (Place{}):
				out.Space, out.Worktree = q.Space, q.Worktree
			case len(many) > 0:
				return out, fits(many), many
			default:
				return nothing(out.Worktree, fmt.Sprintf("no worktree like %q", out.Worktree))
			}
		}
	}
	if c.Action == "open_worktree" {
		out.Prompt = ""
	}
	return out, "", nil
}

func twoNames(w World, typed string) (space, worktree string, ok bool) {
	words := strings.Fields(norm(typed))
	if len(words) < 2 {
		return "", "", false
	}
	for _, s := range w.Spaces {
		if norm(s.Name) == norm(typed) {
			return "", "", false
		}
	}
	bestScore := 0.0
	for cut := 1; cut < len(words); cut++ {
		left, right := strings.Join(words[:cut], " "), strings.Join(words[cut:], " ")
		for _, pair := range [][2]string{{left, right}, {right, left}} {
			for _, s := range w.Spaces {
				a := similar(pair[0], s.Name)
				if a < 0.8 {
					continue
				}
				m, _ := best(pair[1], s.Worktrees)
				if m.score >= 0.8 && a+m.score > bestScore {
					bestScore, space, worktree = a+m.score, s.Name, m.name
				}
			}
		}
	}
	return space, worktree, bestScore > 0
}
