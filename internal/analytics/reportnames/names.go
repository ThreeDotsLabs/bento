package reportnames

import (
	"regexp"
	"strings"
	"unicode"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func Snake(s string) string {
	var b strings.Builder
	for i, w := range strings.Fields(words(s, " ")) {
		if i > 0 && !unicode.IsDigit(rune(w[0])) {
			b.WriteByte('_')
		}
		b.WriteString(strings.ToLower(w))
	}
	return b.String()
}

func UpperSnake(s string) string {
	return strings.ToUpper(words(s, "_"))
}

func Camel(s string) string {
	var b strings.Builder
	for _, p := range strings.Fields(words(s, " ")) {
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

var oneWord = []string{"GitHub", "GitLab", "JetBrains"}

func words(s, sep string) string {
	s = strings.ReplaceAll(s, "++", " plus plus ")
	s = strings.ReplaceAll(s, "#", " sharp ")
	s = strings.ReplaceAll(s, "'", "")
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if w := oneWordAt(runes[i:]); w != "" {
			if i > 0 && unicode.IsLower(runes[i-1]) {
				flush()
			}
			cur = append(cur, []rune(w)...)
			i += len(w) - 1
			continue
		}
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && i > 0 && unicode.IsLower(runes[i-1]):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return strings.Join(out, sep)
}

func oneWordAt(runes []rune) string {
	for _, w := range oneWord {
		if strings.HasPrefix(string(runes), w) {
			return w
		}
	}
	return ""
}

func ActionGroup(group string) (field, message string) {
	switch group {
	case "Pane":
		group = "Panes"
	}
	return Snake(group), Camel(group) + "Actions"
}

func Action(group, id, label string) (groupField, actionField string, ok bool) {
	if _, no := NotCounted[id]; no {
		return "", "", false
	}
	groupField, _ = ActionGroup(group)
	if field, one := countedAsOne[group]; one {
		return groupField, field, true
	}
	if name, ok := actionNames[id]; ok {
		return groupField, name, true
	}
	return groupField, ActionField(label), true
}

func CountedAsOne(group string) bool {
	_, ok := countedAsOne[group]
	return ok
}

var countedAsOne = map[string]string{
	"Markdown": "formatting",
}

var inBrackets = regexp.MustCompile(`\s*\([^)]*\)`)

func ActionField(label string) string {
	label = strings.ReplaceAll(label, "…", "")
	label = inBrackets.ReplaceAllString(label, "")
	label = strings.ReplaceAll(label, " / ", " or ")
	return Snake(label)
}

var actionNames = map[string]string{
	"space.settingsInSpaces":   "space_settings_from_spaces_window",
	"commit.commit":            "go_to_commit_message",
	"overview.nextPrefix":      "next_card_with_prefix_key",
	"overview.previousPrefix":  "previous_card_with_prefix_key",
	"nav.context-menu-key":     "show_context_menu_with_the_menu_key",
	"nav.keyboardShortcutsKey": "keyboard_shortcuts_with_the_second_key",
	"pr.openOnGitHub":          "open_on_github_or_gitlab",
	"commit.delete":            "delete_files",
	"branch.delete":            "delete_files",
	"tree.paste":               "paste_files",
	"tree.new":                 "new_file",
	"tree.trash":               "move_to_trash",
	"overview.close":           "close_agent",
	"page.find":                "find_in_pane",
	"nav.mute-notifications":   "mute_or_unmute_notifications",
	"tw.terminal":              "terminal",
}

var NotCounted = map[string]string{
	"keys.prefix":         "the prefix key is half of another action",
	"term.sendPrefix":     "it types the prefix key into the terminal",
	"page.copy":           "copying is typing",
	"markdown.copyPlain":  "copying is typing",
	"page.selectAll":      "selecting is typing",
	"term.copy":           "copying is typing",
	"term.paste":          "pasting is typing",
	"term.selectAll":      "selecting is typing",
	"term.scrollPageUp":   "scrolling is reading",
	"term.scrollPageDown": "scrolling is reading",
	"term.scrollTop":      "scrolling is reading",
	"term.scrollBottom":   "scrolling is reading",
}

func SettingsPage(page string) (field, message string) {
	return Snake(page), Camel(page) + "Settings"
}

func Setting(key string) string {
	return Snake(key)
}

func SettingEnum(key string) (enum, valuePrefix string) {
	return Camel(key) + "Setting", UpperSnake(key) + "_SETTING_"
}

func SettingValue(key, value string) string {
	_, prefix := SettingEnum(key)
	if name, ok := settingValues[key][value]; ok {
		return prefix + name
	}
	if value == "" {
		return prefix + "DEFAULT"
	}
	return prefix + UpperSnake(value)
}

var settingValues = map[string]map[string]string{
	"tabs.close_grace":             {"10": "10_SECONDS", "60": "1_MINUTE", "300": "5_MINUTES"},
	"agents.sleep_after":           {"30m": "30_MINUTES", "1h": "1_HOUR", "4h": "4_HOURS", "24h": "1_DAY"},
	"editor.autosave":              {"default": "ON_SWITCH_IDLE_CLOSE_AND_COMMIT"},
	"review.group":                 {"above": "ABOVE_A_NUMBER_OF_FILES"},
	"sandboxing.new_spaces_run_in": {"none": "NO_SANDBOX", "mac": "MAC_SANDBOX", "vm": "PRIVATE_VM"},
}

func SettingOther(key string) string {
	_, prefix := SettingEnum(key)
	return prefix + "OTHER"
}

func SettingValueIn(e protoreflect.EnumDescriptor, key, value string) protoreflect.EnumValueDescriptor {
	if v := e.Values().ByName(protoreflect.Name(SettingValue(key, value))); v != nil {
		return v
	}
	return e.Values().ByName(protoreflect.Name(SettingOther(key)))
}

func Language(name string) string {
	return "LANGUAGE_" + UpperSnake(name)
}
