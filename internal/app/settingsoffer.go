package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/settingsback"
)

type settingsOffer struct {
	ID     core.ID    `json:"id"`
	Where  string     `json:"where"`
	File   string     `json:"file"`
	Target string     `json:"target"`
	Pane   core.ID    `json:"pane,omitempty"`
	Place  string     `json:"place,omitempty"`
	Keys   []offerKey `json:"keys"`
}

type offerKey struct {
	Key    string    `json:"key"`
	Value  string    `json:"value,omitempty"`
	Remove bool      `json:"remove,omitempty"`
	Mac    string    `json:"mac,omitempty"`
	At     time.Time `json:"at"`
}

type offerNews struct {
	where   string
	shown   bool
	dropped []offerKey
	noBase  []settingsback.Conflict
	kind    backKind
	pane    core.ID
	place   string
}

func (n offerNews) empty() bool { return !n.shown && len(n.dropped) == 0 && len(n.noBase) == 0 }

func (a *App) offersFile() string {
	return filepath.Join(a.sandboxCache(), "settings-back", "offers.json")
}

func (a *App) offersLocked() map[string]*settingsOffer {
	if a.back.offers != nil {
		return a.back.offers
	}
	a.back.offers = map[string]*settingsOffer{}
	if b, err := a.Files.ReadFile(a.offersFile()); err == nil {
		var list []*settingsOffer
		if json.Unmarshal(b, &list) == nil {
			for _, o := range list {
				a.back.offers[o.Where] = o
			}
		}
	}
	return a.back.offers
}

func (a *App) keepOffersLocked() {
	list := make([]*settingsOffer, 0, len(a.back.offers))
	for _, o := range a.back.offers {
		list = append(list, o)
	}
	slices.SortFunc(list, func(x, y *settingsOffer) int { return strings.Compare(x.Where, y.Where) })
	b, err := json.Marshal(list)
	if err == nil {
		err = writeAtomic(a.Files, a.offersFile(), b, 0o600)
	}
	if err != nil {
		log.Printf("settings an agent set: keeping the offers: %v", err)
	}
}

func (a *App) offerChangesLocked(where string, k backKind, macPath string, macV, agentV settingsback.Values, changes []settingsback.Change, conflicts []settingsback.Conflict, agentAt time.Time) offerNews {
	offers := a.offersLocked()
	o := offers[where]
	news := offerNews{where: where, kind: k}
	if o == nil {
		id := core.ID("offer-" + strconv.FormatInt(time.Now().UnixNano(), 36))
		for offerNamed(offers, id) != nil {
			id += "x"
		}
		o = &settingsOffer{ID: id, Where: where, File: k.file, Target: macPath}
	}
	o.Target = macPath
	before := len(o.Keys)
	changed := false
	for _, c := range changes {
		i := slices.IndexFunc(o.Keys, func(x offerKey) bool { return x.Key == c.Key })
		key := offerKey{Key: c.Key, Value: c.Value, Remove: c.Remove, Mac: macV[c.Key], At: agentAt}
		if i < 0 {
			o.Keys = append(o.Keys, key)
		} else {
			o.Keys[i] = key
		}
		changed = true
	}
	var keep []offerKey
	for _, key := range o.Keys {
		mac, macOK := macV[key.Key]
		agent, agentOK := agentV[key.Key]
		macHasIt := macOK == !key.Remove && (key.Remove || mac == key.Value)
		agentHasMacs := agentOK == macOK && agent == mac
		switch {
		case macHasIt, agentHasMacs:
			changed = true
		case slices.ContainsFunc(conflicts, func(c settingsback.Conflict) bool { return c.Key == key.Key && !c.AgentWon }),
			a.back.seen.At(macPath, key.Key).After(key.At) && mac != key.Mac:
			news.dropped = append(news.dropped, key)
			changed = true
		default:
			keep = append(keep, key)
		}
	}
	o.Keys = keep
	if len(o.Keys) == 0 {
		if _, ok := offers[where]; ok {
			delete(offers, where)
			a.keepOffersLocked()
			news.shown = true
		}
		return news
	}
	offers[where] = o
	if changed || len(o.Keys) != before {
		a.keepOffersLocked()
		news.shown = true
	}
	return news
}

func (a *App) withOfferedLocked(where string, k backKind, data []byte) []byte {
	o := a.offersLocked()[where]
	if o == nil || len(o.Keys) == 0 {
		return data
	}
	var changes []settingsback.Change
	for _, key := range o.Keys {
		changes = append(changes, settingsback.Change{Key: key.Key, Value: key.Value, Remove: key.Remove})
	}
	out, err := k.set(data, changes)
	if err != nil {
		log.Printf("settings an agent set: keeping %s's in its copy: %v", where, err)
		return data
	}
	return out
}

func (a *App) withOffered(where string, k backKind, data []byte) []byte {
	a.back.mu.Lock()
	defer a.back.mu.Unlock()
	return a.withOfferedLocked(where, k, data)
}

func (a *App) tellOffer(n offerNews) {
	if n.empty() {
		return
	}
	a.post(func() { a.offerNewsHeard(n) })
}

func (a *App) offerNewsHeard(n offerNews) {
	if n.shown {
		a.showOffer(n.where)
	}
	file := tildeFile(n.kind)
	var rows []core.SettingsChange
	for _, key := range n.dropped {
		rows = append(rows, core.SettingsChange{Kind: core.ChangeOfSetting, Key: core.AgentSettingsKey(n.kind.file, key.Key),
			Label:  n.kind.program + "'s " + keyWords(key.Key) + " in " + a.placeWords(n.pane, n.place),
			Before: valueWords(key.Value, key.Remove), After: "no longer offered", By: core.SetByYou,
			Why: "you set it on this Mac after " + a.placeWords(n.pane, n.place) + " chose it at " + key.At.Format("15:04") + " · " + file})
	}
	for _, c := range n.noBase {
		rows = append(rows, core.SettingsChange{Kind: core.ChangeOfSetting, Key: core.AgentSettingsKey(n.kind.file, c.Key),
			Label:  n.kind.program + "'s " + keyWords(c.Key) + " in " + a.placeWords(n.pane, n.place),
			Before: valueWords(c.Mac, c.Mac == ""), After: valueWords(c.Agent, c.Agent == ""), By: core.SetByItself,
			Why: file + " kept " + valueWords(c.Mac, c.Mac == "") + ": bento hadn't read " + a.placeWords(n.pane, n.place) + "'s settings before, so it can't tell who changed it"})
	}
	if len(rows) > 0 {
		a.apply(a.now(), core.RecordSettingsChanges{Changes: rows})
	}
}

func (a *App) showOffer(where string) {
	a.back.mu.Lock()
	var o settingsOffer
	if p := a.offersLocked()[where]; p != nil {
		o = *p
		o.Keys = slices.Clone(p.Keys)
	}
	a.back.mu.Unlock()
	if o.ID == "" {
		return
	}
	a.dismissOffer(o.ID)
	if len(o.Keys) == 0 {
		return
	}
	k := codexBack
	if o.File == claudeBack.file {
		k = claudeBack
	}
	place := a.placeWords(o.Pane, o.Place)
	n := core.Notice{Open: core.UseAgentSettings{Offer: o.ID}, PaneIDs: paneIDs(o.Pane)}
	if len(o.Keys) == 1 {
		key := o.Keys[0]
		v := valueWords(key.Value, key.Remove)
		n.Title = place + " chose " + v + " as " + k.program + "'s " + keyWords(key.Key)
		n.Body = tildeFile(k) + " on this Mac has " + valueWords(key.Mac, key.Mac == "") + ". " + place + " keeps " + v + " until you answer."
		n.OpenLabel = "Use " + v + " on This Mac"
	} else {
		n.Title = fmt.Sprintf("%s chose %d of %s's settings", place, len(o.Keys), k.program)
		var lines []string
		for _, key := range o.Keys {
			lines = append(lines, keyWords(key.Key)+": "+valueWords(key.Value, key.Remove)+" (this Mac: "+valueWords(key.Mac, key.Mac == "")+")")
		}
		n.Body = strings.Join(lines, "\n") + "\nIn " + tildeFile(k) + " on this Mac when you use them; " + place + " keeps them until you answer."
		n.BodyList = len(lines)
		n.OpenLabel = "Use These on This Mac"
	}
	a.apply(a.now(), core.AddNotice{Notice: n})
}

func (a *App) dismissOffer(id core.ID) {
	for _, n := range a.State.Notices {
		if u, ok := n.Open.(core.UseAgentSettings); ok && u.Offer == id {
			a.apply(a.now(), core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) useOffer(id core.ID) {
	a.dismissOffer(id)
	a.background(func() {
		rows, err := a.writeOffer(id)
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "The settings an agent chose weren't written", Body: errWords(err)}})
				return
			}
			if len(rows) > 0 {
				a.apply(a.now(), core.RecordSettingsChanges{Changes: rows})
			}
		})
	})
}

func offerNamed(offers map[string]*settingsOffer, id core.ID) *settingsOffer {
	for _, o := range offers {
		if o.ID == id {
			return o
		}
	}
	return nil
}

func (a *App) writeOffer(id core.ID) ([]core.SettingsChange, error) {
	a.back.mu.Lock()
	defer a.back.mu.Unlock()
	var o *settingsOffer
	for _, p := range a.offersLocked() {
		if p.ID == id {
			o = p
		}
	}
	if o == nil {
		return nil, nil
	}
	k := codexBack
	if o.File == claudeBack.file {
		k = claudeBack
	}
	target := o.Target
	if target == "" {
		var err error
		if target, err = a.macBackFile(k); err != nil {
			return nil, err
		}
	}
	mac, err := a.Files.ReadFile(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", tildeFile(k), err)
	}
	macV, err := k.read(mac, k.keys)
	if err != nil {
		return nil, fmt.Errorf("%s isn't valid: %w. What the agent chose waits until it is", tildeFile(k), err)
	}
	mode := fs.FileMode(0o600)
	if st, err := a.Files.Stat(target); err == nil {
		mode = st.Mode().Perm()
	}
	var changes []settingsback.Change
	var rows []core.SettingsChange
	place := o.Place
	for _, key := range o.Keys {
		changes = append(changes, settingsback.Change{Key: key.Key, Value: key.Value, Remove: key.Remove})
		old, ok := macV[key.Key]
		rows = append(rows, core.SettingsChange{Kind: core.ChangeOfSetting, Key: core.AgentSettingsKey(k.file, key.Key),
			Label: k.program + "'s " + keyWords(key.Key), Before: valueWords(old, !ok), After: valueWords(key.Value, key.Remove),
			By: core.SetByYou, On: "the notice's Use on This Mac",
			Why: "in " + tildeFile(k) + " · chosen in " + kitOr(place, "an agent's place") + " at " + key.At.Format("15:04")})
	}
	out, err := k.set(mac, changes)
	if err != nil {
		return nil, fmt.Errorf("changing %s: %w", tildeFile(k), err)
	}
	if err := writeAtomic(a.Files, target, out, mode); err != nil {
		return nil, fmt.Errorf("writing %s: %w", tildeFile(k), err)
	}
	if v, err := k.read(out, k.keys); err == nil {
		var mtime time.Time
		if st, err := a.Files.Stat(target); err == nil {
			mtime = st.ModTime()
		}
		keys := map[string]time.Time{}
		for _, key := range o.Keys {
			keys[key.Key] = key.At
		}
		a.back.seen.Wrote(target, v, mtime, keys, a.now())
		a.keepSeenLocked(target)
	}
	delete(a.back.offers, o.Where)
	a.keepOffersLocked()
	return rows, nil
}

func (a *App) placeWords(pane core.ID, place string) string {
	if pane != "" && a.State != nil {
		if sp, _, _, ok := a.State.Pane(pane); ok && sp.Name != "" {
			return sp.Name
		}
	}
	return kitOr(place, "an agent")
}

func kitOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

func paneIDs(p core.ID) []core.ID {
	if p == "" {
		return nil
	}
	return []core.ID{p}
}

func tildeFile(k backKind) string {
	if k.file == codexBack.file {
		return "~/.codex/config.toml"
	}
	return "~/.claude/settings.json"
}

func keyWords(key string) string {
	if w, ok := map[string]string{
		"effortLevel": "effort", "alwaysThinkingEnabled": "always thinking", "outputStyle": "output style",
		"autoCompactEnabled": "auto-compact", "autoCompactWindow": "auto-compact window", "showTurnDuration": "turn duration",
		"spinnerTipsEnabled": "spinner tips", "spinnerVerbs": "spinner verbs", "prefersReducedMotion": "reduced motion",
		"terminalProgressBarEnabled": "progress bar", "respectGitignore": "respect .gitignore",
		"includeCoAuthoredBy": "co-authored-by", "teammateMode": "teammate mode",
		"model_reasoning_effort": "reasoning effort", "model_reasoning_summary": "reasoning summary",
		"model_verbosity": "verbosity", "tui.theme": "theme", "tui.animations": "animations",
		"tui.show_tooltips": "tooltips", "tui.notifications": "notifications",
	}[key]; ok {
		return w
	}
	return key
}

func valueWords(v string, none bool) string {
	if none || v == "" {
		return "none"
	}
	var s string
	if json.Unmarshal([]byte(v), &s) == nil {
		return s
	}
	return v
}

func (a *App) takeCodexOffers() {
	dir := filepath.Join(a.sandboxCache(), "settings-back")
	names, err := a.Files.Glob(filepath.Join(dir, settingsback.OfferPrefix+"*"+settingsback.OfferSuffix))
	if err != nil || len(names) == 0 {
		return
	}
	slices.Sort(names)
	for _, name := range names {
		b, err := a.Files.ReadFile(name)
		_ = a.Files.Remove(name)
		var off settingsback.Offer
		if err != nil || json.Unmarshal(b, &off) != nil || len(off.Changes) == 0 {
			continue
		}
		if real, err := a.Files.EvalSymlinks(off.Target); err == nil {
			off.Target = real
		}
		a.tellOffer(a.takeCodexOffer(off))
	}
}

func (a *App) takeCodexOffer(off settingsback.Offer) offerNews {
	a.back.mu.Lock()
	defer a.back.mu.Unlock()
	k := codexBack
	where := "codex-mac:" + off.Target
	news := offerNews{where: where, kind: k, place: "Codex on this Mac"}
	mac, err := a.Files.ReadFile(off.Target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return news
	}
	macV, err := k.read(mac, k.keys)
	if err != nil {
		return news
	}
	var macAt time.Time
	if st, err := a.Files.Stat(off.Target); err == nil {
		macAt = st.ModTime()
	}
	a.noteMacLocked(off.Target, macV, macAt, a.now())
	agentV := settingsback.Values{}
	for k, v := range macV {
		agentV[k] = v
	}
	var at time.Time
	var changes []settingsback.Change
	for _, c := range off.Changes {
		changes = append(changes, c.Change)
		if c.Remove {
			delete(agentV, c.Key)
		} else {
			agentV[c.Key] = c.Value
		}
		if c.At.After(at) {
			at = c.At
		}
	}
	offered := a.offerChangesLocked(where, k, off.Target, macV, agentV, changes, nil, at)
	news.shown, news.dropped = offered.shown, offered.dropped
	if news.shown {
		a.offerPlaceLocked(where, "", news.place)
	}
	return news
}
