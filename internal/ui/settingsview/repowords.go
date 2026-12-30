package settingsview

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type repoGroup = spacesettings.PromptGroup

const (
	groupRuns   = spacesettings.GroupRuns
	groupReads  = spacesettings.GroupReads
	groupSends  = spacesettings.GroupSends
	groupPast   = spacesettings.GroupPast
	groupBuilds = spacesettings.GroupBuilds
)

var repoGroups = spacesettings.PromptGroups

func sandboxPhrase(sb core.SandboxType) string { return spacesettings.SandboxPhrase(sb) }
func repoGroupTitle(g repoGroup, space string, sb core.SandboxType) string {
	return spacesettings.PromptGroupTitle(g, space, sb)
}
func repoGroupOf(key, value string, sb core.SandboxType) repoGroup {
	return spacesettings.PromptGroupOf(key, value, sb)
}
func promptSandbox(cs []core.TeamChange, cur core.SandboxType) core.SandboxType {
	return spacesettings.PromptSandbox(cs, cur)
}
func groupCounts(cs []core.TeamChange, sb core.SandboxType) map[repoGroup]int {
	return spacesettings.PromptGroupCounts(cs, sb)
}
func promptTitle(space string, cs []core.TeamChange, sb core.SandboxType) string {
	return spacesettings.PromptTitle(space, cs, sb)
}
func lowerWord(s string) string  { return spacesettings.LowerWord(s) }
func andJoin(ws []string) string { return spacesettings.AndJoin(ws) }

func onDay(now, t time.Time) string {
	if d := dayWords(now, t); d != "today" {
		return "on " + d
	}
	return "today"
}

func dayWords(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	if DayStart(now).Equal(DayStart(t)) {
		return "today"
	}
	return t.Local().Format("2 Jan")
}

func commits(cs []core.TeamChange) []core.TeamCommit {
	var out []core.TeamCommit
	for _, c := range cs {
		if c.From.Hash == "" || slices.ContainsFunc(out, func(x core.TeamCommit) bool { return x.Hash == c.From.Hash }) {
			continue
		}
		out = append(out, c.From)
	}
	return out
}

func promptReason(sp core.Space, cs []core.TeamChange, recordsSince, now time.Time, home string) (quote, by, fact string) {
	switch sp.Team.Why {
	case core.TeamWaitsNew:
		return "", "", "From " + tildeOf(home, sp.Path) + " · nothing of it is in use yet"
	case core.TeamWaitsNoRecord:
		const head, stay = "bento has no record that you allowed these. ", ", and they stay in use until you answer."
		at := time.Time{}
		for _, c := range cs {
			if !c.At.IsZero() {
				at = c.At
				break
			}
		}
		if recordsSince.IsZero() || !at.IsZero() && absDur(at.Sub(recordsSince)) < time.Hour {
			since := recordsSince
			if since.IsZero() {
				since = now
			}
			update := "today's update"
			if d := dayWords(now, since); d != "today" {
				update = "the update on " + d
			}
			return "", "", head + "It used them without asking until " + update + stay
		}
		return "", "", head + "It lost that record" + stay
	}
	cms := commits(cs)
	switch {
	case len(cms) > 1:
		var hs, who []string
		for _, c := range cms {
			hs = append(hs, uiShort(c.Hash))
			if c.By != "" && !slices.Contains(who, c.By) {
				who = append(who, c.By)
			}
		}
		fact = fmt.Sprintf("%d commits: %s", len(cms), strings.Join(hs, ", "))
		if len(who) > 0 {
			fact += " · " + andJoin(who)
		}
		return "", "", fact
	case len(cms) == 1 && cms[0].Subject != "":
		return cms[0].Subject, strings.TrimPrefix(cms[0].By+", "+uiShort(cms[0].Hash), ", "), ""
	}
	if len(cs) > 0 && cs[0].From.Subject == "not committed" {
		return "", "", "Not committed, in the main checkout"
	}
	return "", "", ""
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func uiShort(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

func tildeOf(home, p string) string {
	if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func promptValue(text string) string { return spacesettings.PromptValue(text) }
func promptSub(sp core.Space, cs []core.TeamChange, c core.TeamChange, sb core.SandboxType, remote string) string {
	return spacesettings.PromptSubIn(sp, cs, c, sb, remote)
}

func fileEditable(space, key, worktrees string, inMain bool) string {
	return editableLine(space, "this runs", key, worktrees, inMain)
}

func groupEditable(space string, keys []string, worktrees string, inMain bool) string {
	what := "this runs"
	if len(keys) > 1 {
		what = "these run"
	}
	for _, k := range keys {
		if line := editableLine(space, what, k, worktrees, inMain); line != "" {
			return line
		}
	}
	return ""
}

func editableLine(space, what, key, worktrees string, inMain bool) string {
	r, _ := spacesettings.Find(key)
	switch r.Key {
	case "run", "worktree.on-create", "worktree.on-remove", "sandbox.services.*":
	default:
		return ""
	}
	switch {
	case spacesettings.WorktreesOf(worktrees) == core.WorktreesWrite:
		return "agents in " + space + " can change the files " + what + ": Other worktrees is Write"
	case inMain:
		return "agents in " + space + " can change the files " + what + ": an agent works in the main checkout"
	}
	return ""
}

const (
	stateWaits      = "Needs your review"
	stateInUseWaits = "In use until you answer"
	stateReachesNot = "In use · reaches nothing on your Mac"
	stateTrusted    = "In use · the repository is Trusted"
	stateOwn        = "Set by you, in space.local.yml"
)

func stateAllowed(now, at time.Time) string {
	if at.IsZero() {
		return "Allowed · asks again if it changes"
	}
	return "Allowed " + onDay(now, at) + " · asks again if it changes"
}

func stateRefused(now, at time.Time, revoked bool) string {
	return "Not allowed · " + lowerWord(refusedHow(now, at, revoked))
}

func refusedHow(now, at time.Time, revoked bool) string {
	how := "You said Don't Allow"
	if revoked {
		how = "You revoked it"
	}
	if at.IsZero() {
		return how
	}
	return how + " " + onDay(now, at)
}

func recorded(r *core.RepoRecord, key, value string) (core.RecordedValue, bool) {
	if r == nil {
		return core.RecordedValue{}, false
	}
	h := spacesettings.ValueHash(key, value)
	i := slices.IndexFunc(r.Values, func(v core.RecordedValue) bool { return v.Key == key && v.Hash == h })
	if i < 0 {
		return core.RecordedValue{}, false
	}
	return r.Values[i], true
}

type fileRow struct {
	Key, Label, Value, State string
	Waits, Allowed, Refused  bool
	Hash                     string
	Was, From                string
	Changed                  bool
}

func fileRows(sp core.Space, st core.SandboxSettings, now time.Time) []fileRow {
	rec := st.Record(sp.Repo())
	trusted := rec.Trusted()
	seen := map[string]bool{}
	var out []fileRow
	for _, c := range sp.Team.Waiting {
		seen[c.Key] = true
		r := fileRow{Key: c.Key, Label: said.Marked(kit.CmpOr(c.Label, spacesettings.Name(c.Key))), Value: c.Now, Hash: c.Hash}
		switch {
		case c.Kept:
			at, revoked := time.Time{}, false
			if v, ok := recorded(rec, c.Key, c.Now); ok && v.Refused {
				at, revoked = v.At, v.Revoked
			}
			r.State, r.Refused = stateRefused(now, at, revoked), true
		case c.NowInUse():
			r.State, r.Waits = stateInUseWaits, true
		default:
			r.State, r.Waits = stateWaits, true
		}
		out = append(out, r)
	}
	for k, v := range sp.Team.Applied {
		if seen[k] {
			continue
		}
		r := fileRow{Key: k, Label: spacesettings.Name(k), Value: v, Hash: spacesettings.ValueHash(k, v)}
		rv, onRecord := recorded(rec, k, v)
		kind, text, isScript := spacesettings.ScriptKindOf(k, v)
		switch {
		case sp.Own[k] != "":
			r.State = stateOwn
		case spacesettings.ClassOf(k) == spacesettings.NeverAsks:
			r.State = stateReachesNot
		case onRecord && !rv.Refused && rv.Why == core.AllowedTrusted && trusted:
			r.State = stateTrusted
		case onRecord && !rv.Refused && rv.Why == core.AllowedAsWritten:
			r.State = "Set by you in Bento " + onDay(now, rv.At)
		case onRecord && !rv.Refused && rv.Why == core.AllowedTighter:
			r.State = "In use · tighter than what you allowed"
		case onRecord && !rv.Refused:
			r.State, r.Allowed = stateAllowed(now, rv.At), true
		case isScript:
			if at, ok := st.Allows(sp.Repo(), kind, text); ok {
				r.State, r.Allowed = stateAllowed(now, at), true
				break
			}
			r.State = "In use"
		case trusted:
			r.State = stateTrusted
		default:
			r.State = stateReachesNot
		}
		if ch, ok := sp.Team.JustChanged(k); ok {
			r.Changed, r.Was, r.From = true, ch.Was, commitWords(ch.From)
		}
		out = append(out, r)
	}
	order := func(k string) int {
		r, _ := spacesettings.Find(k)
		if i := slices.IndexFunc(spacesettings.Rows, func(x spacesettings.Row) bool { return x.Key == r.Key }); i >= 0 && r.Key != "" {
			return i
		}
		return len(spacesettings.Rows)
	}
	slices.SortStableFunc(out, func(a, b fileRow) int {
		if a.Changed != b.Changed {
			if a.Changed {
				return -1
			}
			return 1
		}
		if d := order(a.Key) - order(b.Key); d != 0 {
			return d
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

func lastAllowed(r *core.RepoRecord) time.Time { return r.LastAllowed() }

func runsWithLine(r *core.RepoRecord, now time.Time) string {
	if at := lastAllowed(r); !at.IsZero() {
		return "Agents run with what you allowed " + onDay(now, at) + "."
	}
	return "Agents run with Bento's defaults."
}

type diffLine struct {
	Mark  byte
	Text  string
	InUse bool
}

func yamlLines(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	order := func(k string) int {
		r, _ := spacesettings.Find(k)
		if i := slices.IndexFunc(spacesettings.Rows, func(x spacesettings.Row) bool { return x.Key == r.Key }); i >= 0 && r.Key != "" {
			return i
		}
		return len(spacesettings.Rows)
	}
	slices.SortStableFunc(keys, func(a, b string) int {
		pa, pb := spacefile.SplitPath(a), spacefile.SplitPath(b)
		if pa[0] != pb[0] {
			return firstOrder(keys, pa[0], order) - firstOrder(keys, pb[0], order)
		}
		if d := order(a) - order(b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	var out, open []string
	for _, k := range keys {
		parts := spacefile.SplitPath(k)
		common := 0
		for common < len(open) && common < len(parts)-1 && open[common] == parts[common] {
			common++
		}
		open = open[:common]
		for i := common; i < len(parts)-1; i++ {
			out = append(out, strings.Repeat("  ", i)+parts[i]+":")
			open = append(open, parts[i])
		}
		out = append(out, strings.Repeat("  ", len(parts)-1)+parts[len(parts)-1]+": "+values[k])
	}
	return out
}

func firstOrder(keys []string, top string, order func(string) int) int {
	best := len(spacesettings.Rows) + 1
	for _, k := range keys {
		if spacefile.SplitPath(k)[0] == top {
			best = min(best, order(k))
		}
	}
	return best
}

func fileDiff(applied map[string]string, cs []core.TeamChange) []diffLine {
	now := map[string]string{}
	for k, v := range applied {
		now[k] = v
	}
	inUse := map[string]string{}
	for _, c := range cs {
		if c.Now == "" {
			delete(now, c.Key)
		} else {
			now[c.Key] = c.Now
		}
		if c.InUse != "" && c.InUse == c.Now {
			inUse[c.Key] = c.Now
		}
	}
	out := lineDiff(yamlLines(applied), yamlLines(now))
	if len(inUse) == 0 {
		return out
	}
	asks := map[string]bool{}
	for _, l := range yamlLines(inUse) {
		if strings.HasSuffix(l, ":") {
			continue
		}
		asks[l] = true
	}
	for i := range out {
		if out[i].Mark == ' ' && asks[out[i].Text] {
			out[i].InUse = true
		}
	}
	return out
}

func lineDiff(a, b []string) []diffLine {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []diffLine
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, diffLine{Mark: ' ', Text: a[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, diffLine{Mark: '-', Text: a[i]})
			i++
		default:
			out = append(out, diffLine{Mark: '+', Text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, diffLine{Mark: '-', Text: a[i]})
	}
	for ; j < m; j++ {
		out = append(out, diffLine{Mark: '+', Text: b[j]})
	}
	return out
}

func diffFoot(sp core.Space, cs []core.TeamChange, lines []diffLine, rec *core.RepoRecord, now time.Time) string {
	marked := 0
	for _, l := range lines {
		if l.InUse {
			marked++
		}
	}
	if marked == 0 {
		return diffSpan(sp, cs, lines, rec, now)
	}
	return diffSpan(sp, cs, lines, rec, now) + " · " + kit.Plural(marked, "marked line asks", "marked lines ask") + ", in use until you answer"
}

func diffSpan(sp core.Space, cs []core.TeamChange, lines []diffLine, rec *core.RepoRecord, now time.Time) string {
	if len(sp.Team.Applied) == 0 {
		n := 0
		for _, l := range lines {
			if l.Mark == '+' {
				n++
			}
		}
		return ".bento/space.yml · " + kit.Plural(n, "line", "lines") + ", all new to you"
	}
	from := "what is in use"
	if at := lastAllowed(rec); !at.IsZero() {
		from = "what you allowed " + onDay(now, at)
	}
	to := "now"
	if cms := commits(cs); len(cms) > 0 {
		to = uiShort(cms[len(cms)-1].Hash)
	}
	return ".bento/space.yml · " + from + " → " + to
}

func commitWords(c core.TeamCommit) string {
	switch {
	case c.Hash != "" && c.By != "":
		return uiShort(c.Hash) + ", " + c.By
	case c.Hash != "":
		return uiShort(c.Hash)
	case c.Subject == "not committed":
		return "not committed"
	}
	return ""
}
