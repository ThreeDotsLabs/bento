package core

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

const AtOnceNoticeKind = "settings-at-once"

const AtOnceFor = ProposalUndoFor

type AtOnceRun struct {
	Changes  []ID
	Blocks   map[ID]string
	TookBack []TookBack
	Last     time.Time
}

type TookBack struct {
	Line    string
	Why     string
	Space   ID
	Holds   string
	Restore Command
}

type NoteChangesAtOnce struct {
	IDs    []ID
	Blocks map[ID]string
}

type UndoSettingsChanges struct {
	IDs     []ID
	Restore []Command
	AtOnce  bool
}

type AtOnceRecord struct {
	What   string `json:"what"`
	Many   bool   `json:"many,omitempty"`
	Space  ID     `json:"space,omitempty"`
	Change ID     `json:"change,omitempty"`
	Undone bool   `json:"undone,omitempty"`
}

func (r AtOnceRecord) Words() (what, line string) {
	if r.Undone {
		if r.Many {
			return r.What + ", undone.", "Restored to previous values; both changes are in History."
		}
		return r.What + ", undone.", "Restored to previous value; both changes are in History."
	}
	if r.Many {
		return r.What + ", at once.", "Undo expired; changes are recorded in History."
	}
	return r.What + ", at once.", "Undo expired; change is recorded in History."
}

func (r AtOnceRecord) History() OpenSettingsHistory {
	return OpenSettingsHistory{Space: r.Space, Change: r.Change}
}

type OpenSettingsHistory struct {
	Space  ID
	Change ID
}

func (NoteChangesAtOnce) isCommand()   {}
func (UndoSettingsChanges) isCommand() {}
func (OpenSettingsHistory) isCommand() {}

func (a *applier) applyAtOnce(cmd Command) error {
	switch c := cmd.(type) {
	case NoteChangesAtOnce:
		return a.noteAtOnce(c)
	case UndoSettingsChanges:
		for _, id := range c.IDs {
			ch, ok := a.s.SettingsChangeByID(id)
			if !ok {
				return ValidationError{"that change is no longer in History"}
			}
			if why := ch.UndoWhy(); why != "" {
				return ValidationError{"Can't undo " + ch.Label + ": " + why}
			}
		}
		for _, id := range c.IDs {
			if err := a.applySettingsHistory(UndoSettingsChange{ID: id}); err != nil {
				return err
			}
		}
		for _, r := range c.Restore {
			if err := a.apply(r); err != nil {
				return err
			}
		}
		if rec := a.s.Concierge.AtOnce; c.AtOnce && rec != nil {
			undone := *rec
			undone.Undone = true
			a.s.Concierge.AtOnce = &undone
		}
		return nil
	case OpenSettingsHistory:
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) noteAtOnce(c NoteChangesAtOnce) error {
	var ids []ID
	for _, id := range c.IDs {
		if _, ok := a.s.SettingsChangeByID(id); ok {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return a.joinAtOnce(func(run *AtOnceRun) {
		run.Changes = append(run.Changes, ids...)
		maps.Copy(run.Blocks, c.Blocks)
	})
}

func (a *applier) noteTakeBack(t TookBack) error {
	return a.joinAtOnce(func(run *AtOnceRun) { run.TookBack = append(run.TookBack, t) })
}

func (a *applier) joinAtOnce(add func(run *AtOnceRun)) error {
	i := slices.IndexFunc(a.s.Notices, func(n Notice) bool {
		return n.Kind == AtOnceNoticeKind && n.AtOnce != nil && (n.Held || !a.now.After(n.Until))
	})
	run := &AtOnceRun{Blocks: map[ID]string{}}
	if i >= 0 {
		was := a.s.Notices[i].AtOnce
		run.Changes = slices.Clone(was.Changes)
		run.TookBack = slices.Clone(was.TookBack)
		maps.Copy(run.Blocks, was.Blocks)
	}
	add(run)
	run.Last = a.now
	n, rec := a.s.atOnceNotice(run)
	n.Until = a.now.Add(AtOnceFor)
	a.s.Concierge.AtOnce = &rec
	if i < 0 {
		return a.apply(AddNotice{Notice: n})
	}
	n.ID, n.Held = a.s.Notices[i].ID, a.s.Notices[i].Held
	a.s.Notices[i] = n
	a.emit(NoticesChanged{})
	return nil
}

type atOnceRow struct {
	first, last SettingsChange
}

func (s *State) atOnceNotice(run *AtOnceRun) (Notice, AtOnceRecord) {
	var rows []*atOnceRow
	byRow := map[[3]string]*atOnceRow{}
	for _, id := range run.Changes {
		ch, ok := s.SettingsChangeByID(id)
		if !ok {
			continue
		}
		if r, ok := byRow[ch.row()]; ok {
			r.last = ch
			continue
		}
		r := &atOnceRow{first: ch, last: ch}
		byRow[ch.row()] = r
		rows = append(rows, r)
	}
	n := Notice{Kind: AtOnceNoticeKind, Info: true, AtOnce: run}
	var lines, blocks []string
	var undo []ID
	space, oneSpace, first := ID(""), true, true
	at := func(sp ID) {
		if first {
			space, first = sp, false
		} else if sp != space {
			oneSpace = false
		}
	}
	for _, r := range rows {
		lines = append(lines, r.first.Where()+": "+r.first.BeforeWords()+" → "+r.last.AfterWords())
		if b := run.Blocks[r.last.ID]; b != "" && !slices.Contains(blocks, b) {
			blocks = append(blocks, b)
		}
		undo = append(undo, r.first.ID)
		at(r.first.SpaceID)
	}
	var restore []Command
	for _, t := range run.TookBack {
		lines = append(lines, t.words())
		restore = append(restore, t.Restore)
		at(t.Space)
	}
	var rec AtOnceRecord
	switch {
	case len(lines) == 0:
	case len(rows) == 1 && len(run.TookBack) == 0:
		n.Title = "The Concierge changed " + lines[0]
		rec.What = lines[0]
		said := []string{landedWords(rows[0].last) + " Applied automatically because it doesn't loosen permissions."}
		blocks = append(said, blocks...)
	case len(rows) == 0 && len(run.TookBack) == 1:
		t := run.TookBack[0]
		n.Title = "The Concierge took back: " + t.sentence()
		rec.What = "Took back: " + t.sentence()
		blocks = []string{t.Holds}
		if why := strings.TrimSpace(t.Why); why != "" {
			blocks = []string{"“" + why + "”", t.Holds}
		}
	default:
		var did []string
		if len(rows) > 0 {
			did = append(did, "changed "+count(len(rows), "setting", "settings"))
		}
		if len(run.TookBack) > 0 {
			did = append(did, "took back "+count(len(run.TookBack), "grant", "grants"))
		}
		n.Title = "The Concierge " + strings.Join(did, " and ")
		rec.What, rec.Many = upperFirst(strings.Join(did, " and ")), true
		shown := lines
		if more := len(lines) - AtOnceLines; more > 0 {
			shown = append(slices.Clone(lines[:AtOnceLines]), fmt.Sprintf("and %d more in History", more))
		}
		if len(run.TookBack) > 0 {
			blocks = append(blocks, "Revoked grants apply from the next call; any call already running finishes.")
		}
		blocks = append(shown, blocks...)
	}
	n.Body = strings.Join(blocks, "\n")
	if !oneSpace {
		space = ""
	}
	last := ID("")
	if len(run.Changes) > 0 {
		last = run.Changes[len(run.Changes)-1]
	}
	n.Actions = []NoticeAction{
		{Label: "Undo", Cmd: UndoSettingsChanges{IDs: undo, Restore: restore, AtOnce: true}},
		{Label: "Show in History", Cmd: OpenSettingsHistory{Space: space, Change: last}, Plain: true, InDots: true},
	}
	rec.Space, rec.Change = space, last
	return n, rec
}

func landedWords(c SettingsChange) string {
	if c.ThisMac() {
		return "On this Mac."
	}
	switch c.Side {
	case SideYou:
		return "In " + c.SpaceName + ", for you."
	case SideTeam:
		return "In " + c.SpaceName + ", for the team."
	case SideMac:
		return "In " + c.SpaceName + ", on this Mac."
	}
	return "In " + c.SpaceName + "."
}

func (t TookBack) sentence() string {
	for _, start := range []string{"The ", "Agents "} {
		if strings.HasPrefix(t.Line, start) {
			return strings.ToLower(start[:1]) + t.Line[1:]
		}
	}
	return t.Line
}

func (t TookBack) words() string {
	w := t.sentence()
	if why := strings.TrimSpace(t.Why); why != "" {
		w += " · “" + why + "”"
	}
	return w
}

const AtOnceLines = 4

func (c SettingsChange) Where() string {
	if c.ThisMac() {
		return c.Label
	}
	return c.SpaceName + " › " + c.Label
}

func (c SettingsChange) BeforeWords() string { return c.valueWords(c.BeforeLabel, c.Before) }
func (c SettingsChange) AfterWords() string  { return c.valueWords(c.AfterLabel, c.After) }

func (c SettingsChange) valueWords(label, value string) string {
	switch {
	case strings.TrimSpace(label) != "":
		return label
	case strings.TrimSpace(value) != "":
		return value
	case c.ThisMac():
		return "default"
	}
	return "not set"
}
