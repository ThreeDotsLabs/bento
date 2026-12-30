package settingsview

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
)

const undoLineFor = balloonFor

func (u *SettingsView) footResult() (asksheet.Result, bool) {
	w := &u.Settings.Win
	if w.Balloon.Text == "" || !u.Now().Before(w.Balloon.Until) {
		return asksheet.Result{}, false
	}
	u.WakeAt(w.Balloon.Until)
	r := asksheet.Result{ID: "settings:balloon", UndoID: "btn:settings-undo", Small: true}
	if w.Balloon.Undone || len(w.Steps) == 0 {
		r.Mark, r.What = asksheet.ResultNo, w.Balloon.Text
		if n := len(w.Steps); n > 0 {
			what, _ := u.stepWords(&w.Steps[n-1])
			r.Line, r.Undo = "Undo takes back the change before it: "+strings.TrimSuffix(what, ".")+".", true
		}
		return r, true
	}
	st := &w.Steps[len(w.Steps)-1]
	r.What, r.Line = u.stepWords(st)
	r.Undo = true
	return r, true
}

func (u *SettingsView) stepWords(st *settingsStep) (string, string) {
	if st.said != "" {
		return st.said, st.saidLine
	}
	if st.told {
		return st.what, ""
	}
	var what, line string
	switch {
	case st.before != nil:
		what, line = appStepWords(st.before, appsettings.Values(u.State()))
	case st.spBefore != nil:
		if sp, ok := u.State().Space(st.space); ok {
			what, line = u.spaceStepWords(sp, st.spBefore, u.SpaceSettingsOf(sp), st.team)
		}
	}
	if what == "" {
		return st.what, ""
	}
	st.said, st.saidLine = what, line
	return what, line
}

func appStepWords(before, now map[string]string) (string, string) {
	var keys []string
	for k, old := range before {
		if v, ok := now[k]; ok && strings.TrimSpace(v) != strings.TrimSpace(old) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", ""
	}
	slices.Sort(keys)
	r, ok := appsettings.Find(keys[0])
	if !ok {
		return "", ""
	}
	whom := "on this Mac"
	if r.Reach == appsettings.EverySpace {
		whom = "for every space"
	}
	line := ""
	if r.Effect != appsettings.AtOnce {
		line = r.Effect.Line() + "."
	}
	if len(keys) > 1 {
		return r.Page + ": " + strconv.Itoa(len(keys)) + " settings changed, " + whom + ".", line
	}
	label := r.Label
	if r.Group != "" {
		label = r.Group + " › " + label
	}
	return r.Page + " › " + label + ": " + appValueWords(r, before[keys[0]]) + " → " + appValueWords(r, now[keys[0]]) + ", " + whom + ".", line
}

func appValueWords(r appsettings.Row, v string) string {
	def := appDefaults()[r.Key]
	words := valueWords(r.ValueLabel(v))
	if strings.TrimSpace(v) != "" && strings.TrimSpace(v) != strings.TrimSpace(def) {
		return words
	}
	if strings.TrimSpace(r.ValueLabel(v)) == "" {
		words = valueWords(r.ValueLabel(def))
	}
	return defaultWords(words)
}

func defaultWords(words string) string {
	if words == "" || words == "default" {
		return "bento's default"
	}
	return words + " (bento's default)"
}

func (u *SettingsView) spaceStepWords(sp core.Space, before, now *spacesettings.Space, team bool) (string, string) {
	var moved []spacesettings.Value
	for _, v := range now.Values {
		old, ok := before.Value(v.Key)
		if !ok || strings.TrimSpace(old.Text) == strings.TrimSpace(v.Text) {
			continue
		}
		moved = append(moved, v)
	}
	if len(moved) == 0 {
		return "", ""
	}
	v := moved[0]
	old, _ := before.Value(v.Key)
	whom := "for only you"
	mine := v.Source == spacesettings.You || old.Source == spacesettings.You && v.Source != spacesettings.Team
	if team && !mine {
		whom = "for the team"
	}
	keys := make([]string, len(moved))
	for i, m := range moved {
		keys[i] = m.Key
	}
	line, _ := u.EffectWords(sp, v.Row.EffectOf(old.Text, v.Text), keys)
	if line != "" {
		line += "."
	}
	if len(moved) > 1 {
		return sp.Name + ": " + strconv.Itoa(len(moved)) + " settings changed, " + whom + ".", line
	}
	return sp.Name + " › " + v.Row.Page() + " › " + v.Row.Label + ": " + u.spaceValueWords(v.Row, old.Text) + " → " + u.spaceValueWords(v.Row, v.Text) + ", " + whom + ".", line
}

func (u *SettingsView) spaceValueWords(r spacesettings.Row, text string) string {
	t := strings.TrimSpace(text)
	switch {
	case t == "" && (r.Key == "sandbox.limits.memory-mb" || r.Key == "sandbox.limits.memory-percent"):
		total, _, _ := u.engineTotals()
		return defaultWords(gbWords(defaultMemMB(total)))
	case t == "" && (r.Key == "sandbox.limits.cpus" || r.Key == "sandbox.limits.cpus-percent"):
		_, cpus, _ := u.engineTotals()
		if cpus > 0 {
			return defaultWords(fmt.Sprintf("every one of %d", cpus))
		}
		return defaultWords("every CPU")
	case r.Default != "" && (t == "" || t == strings.TrimSpace(r.Default)):
		return defaultWords(valueWords(r.ValueLabel(r.Default)))
	}
	return valueWords(r.ValueLabel(text))
}

func valueWords(s string) string {
	s = spacesettings.PlainWords(strings.TrimSpace(s))
	if s == "" {
		return "default"
	}
	if r := []rune(s); len(r) > 40 {
		return string(r[:39]) + "…"
	}
	return s
}

func (u *SettingsView) settingsFootLineView(gtx layout.Context) layout.Dimensions {
	r, ok := u.footResult()
	if !ok {
		return layout.Dimensions{}
	}
	var press asksheet.ResultPress
	dims := u.Area("settings:balloon", func(gtx layout.Context) layout.Dimensions {
		var d layout.Dimensions
		d, press = u.Settings.Win.undoLine.Layout(u.MenusOf(), gtx, &r)
		return d
	})(gtx)
	if press.Undo {
		u.undoSettings()
	}
	return dims
}
