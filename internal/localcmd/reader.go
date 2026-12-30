package localcmd

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"sync"
)

type World struct {
	Current  Place
	Commit   Place
	Spaces   []Space
	Typing   bool
	Programs []Program
	Remotes  []string
}

type Place struct{ Space, Worktree string }

type Space struct {
	Name      string
	Worktrees []string
}

const (
	NewAgent     = "new_agent"
	NewShell     = "new_shell"
	OpenWorktree = "open_worktree"
	NewWorktree  = "new_worktree"
	Commit       = "commit"
	Show         = "show"
	ListAgents   = "list_agents"
	Find         = "find"
	StartWork    = "start_work"
	CreatePR     = "create_pull_request"
	NewIssue     = "new_issue"
	Mute         = "mute"
	Unmute       = "unmute"
	SetBudget    = "set_budget"
	Rename       = "rename"
	ForwardPort  = "forward_port"
	Several      = "several"
	None         = "none"
)

type Call struct {
	Action     string `json:"action"`
	Space      string `json:"space,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Base       string `json:"base,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
	Message    string `json:"message,omitempty"`
	Window     string `json:"window,omitempty"`
	Status     string `json:"status,omitempty"`
	OlderMin   int    `json:"older_than_min,omitempty"`
	Count      bool   `json:"count,omitempty"`
	Program    string `json:"program,omitempty"`
	Model      string `json:"model,omitempty"`
	Effort     string `json:"effort,omitempty"`
	Machine    string `json:"machine,omitempty"`
	Sandbox    string `json:"sandbox,omitempty"`
	Background bool   `json:"background,omitempty"`
	Unread     string `json:"unread,omitempty"`
	Number     int    `json:"number,omitempty"`
	Of         string `json:"of,omitempty"`
	Hash       bool   `json:"hash,omitempty"`
	Title      string `json:"title,omitempty"`
	Draft      bool   `json:"draft,omitempty"`
	Minutes    int    `json:"minutes,omitempty"`
	Until      string `json:"until,omitempty"`
	Percent    int    `json:"percent,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Old        string `json:"old,omitempty"`
	Name       string `json:"name,omitempty"`
	Port       int    `json:"port,omitempty"`
}

const (
	UntilTomorrow     = "tomorrow"
	UntilTurnedBackOn = "turned_back_on"
)

const (
	OfWorktree = "worktree"
	OfTab      = "tab"
	OfAgent    = "agent"
)

const (
	OfPullRequest = "pull_request"
	OfIssue       = "issue"
)

type Result struct {
	Call       Call
	Problem    string
	Parts      []Part
	Mixed      bool
	Spans      []Span
	Candidates []Place
	Whole      *Result
}

type Span struct {
	Start, End int
	Kind       string
}

const (
	SpanSpace    = "space"
	SpanWorktree = "worktree"
	SpanBase     = "base"
	SpanTask     = "task"
	SpanJoin     = "join"
	SpanAge      = "age"
	SpanPick     = "pick"
)

type Reader struct{ t *tagger }

//go:embed weights.q8
var weights []byte

var builtIn = sync.OnceValues(func() (*tagger, error) {
	t, err := load(bytes.NewReader(weights))
	if err != nil {
		return nil, fmt.Errorf("localcmd: the built-in model: %w", err)
	}
	return t, nil
})

func New() (*Reader, error) {
	t, err := builtIn()
	if err != nil {
		return nil, err
	}
	own := *t
	return &Reader{t: &own}, nil
}

func (r *Reader) readPlain(w World, sentence string) Result {
	if len(strings.Fields(sentence)) < 2 {
		return Result{Call: Call{Action: None}}
	}
	if p, span, ok := nameAlone(w, sentence, true); ok {
		return Result{Call: Call{Action: OpenWorktree, Space: p.Space, Worktree: p.Worktree}, Spans: []Span{span}}
	}
	c := r.t.predictPart(w, sentence, 2, false)
	res, problem, candidates := place(w, sentence, c)
	unplaced := c.Space == "" && c.Worktree == "" && problem == "" && !hereRe.MatchString(withoutTask(sentence, c.Prompt))
	switch {
	case unplaced && c.Action == OpenWorktree:
		if p, span, _, ok := nameAtEnd(w, sentence, false); ok {
			return Result{Call: Call{Action: OpenWorktree, Space: p.Space, Worktree: p.Worktree}, Spans: []Span{span}}
		}
	case unplaced && (c.Action == NewAgent || c.Action == NewShell):
		if p, span, cut, ok := nameAtEnd(w, sentence, true); ok {
			res.Space, res.Worktree = p.Space, p.Worktree
			tail := strings.TrimRight(strings.TrimSpace(sentence[cut:]), ".!?")
			res.Prompt = strings.TrimSpace(strings.TrimSuffix(strings.TrimRight(res.Prompt, ".!?"), tail))
			out := Result{Call: res, Spans: r.t.spans(w, sentence[:cut])}
			out.Spans = append(out.Spans, span)
			return out
		}
	}
	if len(candidates) > 0 && res.Prompt != "" && !saysTask(sentence) {
		task := strings.Fields(res.Prompt)
		for n := 1; n <= min(3, len(task)); n++ {
			p, _, whole := worktreesNamed(w, c.Worktree+" "+strings.Join(task[:n], " "), "", false, saidWord)
			if p != (Place{}) && whole {
				res.Space, res.Worktree, res.Prompt = p.Space, p.Worktree, strings.Join(task[n:], " ")
				problem, candidates = "", nil
				break
			}
		}
	}
	out := Result{Call: res, Problem: problem, Candidates: candidates}
	switch res.Action {
	case Several:
		out.Parts = r.t.several(w, sentence)
	case None:
		if p, span, ok := nameAlone(w, sentence, false); ok {
			return Result{Call: Call{Action: OpenWorktree, Space: p.Space, Worktree: p.Worktree}, Spans: []Span{span}}
		}
		trimmed := strings.TrimSpace(sentence)
		off := len(sentence) - len(strings.TrimLeft(sentence, " \t\n"))
		joins := joinRe.FindAllStringIndex(trimmed, -1)
		if len(joins) == 0 {
			return out
		}
		var parts []Part
		var spans []Span
		at := 0
		part := func(from, to int) {
			q := strings.TrimSpace(trimmed[from:to])
			if q == "" {
				return
			}
			c, problem := resolve(w, q, r.t.predictPart(w, q, 1, true))
			parts = append(parts, Part{Q: q, Call: c, Problem: problem})
			out.Mixed = out.Mixed || c.Action != None
			if c.Action == None {
				return
			}
			lead := from + len(trimmed[from:to]) - len(strings.TrimLeft(trimmed[from:to], " \t\n"))
			for _, sp := range r.t.spans(w, q) {
				spans = append(spans, Span{Start: off + lead + sp.Start, End: off + lead + sp.End, Kind: sp.Kind})
			}
		}
		for _, j := range joins {
			part(at, j[0])
			word := strings.TrimSpace(trimmed[j[0]:j[1]])
			start := j[0] + strings.Index(trimmed[j[0]:j[1]], word)
			spans = append(spans, Span{Start: off + start, End: off + start + len(word), Kind: SpanJoin})
			at = j[1]
		}
		part(at, len(trimmed))
		if out.Mixed {
			out.Parts, out.Spans = parts, spans
		}
		return out
	}
	out.Spans = r.t.spans(w, sentence)
	out.Call.Count = res.Action == ListAgents && countRe.MatchString(sentence)
	return out
}

var countRe = regexp.MustCompile(`(?i)^\s*(?:how many|count|ile)\b`)

func nameAlone(w World, sentence string, whole bool) (Place, Span, bool) {
	trimmed := strings.TrimSpace(sentence)
	at := wordRe.FindAllStringIndex(trimmed, -1)
	for len(at) > 1 && nameNouns[strings.ToLower(trimmed[at[0][0]:at[0][1]])] {
		at = at[1:]
	}
	for len(at) > 1 && nameNouns[strings.ToLower(trimmed[at[len(at)-1][0]:at[len(at)-1][1]])] {
		at = at[:len(at)-1]
	}
	if len(at) == 0 {
		return Place{}, Span{}, false
	}
	off := len(sentence) - len(strings.TrimLeft(sentence, " \t\n"))
	span := Span{Start: off + at[0][0], End: off + at[len(at)-1][1], Kind: SpanWorktree}
	typed := trimmed[at[0][0]:at[len(at)-1][1]]
	least, unfinished := saidTypo, w.Typing
	if whole {
		least, unfinished = saidWord, false
	}
	p, _, all := worktreesNamed(w, typed, "", unfinished, least)
	sp, _, spaceWhole := spacesSaid(w, typed, unfinished)
	if whole && !all {
		p = Place{}
	}
	switch {
	case sp != "" && spaceWhole && !all:
		span.Kind = SpanSpace
		for _, s := range w.Spaces {
			if s.Name == sp {
				wt := s.Worktrees[0]
				if sp == w.Current.Space {
					wt = w.Current.Worktree
				}
				return Place{Space: sp, Worktree: wt}, span, true
			}
		}
	case p != (Place{}):
		return p, span, true
	}
	return Place{}, Span{}, false
}

var leadsToPlace = map[string]bool{"in": true, "on": true, "at": true, "inside": true, "within": true, "for": true, "w": true, "we": true, "na": true, "dla": true, "do": true}

func nameAtEnd(w World, sentence string, after bool) (p Place, span Span, cut int, ok bool) {
	lead := len(sentence) - len(strings.TrimLeft(sentence, " \t\n"))
	trimmed := strings.TrimSpace(sentence)
	at := wordRe.FindAllStringIndex(trimmed, -1)
	for len(at) > 0 && strings.Trim(trimmed[at[len(at)-1][0]:at[len(at)-1][1]], ".!?") == "" {
		at = at[:len(at)-1]
	}
	for i := 1; i < len(at); i++ {
		if after && !leadsToPlace[strings.ToLower(trimmed[at[i-1][0]:at[i-1][1]])] {
			continue
		}
		typed := strings.TrimRight(trimmed[at[i][0]:at[len(at)-1][1]], ".!?")
		found, _, whole := worktreesNamed(w, typed, "", false, saidWord)
		sp, _, spaceWhole := spacesSaid(w, typed, false)
		span = Span{Start: lead + at[i][0], End: lead + at[i][0] + len(typed), Kind: SpanWorktree}
		cut = lead + at[i][0]
		if after {
			cut = lead + at[i-1][0]
		}
		switch {
		case sp != "" && spaceWhole && !whole:
			span.Kind = SpanSpace
			for _, s := range w.Spaces {
				if s.Name == sp {
					wt := s.Worktrees[0]
					if sp == w.Current.Space {
						wt = w.Current.Worktree
					}
					return Place{Space: sp, Worktree: wt}, span, cut, true
				}
			}
		case found != (Place{}) && (whole || !after):
			return found, span, cut, true
		}
	}
	return Place{}, Span{}, 0, false
}

var joinRe = regexp.MustCompile(`(?i)\s*[,;]\s*|\s+(?:and then|and|then|oraz|a potem|potem|i)\s+`)

func load(src io.Reader) (*tagger, error) {
	r := bufio.NewReader(src)
	line, err := r.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var head struct {
		Buckets, Dim, Hid int
		Intents, Tags     []string
		Verdicts          []string
		VerdictShared     bool    `json:"verdict_shared"`
		VerdictOwnBuckets int     `json:"verdict_own_buckets"`
		VerdictOwnDim     int     `json:"verdict_own_dim"`
		VerdictHid        int     `json:"verdict_hid"`
		Sure              float32 `json:"sure"`
		SureRed           float32 `json:"sure_red"`
	}
	if err := json.Unmarshal(line, &head); err != nil {
		return nil, err
	}
	t := &tagger{buckets: head.Buckets, dim: head.Dim, hid: head.Hid, intents: head.Intents, tags: head.Tags,
		verdicts: head.Verdicts, sure: head.Sure, sureRed: head.SureRed}
	floats := func(n int) []float32 {
		raw := make([]byte, 4*n)
		if _, e := io.ReadFull(r, raw); e != nil && err == nil {
			err = e
		}
		out := make([]float32, n)
		for i := range out {
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
		}
		return out
	}
	table := func(rows, dim int) []float32 {
		scale := floats(rows)
		raw := make([]byte, rows*dim)
		if _, e := io.ReadFull(r, raw); e != nil && err == nil {
			err = e
		}
		out := make([]float32, len(raw))
		for i, b := range raw {
			out[i] = float32(int8(b)) * scale[i/dim]
		}
		return out
	}
	t.emb = table(t.buckets, t.dim)
	in := t.dim + 2
	layer := func() gru {
		return gru{in: in, hid: t.hid, wih: floats(3 * t.hid * in), whh: floats(3 * t.hid * t.hid), bih: floats(3 * t.hid), bhh: floats(3 * t.hid)}
	}
	t.fwd, t.bwd = layer(), layer()
	t.tagW, t.tagB = floats(len(t.tags)*2*t.hid), floats(len(t.tags))
	t.intentW, t.intentB = floats(len(t.intents)*4*t.hid), floats(len(t.intents))
	if len(t.verdicts) > 0 {
		t.vshared, t.vownB, t.vownD, t.vhid = head.VerdictShared, head.VerdictOwnBuckets, head.VerdictOwnDim, head.VerdictHid
		t.vown = table(t.vownB, t.vownD)
		in = t.vownD
		if t.vshared {
			in += t.dim
		}
		vlayer := func() gru {
			return gru{in: in, hid: t.vhid, wih: floats(3 * t.vhid * in), whh: floats(3 * t.vhid * t.vhid), bih: floats(3 * t.vhid), bhh: floats(3 * t.vhid)}
		}
		t.vfwd, t.vbwd = vlayer(), vlayer()
		t.verdictW, t.verdictB = floats(len(t.verdicts)*4*t.vhid), floats(len(t.verdicts))
	}
	if err != nil {
		return nil, err
	}
	if _, e := r.ReadByte(); e != io.EOF {
		return nil, fmt.Errorf("bytes left over after the weights")
	}
	return t, nil
}
