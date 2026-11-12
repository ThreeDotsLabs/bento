package spacesettings

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Change struct {
	Key       string
	Row       Row
	Was, Now  string
	Direction Direction
}

func TeamValues(team []byte) map[string]string { return fileValues(team, InTeam) }

func fileValues(text []byte, in Files) map[string]string {
	out := map[string]string{}
	doc := spacefile.ParseDoc(text)
	for _, r := range Rows {
		if r.Files&in == 0 {
			continue
		}
		for k, at := range doc.Lookup(r.Key) {
			out[k] = at.Text
		}
	}
	return out
}

func Diff(was, now map[string]string) []Change {
	var out []Change
	seen := map[string]bool{}
	add := func(k string) {
		if seen[k] {
			return
		}
		seen[k] = true
		w, n := was[k], now[k]
		if spacefile.SameValue(w, n) {
			return
		}
		c := Change{Key: k, Was: w, Now: n, Direction: Looser}
		if r, ok := Find(k); ok {
			c.Row, c.Direction = r, r.Direction(w, n)
		}
		out = append(out, c)
	}
	for k := range was {
		add(k)
	}
	for k := range now {
		add(k)
	}
	order := func(c Change) int {
		if i := slices.IndexFunc(Rows, func(r Row) bool { return r.Key == c.Row.Key }); i >= 0 {
			return i
		}
		return len(Rows)
	}
	slices.SortFunc(out, func(a, b Change) int {
		if d := order(a) - order(b); d != 0 {
			return d
		}
		if a.Key < b.Key {
			return -1
		}
		if a.Key > b.Key {
			return 1
		}
		return 0
	})
	return out
}

var scriptKeys = []string{
	"agent.command", "run", "accounts.*", "sandbox.image.dockerfile", "sandbox.image.context",
	"sandbox.image.args.*", "sandbox.agent", "sandbox.secrets.*", "sandbox.setup",
	"sandbox.services.*", "worktree.on-create", "worktree.on-remove",
}

func (r Row) Script() bool { return slices.Contains(scriptKeys, r.Key) }

func Name(key string) string {
	r, ok := Find(key)
	if !ok {
		return key
	}
	if !strings.Contains(r.Key, "*") {
		return r.Label
	}
	parts := spacefile.SplitPath(key)
	if strings.HasPrefix(r.Key, ScriptKeyPrefix) {
		name := r.Label + ": " + core.ScriptKind(parts[2]).Label()
		if len(parts) > 3 {
			name += " · " + parts[3]
		}
		return name
	}
	return r.Label + " " + parts[len(parts)-1]
}

type Around struct {
	Mine        map[string]string
	SandboxTypo bool
}

var sandboxedWords = []string{"mac", "docker", "vm"}

func (a Around) sandboxed(team string) bool {
	if a.SandboxTypo {
		return false
	}
	if mine, ok := a.Mine["sandbox.runs-in"]; ok {
		team = mine
	}
	r, _ := Find("sandbox.runs-in")
	return slices.Contains(sandboxedWords, word(r, team))
}

func commandHeld(applied, now map[string]string, around Around) bool {
	const k = "sandbox.runs-in"
	after := now[k]
	if r, _ := Find(k); r.Direction(applied[k], now[k]) == Looser {
		after = applied[k]
	}
	return around.sandboxed(now[k]) && around.sandboxed(after)
}

func Pull(t core.TeamSettings, now map[string]string, around Around, from core.TeamCommit, at time.Time) (values map[string]string, waiting, applied []core.TeamChange) {
	if t.Applied == nil {
		return maps.Clone(now), nil, nil
	}
	values = maps.Clone(t.Applied)
	held := commandHeld(t.Applied, now, around)
	for _, c := range Diff(t.Applied, now) {
		script := c.Row.Script()
		if c.Key == "agent.command" && c.Direction == Looser && held {
			c.Direction, script = Neutral, false
		}
		tc := core.TeamChange{Key: c.Key, Label: Name(c.Key), Was: c.Was, Now: c.Now, Looser: c.Direction == Looser,
			Script: script, From: from, At: at}
		if !tc.Looser {
			if c.Now == "" {
				delete(values, c.Key)
			} else {
				values[c.Key] = c.Now
			}
			applied = append(applied, tc)
			continue
		}
		if i := slices.IndexFunc(t.Waiting, func(w core.TeamChange) bool {
			return w.Key == c.Key && spacefile.SameValue(w.Now, c.Now)
		}); i >= 0 {
			tc = t.Waiting[i]
			tc.Was = c.Was
		}
		waiting = append(waiting, tc)
	}
	return values, waiting, applied
}
