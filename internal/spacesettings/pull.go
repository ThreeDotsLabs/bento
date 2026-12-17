package spacesettings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Change struct {
	Key       string
	Row       Row
	Was, Now  string
	Direction Direction
}

func TeamValues(team []byte) map[string]string { return fileValues(team, InTeam) }

func PullValues(team []byte) map[string]string {
	out := fileValues(team, InTeam)
	doc := spacefile.ParseDoc(team)
	for _, k := range RowlessKeys {
		for key, at := range doc.Lookup(k.Key) {
			out[key] = valueText(at.Text)
		}
	}
	return out
}

func fileValues(text []byte, in Files) map[string]string {
	out := map[string]string{}
	doc := spacefile.ParseDoc(text)
	for _, r := range Rows {
		if r.Files&in == 0 {
			continue
		}
		for k, at := range doc.Lookup(r.Key) {
			out[k] = valueText(at.Text)
		}
	}
	return out
}

func valueText(text string) string {
	if text == "" {
		return "null"
	}
	return text
}

func Diff(was, now map[string]string) []Change {
	var out []Change
	seen := map[string]bool{}
	add := func(k string) {
		if seen[k] {
			return
		}
		seen[k] = true
		w, wok := was[k]
		n, nok := now[k]
		same := spacefile.SameValue(w, n)
		if same && (wok == nok || !nok) {
			return
		}
		c := Change{Key: k, Was: w, Now: n, Direction: Looser}
		r, ok := Find(k)
		if ok {
			c.Row = r
		}
		switch {
		case same:
			if ClassOf(k) == NeverAsks {
				c.Direction = Neutral
			}
		case ok && readable(n):
			c.Direction = r.Direction(w, n)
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

func Name(key string) string { return said.Marked(name(key)) }

func name(key string) string {
	r, ok := Find(key)
	if !ok {
		if k, ok := rowless(key); ok {
			if strings.Contains(k.Key, "*") {
				parts := spacefile.SplitPath(key)
				return k.Label + " " + parts[len(parts)-1]
			}
			return k.Label
		}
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

type Judge struct {
	Record     *core.RepoRecord
	Trusted    bool
	Script     func(kind core.ScriptKind, text string) bool
	KeepsInUse bool
}

func KeepsInUse(rec *core.RepoRecord) bool {
	return !rec.Trusted() && (rec == nil || rec.Answered.IsZero())
}

var scriptKinds = map[string]core.ScriptKind{
	"run":                core.ScriptRun,
	"worktree.on-create": core.ScriptOnCreate,
	"worktree.on-remove": core.ScriptOnRemove,
	"agent.command":      core.ScriptAgent,
}

func ScriptKindOf(key, value string) (core.ScriptKind, string, bool) {
	kind, ok := scriptKinds[key]
	if !ok || value == "" {
		return "", "", false
	}
	v, _ := spacefile.ValueOf(value)
	text, _ := v.(string)
	if strings.TrimSpace(text) == "" {
		return "", "", false
	}
	return kind, text, true
}

func (j Judge) allows(key, value string) bool {
	if j.Record.Allows(key, ValueHash(key, value)) {
		return true
	}
	if j.Script == nil {
		return false
	}
	kind, text, ok := ScriptKindOf(key, value)
	return ok && j.Script(kind, text)
}

func (j Judge) alone(key, value string) bool {
	return value == "" || ClassOf(key) == NeverAsks || j.allows(key, value) || direction(key, "", value) != Looser
}

func (j Judge) InUse(key, value string) bool { return j.alone(key, value) }

func direction(key, was, now string) Direction {
	one := func(v string) map[string]string {
		if v == "" {
			return nil
		}
		return map[string]string{key: v}
	}
	cs := Diff(one(was), one(now))
	if len(cs) == 0 {
		return Neutral
	}
	return cs[0].Direction
}

func same(a, b string) bool { return (a == "") == (b == "") && spacefile.SameValue(a, b) }

func ValueHash(key, value string) string {
	canon := "\x00unset"
	if value != "" {
		canon = value
		if v, ok := spacefile.ValueOf(value); ok {
			if b, err := json.Marshal(v); err == nil {
				canon = string(b)
			}
		}
	}
	sum := sha256.Sum256([]byte(key + "\x00" + canon))
	return hex.EncodeToString(sum[:])
}

func Pull(t core.TeamSettings, now map[string]string, j Judge, from core.TeamCommit, at time.Time) (values map[string]string, waiting, applied []core.TeamChange, allow []core.RecordedValue) {
	values = map[string]string{}
	keys := map[string]bool{}
	for k := range t.Applied {
		keys[k] = true
	}
	for k := range now {
		keys[k] = true
	}
	for _, k := range orderKeys(slices.Collect(maps.Keys(keys))) {
		cur, nv := t.Applied[k], now[k]
		base := ""
		if cur != "" && j.alone(k, cur) {
			base = cur
		}
		r, hasRow := Find(k)
		tc := core.TeamChange{Key: k, Label: Name(k), Was: cur, Now: nv, Hash: ValueHash(k, nv), Script: hasRow && r.Script(), From: from, At: at}
		ok, tighter, trusted := false, false, false
		switch {
		case ClassOf(k) == NeverAsks, same(nv, base), j.allows(k, nv):
			ok = true
		case direction(k, base, nv) != Looser:
			ok, tighter = true, true
		case j.Trusted:
			ok, trusted = true, true
		}
		if ok {
			if nv != "" {
				values[k] = nv
			}
			if tighter && base != "" && !j.alone(k, nv) {
				allow = append(allow, core.RecordedValue{Key: k, Hash: tc.Hash, Why: core.AllowedTighter, At: at})
			}
			if j.Trusted && nv != "" && !j.alone(k, nv) && !(tighter && base != "") {
				allow = append(allow, core.RecordedValue{Key: k, Hash: tc.Hash, Why: core.AllowedTrusted, At: at})
			}
			if trusted && !same(cur, nv) {
				tc.ByTrust = true
			}
			if t.Applied != nil && !same(cur, nv) {
				applied = append(applied, tc)
			}
			continue
		}
		tc.Was, tc.Looser = base, true
		if i := slices.IndexFunc(t.Waiting, func(w core.TeamChange) bool { return w.Key == k && same(w.Now, nv) }); i >= 0 {
			tc = t.Waiting[i]
			tc.Was, tc.Hash, tc.Looser = base, ValueHash(k, nv), true
		}
		tc.Kept = tc.Kept || j.Record.Refuses(k, tc.Hash)
		tc.InUse = ""
		switch {
		case cur != "" && base == "" && j.KeepsInUse && !tc.Kept:
			values[k], tc.InUse = cur, cur
			if same(nv, cur) {
				tc.InUse = tc.Now
			}
		case base != "":
			values[k] = base
		}
		waiting = append(waiting, tc)
	}
	return values, waiting, applied, allow
}

func orderKeys(keys []string) []string {
	order := func(k string) int {
		r, _ := Find(k)
		if i := slices.IndexFunc(Rows, func(x Row) bool { return x.Key == r.Key }); i >= 0 && r.Key != "" {
			return i
		}
		return len(Rows)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if d := order(a) - order(b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	return keys
}

func WaitsAtAdd(team []byte, j Judge) []core.TeamChange {
	if len(team) == 0 {
		return nil
	}
	_, waiting, _, _ := Pull(core.TeamSettings{}, PullValues(team), j, core.TeamCommit{}, time.Time{})
	out := core.TeamSettings{Waiting: waiting}.Asking()
	if _, err := spacefile.Parse(spacefile.Project.Rel(), team); err != nil {
		why := said.Marked(spacefile.ProblemOf(err).Detail())
		for i := range out {
			out[i].Unread = why
		}
	}
	return out
}
