package core

import (
	"slices"
	"strings"
	"time"
)

func (a *applier) proposalCard(caller ID) *ApprovalCard {
	for i := len(a.s.Approvals) - 1; i >= 0; i-- {
		if cd := &a.s.Approvals[i]; cd.Caller == caller && cd.takesStages() {
			return cd
		}
	}
	return nil
}

func (s *State) OpenProposalOf(caller ID) (ApprovalCard, bool) {
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if c := &s.Approvals[i]; c.Caller == caller && c.takesStages() {
			return *c, true
		}
	}
	return ApprovalCard{}, false
}

func (c *ApprovalCard) takesStages() bool {
	return !c.Apart() && (c.Open() || c.State == CardRevising)
}

func wholeStage(c StageApproval) bool {
	return c.Caller == CallerStart || IsShipCaller(c.Caller)
}

func (a *applier) beginRevision(card *ApprovalCard, at time.Time) {
	card.RevisingSince, card.Next = at, nil
	card.AfterUser = ""
	switch {
	case card.State == CardRevising:
		card.AfterUser = AfterRevise
		for i := range card.Items {
			card.Items[i].Suggestion = ""
		}
		card.State, card.Decided, card.Until = CardPending, time.Time{}, time.Time{}
	case !card.UserWrote.IsZero():
		card.AfterUser = AfterMessage
	}
	card.InterruptedByUser = false
}

func (a *applier) abandonRevision(card *ApprovalCard) {
	card.RevisingSince, card.Next = time.Time{}, nil
}

func checkRefs(card *ApprovalCard, items []ApprovalItem) error {
	for _, it := range items {
		if it.Replaces == "" {
			continue
		}
		named := func(o ApprovalItem) bool { return o.CallerRef() == it.Replaces }
		j := slices.IndexFunc(card.Next, named)
		o := ApprovalItem{}
		if j >= 0 {
			o = card.Next[j]
		} else if j = slices.IndexFunc(card.Items, named); j >= 0 {
			o = card.Items[j]
		} else {
			return ValidationError{it.Replaces + " is not a row of your card: get_card lists its rows and their refs"}
		}
		if o.Kind != it.Kind && !(postKind(o.Kind) && postKind(it.Kind)) {
			return ValidationError{it.Replaces + " is a row to " + o.Kind.Label() + ", not to " + it.Kind.Label() + ": a ref names a row of the same kind"}
		}
	}
	return nil
}

func postKind(k ApprovalKind) bool { return k == KindReply || k == KindComment || k == KindReview }

func (a *applier) joinRows(card *ApprovalCard, items []ApprovalItem) {
	for _, raw := range items {
		if raw.Replaces != "" {
			if j := slices.IndexFunc(card.Items, func(o ApprovalItem) bool { return o.CallerRef() == raw.Replaces }); j >= 0 {
				card.Items[j] = carry(card.Items[j], raw, true)
				a.sideKept(card, card.Items[j])
				continue
			}
		}
		if raw.Ref != "" {
			if j := slices.IndexFunc(card.Items, func(o ApprovalItem) bool { return o.ByUser && o.Ref == raw.Ref }); j >= 0 {
				card.Items[j] = carry(card.Items[j], raw, true)
				continue
			}
		}
		card.Items = append(card.Items, a.newItem(card, raw))
	}
}

func (a *applier) stageNext(card *ApprovalCard, items []ApprovalItem) {
	old := card.Items
	for _, raw := range items {
		raw.Result, raw.Error, raw.Note, raw.Out = ResultPending, "", "", nil
		if raw.Replaces != "" {
			if k := slices.IndexFunc(card.Next, func(n ApprovalItem) bool { return n.CallerRef() == raw.Replaces }); k >= 0 {
				raw.ID, raw.Replaces = card.Next[k].ID, ""
				card.Next[k] = raw
				continue
			}
			if j := slices.IndexFunc(old, func(o ApprovalItem) bool { return o.CallerRef() == raw.Replaces }); j >= 0 {
				raw.ID, raw.Replaces = old[j].ID, ""
				card.Next = append(card.Next, raw)
				continue
			}
		}
		used := make([]bool, len(old))
		for j, o := range old {
			used[j] = slices.ContainsFunc(card.Next, func(n ApprovalItem) bool { return n.ID == o.ID })
		}
		if j := matchRow(old, used, raw, card.Next); j >= 0 {
			raw.ID = old[j].ID
			card.Next = append(card.Next, raw)
			continue
		}
		card.Next = append(card.Next, a.newItem(card, raw))
	}
}

type landing struct {
	it     ApprovalItem
	staged bool
}

type landingOf struct {
	rows    []string
	summary string
	asked   bool
	bump    bool
	whole   bool
}

func (a *applier) closeRevision(card *ApprovalCard, l landingOf) error {
	old := card.Items
	var picked []landing
	switch {
	case l.whole:
		for _, n := range card.Next {
			picked = append(picked, landing{it: n, staged: true})
		}
	case l.rows != nil:
		var err error
		if picked, err = pickRows(card, l.rows); err != nil {
			return err
		}
		if err := needsInOrder(picked, old, card.Next); err != nil {
			return err
		}
	default:
		picked = defaultRows(card)
	}
	picked = carryNewBranch(card, picked)
	bump := l.bump
	byID := map[ID]int{}
	for j, o := range old {
		byID[o.ID] = j
	}
	keepSuggestion := card.AfterUser != AfterRevise
	merged := make([]ApprovalItem, 0, len(picked))
	var changed []string
	var oldPlaces []int
	for _, p := range picked {
		j, wasOn := byID[p.it.ID]
		if wasOn {
			oldPlaces = append(oldPlaces, j)
		}
		switch {
		case !p.staged:
			o := old[j]
			o.Was = nil
			merged = append(merged, o)
		case wasOn:
			o := old[j]
			it := carry(o, p.it, keepSuggestion)
			was := callerVersion(o)
			if bump && rowChanged(was, p.it) {
				changed = append(changed, "changed "+it.Title)
				it.Was = proposalText(was)
			}
			merged = append(merged, it)
		default:
			merged = append(merged, p.it)
			if bump {
				changed = append(changed, "added "+p.it.Title)
			}
		}
	}
	if bump {
		moved := movedRows(oldPlaces)
		k := 0
		var withMoves []string
		for _, it := range merged {
			if _, wasOn := byID[it.ID]; !wasOn {
				continue
			}
			if moved[k] {
				withMoves = append(withMoves, "moved "+it.Title)
			}
			k++
		}
		changed = append(changed, withMoves...)
	}
	for _, o := range old {
		if o.ByUser && !slices.ContainsFunc(merged, func(m ApprovalItem) bool { return m.ID == o.ID }) {
			o.Was = nil
			merged = slices.Insert(merged, userRowAt(merged), o)
		}
	}
	kept := map[ID]bool{}
	for _, it := range merged {
		kept[it.ID] = true
	}
	landed := card.Proposal
	if bump {
		landed++
	}
	for j, o := range old {
		if kept[o.ID] {
			continue
		}
		if bump {
			changed = append(changed, "dropped "+o.Title)
		}
		if o.Touched() {
			card.Dropped = slices.DeleteFunc(card.Dropped, func(d DroppedRow) bool { return d.Item.ID == o.ID })
			card.Dropped = append(card.Dropped, DroppedRow{Item: o, At: j, Proposal: landed})
		}
	}
	card.Dropped = slices.DeleteFunc(card.Dropped, func(d DroppedRow) bool { return kept[d.Item.ID] })
	if len(card.Dropped) == 0 {
		card.Dropped = nil
	}
	a.dropCardOutbox(card)
	card.Items = pullBeforePush(merged)
	if bump {
		card.Changed = changed
		card.Proposal++
	}
	card.State, card.Decided, card.Until, card.Delivered = CardPending, time.Time{}, time.Time{}, false
	card.Note, card.Threads = "", nil
	card.Waiting, card.WaitingSince, card.Away = l.asked, time.Time{}, false
	card.Edited = slices.ContainsFunc(merged, ApprovalItem.Edited)
	card.CallerSaid = strings.TrimSpace(l.summary)
	if !card.UserWrote.IsZero() && card.AfterUser == "" {
		card.AfterUser = AfterMessage
	}
	if card.UserWrote.Equal(card.WroteTold) {
		card.UserWrote, card.WroteTold = time.Time{}, time.Time{}
	}
	card.RevisingSince, card.Next, card.InterruptedByUser = time.Time{}, nil, false
	for _, it := range card.Items {
		a.sideKept(card, it)
	}
	return nil
}

func pickRows(card *ApprovalCard, rows []string) ([]landing, error) {
	if len(rows) == 0 {
		return nil, ValidationError{"rows names no row: to take the card back, call withdraw_card"}
	}
	var out []landing
	seen := map[string]bool{}
	for _, ref := range rows {
		ref = strings.TrimSpace(ref)
		if seen[ref] {
			return nil, ValidationError{"rows names " + ref + " twice: a row runs once"}
		}
		seen[ref] = true
		if k := slices.IndexFunc(card.Next, func(n ApprovalItem) bool { return n.CallerRef() == ref }); k >= 0 {
			out = append(out, landing{it: card.Next[k], staged: true})
			continue
		}
		if j := slices.IndexFunc(card.Items, func(o ApprovalItem) bool { return o.CallerRef() == ref }); j >= 0 {
			out = append(out, landing{it: card.Items[j]})
			continue
		}
		return nil, ValidationError{"rows names " + ref + ", which is not a row of your card: get_card lists its rows and their refs"}
	}
	return out, nil
}

func defaultRows(card *ApprovalCard) []landing {
	staged := map[ID]int{}
	for k, n := range card.Next {
		staged[n.ID] = k
	}
	var out []landing
	for _, o := range card.Items {
		if k, ok := staged[o.ID]; ok {
			out = append(out, landing{it: card.Next[k], staged: true})
		}
	}
	for _, n := range card.Next {
		if !slices.ContainsFunc(card.Items, func(o ApprovalItem) bool { return o.ID == n.ID }) {
			out = append(out, landing{it: n, staged: true})
		}
	}
	for changed := true; changed; {
		changed = false
		for _, p := range out {
			for _, need := range p.it.Needs {
				if need.Met || slices.ContainsFunc(out, func(q landing) bool { return q.it.RefOf() == need.Ref }) {
					continue
				}
				if j := slices.IndexFunc(card.Items, func(o ApprovalItem) bool { return o.RefOf() == need.Ref }); j >= 0 {
					out = append(out, landing{it: card.Items[j]})
					changed = true
				}
			}
		}
	}
	return orderByNeeds(out)
}

func orderByNeeds(rows []landing) []landing {
	at := map[string]int{}
	for i, p := range rows {
		at[p.it.RefOf()] = i
	}
	placed := make([]bool, len(rows))
	out := make([]landing, 0, len(rows))
	for len(out) < len(rows) {
		next := -1
		for i, p := range rows {
			if placed[i] {
				continue
			}
			ready := true
			for _, need := range p.it.Needs {
				if j, ok := at[need.Ref]; ok && !need.Met && j != i && !placed[j] {
					ready = false
					break
				}
			}
			if ready {
				next = i
				break
			}
		}
		if next < 0 {
			for i, p := range rows {
				if !placed[i] {
					out = append(out, p)
				}
			}
			break
		}
		placed[next] = true
		out = append(out, rows[next])
	}
	return out
}

func needsInOrder(rows []landing, old, next []ApprovalItem) error {
	named := func(ref string) (ApprovalItem, bool) {
		for _, list := range [][]ApprovalItem{next, old} {
			if j := slices.IndexFunc(list, func(o ApprovalItem) bool { return o.RefOf() == ref }); j >= 0 {
				return list[j], true
			}
		}
		return ApprovalItem{}, false
	}
	for i, p := range rows {
		for _, need := range p.it.Needs {
			want, ok := named(need.Ref)
			if !ok {
				continue
			}
			j := slices.IndexFunc(rows, func(q landing) bool { return q.it.RefOf() == need.Ref })
			if need.Met && j < 0 {
				continue
			}
			why := ""
			if need.Why != "" {
				why = " (" + need.Why + ")"
			}
			switch {
			case j < 0:
				return ValidationError{p.it.CallerRef() + " " + p.it.Title + " needs " + want.CallerRef() + " " + want.Title + why + ": name " + want.CallerRef() + " above it in rows"}
			case j > i:
				return ValidationError{p.it.CallerRef() + " " + p.it.Title + " needs " + want.CallerRef() + " " + want.Title + why + ", which would run after it: put " + want.CallerRef() + " above " + p.it.CallerRef()}
			}
		}
	}
	return nil
}

func movedRows(places []int) []bool {
	n := len(places)
	moved := make([]bool, n)
	if n < 2 {
		return moved
	}
	length, prev := make([]int, n), make([]int, n)
	best := 0
	for i := range places {
		length[i], prev[i] = 1, -1
		for j := 0; j < i; j++ {
			if places[j] < places[i] && length[j]+1 > length[i] {
				length[i], prev[i] = length[j]+1, j
			}
		}
		if length[i] > length[best] {
			best = i
		}
	}
	inRun := make([]bool, n)
	for i := best; i >= 0; i = prev[i] {
		inRun[i] = true
	}
	for i := range moved {
		moved[i] = !inRun[i]
	}
	return moved
}

func carry(o, raw ApprovalItem, keepSuggestion bool) ApprovalItem {
	if o.ByUser {
		o.Proposed = map[string]string{ChangeParamValue: o.Param(ChangeParamOld)}
	}
	it := raw
	it.ID, it.Off, it.OffWhy, it.Alone, it.Replaces = o.ID, o.Off, o.OffWhy, o.Alone, ""
	if raw.TickWhy != "" && o.TickWhy == "" {
		it.Off, it.OffWhy = true, raw.TickWhy
	}
	it.Cannot, it.CannotNow, it.CannotShort, it.Way = o.Cannot, raw.CannotNow, raw.CannotShort, raw.Way
	setCannot(&it, raw.Cannot)
	it.Result, it.Error, it.Note, it.Out, it.Suggestion = ResultPending, "", "", nil, ""
	if keepSuggestion {
		it.Suggestion = o.Suggestion
	}
	it.Proposed, it.Newer = nil, nil
	it.Seen = o.Seen
	it.Params = cloneParams(raw.Params)
	if it.Kind == KindFolderRead {
		return it
	}
	for key, before := range o.Proposed {
		mine := o.Params[key]
		theirs := it.Params[key]
		if theirs == mine {
			continue
		}
		if it.Params == nil {
			it.Params = map[string]string{}
		}
		if it.Proposed == nil {
			it.Proposed = map[string]string{}
		}
		it.Params[key], it.Proposed[key] = mine, theirs
		if key == ChangeParamValue && it.Kind == KindChangeSetting {
			for _, k := range judgedParams {
				if v, ok := o.Params[k]; ok {
					it.Params[k] = v
				} else {
					delete(it.Params, k)
				}
			}
		}
		newer, had := o.Newer[key]
		switch {
		case theirs != before:
			newer, had = theirs, true
		case had:
			newer = theirs
		}
		if had && newer != mine {
			if it.Newer == nil {
				it.Newer = map[string]string{}
			}
			it.Newer[key] = newer
		}
	}
	return it
}

func callerVersion(o ApprovalItem) ApprovalItem {
	was := o
	was.Params = cloneParams(o.Params)
	for k, v := range o.Proposed {
		if was.Params == nil {
			was.Params = map[string]string{}
		}
		was.Params[k] = v
	}
	return was
}

var judgedParams = []string{ChangeParamValueLabel, ChangeParamDirection, ChangeParamEffect, ChangeParamAfter, ChangeParamYours}

func (a *applier) sideKept(card *ApprovalCard, it ApprovalItem) {
	if _, ok := it.Proposed[ChangeParamSide]; ok && it.Kind == KindChangeSetting {
		a.emit(ApprovalItemEdited{card.ID, it.ID})
	}
}

func sameRows(card *ApprovalCard, rows []string) bool {
	items := make([]ApprovalItem, 0, len(card.Items))
	for _, it := range card.Items {
		if it.ByUser && !slices.ContainsFunc(rows, func(r string) bool { return strings.TrimSpace(r) == it.CallerRef() }) {
			continue
		}
		items = append(items, it)
	}
	if len(rows) != len(items) {
		return false
	}
	for i, it := range items {
		if strings.TrimSpace(rows[i]) != it.CallerRef() {
			return false
		}
	}
	return true
}

func userRowAt(items []ApprovalItem) int {
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].Kind == KindChangeSetting {
			return i + 1
		}
	}
	if i := slices.IndexFunc(items, ApprovalItem.TeamCommit); i >= 0 {
		return i
	}
	return len(items)
}

func (a *applier) addSettingToProposal(c AddSettingToProposal) error {
	card := a.s.card(c.CardID)
	switch {
	case card == nil:
		return NotFoundError{"approval card", c.CardID}
	case !card.Open():
		return ValidationError{"the card was already decided"}
	case !card.Configures():
		return ValidationError{"only a proposal of settings takes a setting of the user's"}
	}
	ch := c.Change
	if ch.Key == "" {
		return ValidationError{"a setting needs its key"}
	}
	ref := SettingChangeRef(ch.SpaceID, ch.Side, ch.Key)
	if slices.ContainsFunc(card.Items, func(o ApprovalItem) bool { return o.Ref == ref }) {
		return ValidationError{cmpOr(ch.Label, ch.Key) + " is a row of the proposal already: change it there"}
	}
	ch.Why = ""
	it := ApprovalItem{Kind: KindChangeSetting, Ref: ref, Params: ch.Params(), Editable: []string{ChangeParamValue}, ByUser: true,
		Title: cmpOr(ch.Label, ch.Key) + ": " + cmpOr(ch.OldLabel, cmpOr(ch.Old, "not set")) + " → " + cmpOr(ch.ValueLabel, cmpOr(ch.Value, "not set"))}
	it = a.newItem(card, it)
	card.Items = slices.Insert(card.Items, userRowAt(card.Items), it)
	card.Edited = true
	a.emit(ApprovalsChanged{card.ID})
	a.emit(ApprovalItemEdited{card.ID, it.ID})
	return nil
}

func refsOf(items []ApprovalItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.CallerRef()
	}
	return out
}

func (a *applier) awaitApproval(c AwaitApproval) error {
	card := a.proposalCard(c.Caller)
	if card == nil {
		return NotFoundError{"approval card of", c.Caller}
	}
	stepNeeds(card.Items, card.Next)
	stepNeeds(card.Next, card.Items)
	rows := c.Rows
	if card.Revising() || card.State == CardRevising || rows != nil && !sameRows(card, rows) {
		began := !card.Revising()
		bump := card.Waiting || card.State == CardRevising || !began
		if began {
			a.beginRevision(card, c.At)
		}
		if rows == nil && len(card.Next) == 0 {
			rows = refsOf(card.Items)
		}
		if err := a.closeRevision(card, landingOf{rows: rows, summary: c.Summary, asked: true, bump: bump}); err != nil {
			if began {
				a.abandonRevision(card)
			}
			return err
		}
	} else {
		if err := needsInOrder(asLanded(card.Items), card.Items, nil); err != nil {
			return err
		}
		if s := strings.TrimSpace(c.Summary); s != "" {
			card.CallerSaid = s
		}
	}
	card.Waiting, card.Away, card.InterruptedByUser = true, false, false
	card.SeenOnDisk, card.ChangedAfter = nil, nil
	if card.WaitingSince.IsZero() || !card.UserWrote.IsZero() {
		card.WaitingSince = c.At
	}
	if !card.UserWrote.IsZero() && card.UserWrote.Equal(card.WroteTold) {
		card.UserWrote, card.WroteTold = time.Time{}, time.Time{}
	}
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func (a *applier) stageOnCard(card *ApprovalCard, c StageApproval) error {
	if err := checkRefs(card, c.Items); err != nil {
		return err
	}
	asked := card.Waiting || card.State == CardRevising || card.Revising()
	switch {
	case wholeStage(c), card.ReadsFolders() && readsFolders(c.Items):
		a.beginRevision(card, c.At)
		a.stageNext(card, c.Items)
		return a.closeRevision(card, landingOf{bump: asked, whole: true})
	case asked:
		if !card.Revising() {
			a.beginRevision(card, c.At)
		}
		a.stageNext(card, c.Items)
	default:
		a.joinRows(card, c.Items)
	}
	return nil
}

func (a *applier) turnEnded(caller ID, stopped bool) {
	card := a.proposalCard(caller)
	if card == nil {
		return
	}
	if card.Revising() {
		if stopped {
			a.abandonRevision(card)
		} else {
			_ = a.closeRevision(card, landingOf{asked: true, bump: true})
		}
	}
	card.UserWrote, card.WroteTold = time.Time{}, time.Time{}
	if card.CallOpen {
		card.CallBackground = true
	} else if caller == CallerConcierge && card.Open() && !card.Waiting {
		card.Away = true
	}
	a.emit(ApprovalsChanged{card.ID})
}

func (a *applier) userWrote(c UserWroteToCaller) {
	card := a.proposalCard(c.Caller)
	if card == nil {
		a.wroteWhileApplying(c)
		return
	}
	if card.Open() && !card.Waiting {
		return
	}
	same := c.Prompt && !card.UserWrote.IsZero() && c.At.Sub(card.UserWrote) < sameMessageWithin
	if !same {
		card.UserWrote = c.At
	}
	if card.CallOpen && c.NewTurn {
		card.CallBackground = true
	}
	if c.NewTurn || card.CallBackground {
		card.WroteTold = card.UserWrote
	}
	a.emit(ApprovalsChanged{card.ID})
	if card.Open() && !card.UserWrote.Equal(card.WroteTold) {
		a.emit(UserWrote{card.ID})
	}
}

func (a *applier) wroteWhileApplying(c UserWroteToCaller) {
	for i := len(a.s.Approvals) - 1; i >= 0; i-- {
		card := &a.s.Approvals[i]
		if card.Caller != c.Caller || card.Apart() || !card.Running() {
			continue
		}
		if c.Prompt && !card.WroteWhileApplying.IsZero() && c.At.Sub(card.WroteWhileApplying) < sameMessageWithin {
			return
		}
		card.WroteWhileApplying = c.At
		if card.CallOpen && c.NewTurn {
			card.CallBackground = true
		}
		a.emit(ApprovalsChanged{card.ID})
		if !card.CallBackground {
			a.emit(UserWrote{card.ID})
		}
		return
	}
}

func (s *State) UndoableRejectOf(caller ID, now time.Time) bool {
	return slices.ContainsFunc(s.Approvals, func(c ApprovalCard) bool {
		return c.Caller == caller && c.Told() && c.RejectUndoable(now)
	})
}

func (a *applier) callerActed(caller ID) {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if card.Caller == caller && card.State == CardRejected && card.Told() && !card.ActedOn {
			card.ActedOn = true
			a.emit(ApprovalsChanged{card.ID})
		}
	}
}

func (a *applier) undoReject(c UndoReject) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	switch {
	case card.State != CardRejected:
		return ValidationError{"only a discarded card can be restored"}
	case card.ActedOn:
		return ValidationError{"the agent has already acted on the discard; ask it again instead"}
	case !card.RejectUndoable(c.At):
		return ValidationError{"it's too late to undo the discard; ask the agent again instead"}
	}
	told := card.Told() && card.Caller != CallerStart && !IsShipCaller(card.Caller) && !card.Ask
	if !told {
		a.dropCardOutbox(card)
	}
	card.State, card.Decided, card.Until, card.Delivered = CardPending, time.Time{}, time.Time{}, false
	for i := range card.Items {
		if card.Items[i].Result == ResultRejected {
			card.Items[i].Result = ResultPending
		}
	}
	if told {
		card.TakenBack = true
		if a.s.agentByPane(card.Caller) != nil {
			card.Away = true
		}
	}
	changed := false
	for i := range a.s.History {
		if e := &a.s.History[i]; e.CardID == card.ID && e.Gone != "" {
			e.Gone, e.Detail, e.URL, changed = "", "", "", true
		}
	}
	if changed {
		a.emit(HistoryChanged{})
	}
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func (a *applier) restoreRow(c RestoreRow) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	if !card.Open() {
		return ValidationError{"the card was already decided"}
	}
	if card.Revising() {
		return ValidationError{"its next proposal is coming: Restore once it is on the card"}
	}
	k := slices.IndexFunc(card.Dropped, func(d DroppedRow) bool { return d.Item.ID == c.ItemID })
	if k < 0 {
		return NotFoundError{"dropped row", c.ItemID}
	}
	d := card.Dropped[k]
	it := d.Item
	it.Result, it.Error, it.Note, it.Out = ResultPending, "", "", nil
	card.Items = slices.Insert(card.Items, min(d.At, len(card.Items)), it)
	card.Dropped = slices.Delete(card.Dropped, k, k+1)
	if len(card.Dropped) == 0 {
		card.Dropped = nil
	}
	a.tick(card, it.RefOf())
	card.Edited = slices.ContainsFunc(card.Items, ApprovalItem.Edited)
	a.emit(ApprovalsChanged{card.ID})
	return nil
}
