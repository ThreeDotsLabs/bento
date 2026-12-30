package appsettings

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func editorSwitch(key, label, help string, dir change, get func(core.EditorSettings) bool, set func(*core.EditorSettings, bool)) Row {
	return switchRow(key, pageEditor, label, help, AtOnce, dir,
		func(st core.Settings) bool { return get(st.Editor) },
		func(s *core.State, b bool) core.Command {
			e := s.Settings.Editor
			set(&e, b)
			return core.SetEditorSettings{Editor: e}
		})
}

func editorChoice(key, label, help string, cs []Choice, get func(core.EditorSettings) string, set func(*core.EditorSettings, string)) Row {
	return choiceRow(key, pageEditor, label, help, AtOnce, choiceNeutral, cs,
		func(s *core.State) string { return get(s.Settings.Editor) },
		func(s *core.State, v string) core.Command {
			e := s.Settings.Editor
			set(&e, v)
			return core.SetEditorSettings{Editor: e}
		})
}

func editorText(key, label, help string, t Type, dir change, get func(core.EditorSettings) string, set func(*core.EditorSettings, string) error) Row {
	return Row{Key: key, Page: pageEditor, Label: label, Help: help, Type: t, Effect: AtOnce, change: dir,
		get: func(s *core.State, _ string) string { return get(s.Settings.Editor) },
		set: func(s *core.State, _, v string) (core.Command, error) {
			e := s.Settings.Editor
			if err := set(&e, v); err != nil {
				return nil, err
			}
			return core.SetEditorSettings{Editor: e}, nil
		}}
}

func editorRows() []Row {
	autosave := editorChoice("editor.autosave", "Autosave", "", autosaveChoices(),
		func(e core.EditorSettings) string { return cmp.Or(e.Autosave, "default") },
		func(e *core.EditorSettings, v string) {
			if v == "default" {
				v = core.AutosaveDefault
			}
			e.Autosave = v
		})
	autosave.AgentHelp = "When the editor saves automatically."

	fontSize := editorText("editor.font_size", "Font size (points)", "Empty follows Diff font size.", Number, numberNeutral,
		func(e core.EditorSettings) string { return sizeText(e.FontSize) },
		func(e *core.EditorSettings, v string) (err error) {
			e.FontSize, _, err = number(v, "pt", core.MinTerminalFontSize, core.MaxTerminalFontSize)
			return err
		})
	fontSize.AgentHelp = "Range 8–32 points."

	weight := editorChoice("editor.weight", "Weight", "", choices("Light", "Light", "Regular", "Regular", "Medium", "Medium"),
		func(e core.EditorSettings) string { return cmp.Or(e.FontWeight, "Regular") },
		func(e *core.EditorSettings, v string) {
			if v == "Regular" {
				v = ""
			}
			e.FontWeight = v
		})
	weight.AgentHelp = "Editor font weight preset."

	softWrap := editorChoice("editor.soft_wrap", "Soft wrap", "",
		choices("off", "Off", "matching", "Files matching", "all", "All files"),
		func(e core.EditorSettings) string { return cmp.Or(e.WrapMode(), "matching") },
		func(e *core.EditorSettings, v string) {
			if v == "matching" {
				v = core.WrapMatching
			}
			e.Wrap, e.SoftWrap = v, false
		})
	softWrap.AgentHelp = "Which files wrap long lines: off, matching patterns, or all."

	wordCount := editorSwitch("editor.word_count", "Show the word count of Markdown and text files", "", switchNeutral,
		func(e core.EditorSettings) bool { return !e.NoWordCount }, func(e *core.EditorSettings, b bool) { e.NoWordCount = !b })
	wordCount.AgentHelp = "Shown in the status bar for the file and selection."

	mdOpensIn := editorChoice("markdown.opens_in", "Opens in", "",
		choices(core.MDRendered, "Rendered", core.MDLive, "Live", core.MDSplit, "Split", core.MDSource, "Source"),
		func(e core.EditorSettings) string { return e.MarkdownOpensIn() },
		func(e *core.EditorSettings, v string) {
			if v == core.MDRendered {
				v = ""
			}
			e.MarkdownView = v
		})
	mdOpensIn.AgentHelp = "Default layout for Markdown files: rendered (read-only), live (edited as rendered), split, or source."

	mdFace := editorChoice("markdown.face", "Rendered text", "Typeface for rendered Markdown: Quiet (UI font), Book (Literata serif), or Writer (IBM Plex).",
		choices(core.MDFaceQuiet, "Quiet", core.MDFaceBook, "Book", core.MDFaceWriter, "Writer"),
		func(e core.EditorSettings) string { return e.MDFace() },
		func(e *core.EditorSettings, v string) { e.MarkdownFace = v })
	mdFace.AgentHelp = "Writer pairs IBM Plex Sans with IBM Plex Mono and flat headings."

	mdSize := editorText("markdown.size", "Size of Rendered text (pixels)", "auto follows the display, auto+1/auto-1 adjusts it, or type 12–32 px.", Text, neutral,
		markdownSizeText, setMarkdownSize)
	mdSize.AgentHelp = "auto is 16 px on a laptop and 18 px on a large display; fixed sizes accept 12–32."

	inlineBlame := editorSwitch("editor.inline_blame", "Show who last changed the caret's line", "", switchNeutral,
		func(e core.EditorSettings) bool { return e.InlineBlame }, func(e *core.EditorSettings, b bool) { e.InlineBlame = b })
	inlineBlame.AgentHelp = "Shows author and age in grey after the caret's line."

	out := []Row{
		editorChoice("editor.open_in", "Open files in", "Preview tab (reused by the next file) or a separate tab.",
			choices("preview", "Preview tab", "new_tab", "New tab"),
			func(e core.EditorSettings) string {
				if e.OpenInNewTab {
					return "new_tab"
				}
				return "preview"
			},
			func(e *core.EditorSettings, v string) { e.OpenInNewTab = v == "new_tab" }),
		autosave,
		editorSwitch("editor.hide_unsaved_dot", "Hide the unsaved dot on tabs", "", switchNeutral,
			func(e core.EditorSettings) bool { return e.NoModifiedMark }, func(e *core.EditorSettings, b bool) { e.NoModifiedMark = b }),
		fontSize,
		weight,
		softWrap,
		editorText("editor.wrap_patterns", "Files matching", "Filename patterns separated by semicolons.", Text, neutral,
			func(e core.EditorSettings) string { return strings.Join(e.WrapPatternList(), "; ") },
			func(e *core.EditorSettings, v string) error {
				e.WrapPatterns = v
				if slices.Equal(e.WrapPatternList(), (core.EditorSettings{}).WrapPatternList()) {
					e.WrapPatterns = ""
				}
				return nil
			}),
		editorSwitch("editor.wrap_indent", "Indent wrapped rows under the text", "", switchNeutral,
			func(e core.EditorSettings) bool { return !e.WrapNoIndent }, func(e *core.EditorSettings, b bool) { e.WrapNoIndent = !b }),
		wordCount,
		mdOpensIn,
		mdFace,
		mdSize,
		editorChoice("markdown.width", "Line width", "Narrow (~72 chars), Medium (80), Wide (93), or Full (pane width).",
			choices(core.MDWidthNarrow, "Narrow", core.MDWidthMedium, "Medium", core.MDWidthWide, "Wide", core.MDWidthFull, "Full"),
			func(e core.EditorSettings) string { return e.MDWidth() },
			func(e *core.EditorSettings, v string) {
				e.MarkdownWidth, e.MarkdownFullWidth = v, false
			}),
		editorSwitch("markdown.outline", "Show the outline", "Shown beside the document when the pane is wide enough.", switchNeutral,
			func(e core.EditorSettings) bool { return e.MDOutline() }, func(e *core.EditorSettings, b bool) { e.MarkdownNoOutline = !b }),
		editorSwitch("markdown.images", "Show images from the worktree", "", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoImages }, func(e *core.EditorSettings, b bool) { e.MarkdownNoImages = !b }),
		editorSwitch("markdown.remote_images", "Fetch and show images from the web", "Opening a document or diff requests its images from their servers.", onLooser,
			func(e core.EditorSettings) bool { return !e.MarkdownNoRemoteImages }, func(e *core.EditorSettings, b bool) { e.MarkdownNoRemoteImages = !b }),
		editorSwitch("markdown.source_styles", "Style bold, italic and strikethrough in source", "", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownPlainSource }, func(e *core.EditorSettings, b bool) { e.MarkdownPlainSource = !b }),
		editorSwitch("markdown.smart_lists", "Smart lists", "Return in a list starts the next item.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoSmartLists }, func(e *core.EditorSettings, b bool) { e.MarkdownNoSmartLists = !b }),
		editorSwitch("markdown.renumber", "Renumber the items after a new one", "", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoRenumber }, func(e *core.EditorSettings, b bool) { e.MarkdownNoRenumber = !b }),
		editorSwitch("markdown.close_pairs", "Close [ ( and \" with their other half", "Typing an opening character inserts its pair or wraps the selection.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoBracketPair }, func(e *core.EditorSettings, b bool) { e.MarkdownNoBracketPair = !b }),
		editorSwitch("markdown.wrap_selection", "Typing * _ ` ~ over a selection wraps it", "", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoWrapSelection }, func(e *core.EditorSettings, b bool) { e.MarkdownNoWrapSelection = !b }),
		editorSwitch("markdown.paste_link", "A pasted address over a selection links it", "", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoPasteLink }, func(e *core.EditorSettings, b bool) { e.MarkdownNoPasteLink = !b }),
		inlineBlame,
		editorSwitch("editor.usages_popup", "Usages in a popup at the caret", "Opens usages in a popup instead of the Find window.", switchNeutral,
			func(e core.EditorSettings) bool { return e.UsagesPopup }, func(e *core.EditorSettings, b bool) { e.UsagesPopup = b }),
		editorSwitch("editor.hover_docs", "Show a name's documentation when the pointer rests on it", "Off, it still comes on F1 at the caret.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.NoHoverDocs }, func(e *core.EditorSettings, b bool) { e.NoHoverDocs = !b }),
		editorSwitch("editor.find_panel", "Find in Files opens in the Find window", "⇧⌘F puts the keyboard in the Find window's query instead of opening the dialog.", switchNeutral,
			func(e core.EditorSettings) bool { return e.FindPanel }, func(e *core.EditorSettings, b bool) { e.FindPanel = b }),
	}
	for _, l := range lang.ServerGroups() {
		out = append(out, editorSwitch("editor.format_on_save."+l.ID, FormatRowLabel(l), FormatRowHelp(l), switchNeutral,
			func(e core.EditorSettings) bool { return e.FormatsOnSave(l.ID) },
			func(e *core.EditorSettings, b bool) { e.SetFormatOnSave(l.ID, b) }))
	}
	for _, l := range lang.ServerGroups() {
		out = append(out, editorSwitch("editor.language_servers."+l.ID, ServerRowLabel(l),
			"Runs "+lang.TitleOf(l.Server)+" for ⌘B, implementations, and usages (offers to install).", onLooser,
			func(e core.EditorSettings) bool { return lang.ServerOn(e.Servers, l) },
			func(e *core.EditorSettings, b bool) {
				e.Servers = lang.SetServerOn(e.Servers, l, b)
			}))
	}
	vim := editorSwitch("editor.vim", "Vim motions", "", switchNeutral,
		func(e core.EditorSettings) bool { return e.Vim }, func(e *core.EditorSettings, b bool) { e.Vim = b })
	vim.AgentHelp = "Enables normal, insert, and visual modes in the editor."
	return append(out,
		vim,
		editorSwitch("editor.vim_yanks_only", "Only yanks go to the clipboard", "Deletes stay in Vim's unnamed register instead of the macOS clipboard.", switchNeutral,
			func(e core.EditorSettings) bool { return e.VimYanksOnly }, func(e *core.EditorSettings, b bool) { e.VimYanksOnly = b }),
		editorSwitch("editor.vim_hints_off", "Hide the key hints after g, z and operators", "", switchNeutral,
			func(e core.EditorSettings) bool { return e.VimHintsOff }, func(e *core.EditorSettings, b bool) { e.VimHintsOff = b }),
	)
}

func FormatRowLabel(l lang.Language) string { return "Format " + lang.GroupName(l) + " files on save" }

func FormatRowHelp(l lang.Language) string {
	f, _ := lang.FormatterOf(l.Server)
	if f == "" {
		return lang.TitleOf(l.Server) + " doesn't format " + lang.GroupName(l) + " files."
	}
	help := "With " + f + ", through " + lang.TitleOf(l.Server) + keymap.Spell(", when you press ⌘S, close or leave the file, and before Commit and Push.")
	if note := lang.FormatterNoteOf(l.Server); note != "" {
		help += " " + note
	}
	return help
}

func ServerRowLabel(l lang.Language) string {
	return lang.GroupName(l) + " navigation through " + strings.TrimSpace(lang.TitleOf(l.Server)+" "+lang.PinnedOf(l.Server))
}

func autosaveChoices() []Choice {
	var out []Choice
	for _, m := range core.AutosaveModes {
		out = append(out, Choice{Value: cmp.Or(m, "default"), Label: core.AutosaveLabel(m)})
	}
	return out
}

func markdownSizeText(e core.EditorSettings) string {
	switch {
	case !e.MDSizeAuto():
		return strconv.FormatFloat(e.MarkdownSizeFixed, 'f', -1, 64)
	case e.MarkdownSizeStep != 0:
		return fmt.Sprintf("auto%+d", e.MarkdownSizeStep)
	}
	return "auto"
}

func setMarkdownSize(e *core.EditorSettings, v string) error {
	v = strings.ReplaceAll(strings.TrimSuffix(strings.ToLower(v), "px"), " ", "")
	if step, ok := strings.CutPrefix(v, "auto"); ok || v == "" {
		e.MarkdownSizeFixed, e.MarkdownSizeStep = 0, 0
		if step == "" {
			return nil
		}
		n, err := strconv.Atoi(step)
		if err != nil {
			return fmt.Errorf("%q is not a size: want auto, auto+1, auto-1 or a number of pixels", v)
		}
		if n < -core.MDSizeStepMax || n > core.MDSizeStepMax {
			return fmt.Errorf("a step from the display's size is at most %d pixels", core.MDSizeStepMax)
		}
		e.MarkdownSizeStep = n
		return nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fmt.Errorf("%q is not a size: want auto, auto+1, auto-1 or a number of pixels", v)
	}
	if n < core.MDSizeMin || n > core.MDSizeMax {
		return fmt.Errorf("%q is not a size between %d and %d", v, core.MDSizeMin, core.MDSizeMax)
	}
	e.MarkdownSizeFixed, e.MarkdownSizeStep = n, 0
	return nil
}

func diffRows() []Row {
	return []Row{
		{Key: "diff.font_size", Page: pageDiff, Label: "Font size (points)", Help: "Empty follows Terminal font size.", AgentHelp: "Range 8–32 points.", Type: Number, Min: core.MinTerminalFontSize, Max: core.MaxTerminalFontSize, Effect: AtOnce, change: numberNeutral,
			get: func(s *core.State, _ string) string { return sizeText(s.Settings.DiffFontSize) },
			set: func(_ *core.State, _, v string) (core.Command, error) {
				n, _, err := number(v, "pt", core.MinTerminalFontSize, core.MaxTerminalFontSize)
				if err != nil {
					return nil, err
				}
				return core.SetDiffFontSize{Size: n}, nil
			}},
		switchRow("diff.soft_wrap", pageDiff, "Soft-wrap long lines", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.DiffWrap },
			func(_ *core.State, b bool) core.Command { return core.SetDiffWrap{On: b} }),
		choiceRow("diff.live_changes", pageDiff, "Highlight live changes", "How lines added by an agent appear while a diff is open.", AtOnce, choiceNeutral,
			choices(core.LiveAnimated, "Animated", core.LiveStatic, "Static", core.LiveOff, "Off"),
			func(s *core.State) string { return cmp.Or(s.Settings.LiveChanges, core.LiveAnimated) },
			func(_ *core.State, v string) core.Command { return core.SetLiveChanges{Mode: v} }),
	}
}

func reviewConfig(r core.ReviewSettings) review.Config {
	cfg := review.Config{Rules: map[review.Rule]review.RuleSetting{}, SignalsOff: map[review.Signal]bool{}}
	for name, set := range r.Rules {
		cfg.Rules[review.Rule(name)] = review.RuleSetting{Effect: review.Effect(set.Effect), Points: set.Points}
	}
	for _, sig := range r.SignalsOff {
		cfg.SignalsOff[review.Signal(sig)] = true
	}
	return cfg
}

func ruleText(rule review.Rule, set review.RuleSetting) string {
	if set.Effect == review.EffectLower && set.Points != review.LowerPoints(rule) {
		return fmt.Sprintf("lower %d", set.Points)
	}
	return string(set.Effect)
}

func ruleOf(rule review.Rule, v string) (review.RuleSetting, error) {
	effect, points, _ := strings.Cut(strings.ToLower(strings.TrimSpace(v)), " ")
	switch review.Effect(effect) {
	case review.EffectFold, review.EffectOff:
		if points == "" {
			return review.RuleSetting{Effect: review.Effect(effect)}, nil
		}
	case review.EffectLower:
		if points == "" {
			return review.RuleSetting{Effect: review.EffectLower, Points: review.LowerPoints(rule)}, nil
		}
		n, err := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(points), "−", "-"))
		if err == nil && n <= -1 && n >= -20 {
			return review.RuleSetting{Effect: review.EffectLower, Points: n}, nil
		}
	}
	return review.RuleSetting{}, fmt.Errorf("%q is not fold, off, lower, or lower with points from -1 to -20 (lower -5)", v)
}

func reviewRows() []Row {
	group := choiceRow("review.group", pageReview, "Group by importance", "", AtOnce, choiceNeutral,
		choices(string(core.GroupNever), "Never", "above", "Above a number of files", string(core.GroupAlways), "Always"),
		func(s *core.State) string {
			if s.Settings.Review.Group == core.GroupAbove {
				return "above"
			}
			return string(s.Settings.Review.Group)
		},
		func(s *core.State, v string) core.Command {
			g := core.ReviewGroup(v)
			if v == "above" {
				g = core.GroupAbove
			}
			return core.SetReviewGrouping{Group: g, Above: s.Settings.Review.GroupAbove}
		})
	group.AgentHelp = "When diffs are grouped by importance; \"above\" uses the threshold in review.group_above."

	fold := switchRow("review.fold", pageReview, "Fold files that need no review", "Off keeps them in place, dimmed and tagged.", AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.Review.KeepInPlace },
		func(_ *core.State, b bool) core.Command { return core.SetReviewKeepInPlace{On: !b} })
	fold.AgentHelp = "On folds them under \"No review needed\"."

	out := []Row{
		group,
		{Key: "review.group_above", Page: pageReview, Label: "Group by importance", AgentHelp: "File count threshold for grouping diffs by importance.", Type: Number, Min: 1, Max: 10000, Effect: AtOnce, change: numberNeutral,
			get: func(s *core.State, _ string) string {
				return strconv.Itoa(cmp.Or(max(s.Settings.Review.GroupAbove, 0), core.DefaultGroupAbove))
			},
			set: func(s *core.State, _, v string) (core.Command, error) {
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 {
					return nil, fmt.Errorf("%q is not a file count", v)
				}
				return core.SetReviewGrouping{Group: s.Settings.Review.Group, Above: n}, nil
			}},
		fold,
		switchRow("review.count_folded_reviewed", pageReview, "Count folded files as reviewed", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.Review.FoldedNotReviewed },
			func(_ *core.State, b bool) core.Command { return core.SetReviewCountFolded{On: b} }),
	}
	for _, rule := range review.Rules {
		out = append(out, Row{Key: "review.rules." + string(rule), Page: pageReview, Label: rule.Label(),
			AgentHelp: "Action for " + strings.ToLower(rule.Label()) + ": fold, lower (or \"lower -5\" with custom points -1 to -20), or off.", Type: OneOf,
			Choices: choices(string(review.EffectFold), "Fold", string(review.EffectLower), "Lower", string(review.EffectOff), "Off"), Effect: AtOnce,
			change: func(_ Row, old, new string) Direction {
				if _, err := ruleOf(rule, old); err != nil {
					return looser
				}
				if _, err := ruleOf(rule, new); err != nil {
					return looser
				}
				return neutralDir
			},
			get: func(s *core.State, _ string) string {
				return ruleText(rule, reviewConfig(s.Settings.Review).Rule(rule))
			},
			set: func(_ *core.State, _, v string) (core.Command, error) {
				want, err := ruleOf(rule, v)
				if err != nil {
					return nil, err
				}
				if want == review.DefaultRule(rule) {
					return core.SetReviewRule{Rule: string(rule)}, nil
				}
				return core.SetReviewRule{Rule: string(rule), Effect: string(want.Effect), Points: want.Points}, nil
			}})
	}
	for _, sig := range review.Signals {
		label, _, _ := strings.Cut(sig.Label(), " (")
		r := switchRow("review.signals."+string(sig), pageReview, label, "Adds to a file's review score.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.Review.SignalOn(string(sig)) },
			func(_ *core.State, b bool) core.Command { return core.SetReviewSignal{Signal: string(sig), On: b} })
		r.AgentHelp = "Whether " + strings.ToLower(label) + " adds to a file's score."
		out = append(out, r)
	}
	channels := switchRow("review.channels", pageReview, "Deliver through Claude Code channels", "Sends review comments to plain claude sessions via Claude Code channels.", NewAgents, onLooser,
		func(st core.Settings) bool { return st.Channels },
		func(_ *core.State, b bool) core.Command { return core.SetChannels{On: b} })
	channels.AgentHelp = "Starts plain claude agents with Claude Code's --dangerously-development-channels flag."
	out = append(out, channels)
	return append(out, treeRows()...)
}

func prNotifyOf(st core.Settings) core.SetPRNotify {
	return core.SetPRNotify{On: !st.PRNotifyOff, Comments: !st.PRCommentsOff, Bots: st.PRBots, Reviews: !st.PRReviewsOff, Checks: !st.PRChecksOff,
		WeakChecks: st.PRWeakChecks, AfterMerge: !st.PRAfterMergeOff, ChecksPass: !st.PRChecksPassOff, AfterMergePass: !st.PRAfterMergePassOff, AfterPush: !st.PRAfterPushOff, ReviewRequests: !st.PRReviewAskOff, SoundPath: st.SoundPR}
}

func prSwitch(key, label, help string, get func(core.SetPRNotify) bool, set func(*core.SetPRNotify, bool)) Row {
	return switchRow(key, pagePulls, label, help, AtOnce, switchNeutral,
		func(st core.Settings) bool { return get(prNotifyOf(st)) },
		func(s *core.State, b bool) core.Command {
			c := prNotifyOf(s.Settings)
			set(&c, b)
			return c
		})
}

func freshSwitch(key, page, label, help string, get func(core.FreshnessSettings) bool, set func(*core.FreshnessSettings, bool)) Row {
	return switchRow(key, page, label, help, AtOnce, switchNeutral,
		func(st core.Settings) bool { return get(st.Freshness) },
		func(s *core.State, b bool) core.Command {
			f := s.Settings.Freshness
			set(&f, b)
			return core.SetFreshnessSettings{Settings: f}
		})
}

func freshChoice(key, page, label, help string, cs []Choice, get func(core.FreshnessSettings) string, set func(*core.FreshnessSettings, string)) Row {
	return choiceRow(key, page, label, help, AtOnce, choiceNeutral, cs,
		func(s *core.State) string { return get(s.Settings.Freshness) },
		func(s *core.State, v string) core.Command {
			f := s.Settings.Freshness
			set(&f, v)
			return core.SetFreshnessSettings{Settings: f}
		})
}

func pullRows() []Row {
	suggest := freshChoice("pull_requests.suggest", pagePulls, "Suggest a pull request after a push", "",
		choices("balloon", "Balloon and mark", "mark", "Mark only", "off", "Off"),
		func(f core.FreshnessSettings) string { return word(prSuggestWords, f.PRSuggest, string(f.PRSuggest)) },
		func(f *core.FreshnessSettings, v string) { f.PRSuggest = valueOf(prSuggestWords, v) })
	suggest.AgentHelp = "How bento suggests opening a pull request after a push."
	return []Row{
		prSwitch("notifications.pull_requests", "Notify me about my pull requests", "Notify about comments, reviews, and checks on pull requests you opened.",
			func(c core.SetPRNotify) bool { return c.On }, func(c *core.SetPRNotify, b bool) { c.On = b }),
		prSwitch("notifications.pull_requests.comments", "Comments", "Comments and reviews with text from others.",
			func(c core.SetPRNotify) bool { return c.Comments }, func(c *core.SetPRNotify, b bool) { c.Comments = b }),
		prSwitch("notifications.pull_requests.bots", "Also from bots", "Include comments from GitHub bot accounts (e.g. Codecov, Copilot).",
			func(c core.SetPRNotify) bool { return c.Bots }, func(c *core.SetPRNotify, b bool) { c.Bots = b }),
		prSwitch("notifications.pull_requests.reviews", "Reviews", "Approvals, change requests, merges, or closes by others.",
			func(c core.SetPRNotify) bool { return c.Reviews }, func(c *core.SetPRNotify, b bool) { c.Reviews = b }),
		prSwitch("notifications.pull_requests.checks", "Checks failed on the branch", "First required check failure per push.",
			func(c core.SetPRNotify) bool { return c.Checks }, func(c *core.SetPRNotify, b bool) { c.Checks = b }),
		prSwitch("notifications.pull_requests.weak_checks", "Also checks that do not block the merge", "",
			func(c core.SetPRNotify) bool { return c.WeakChecks }, func(c *core.SetPRNotify, b bool) { c.WeakChecks = b }),
		prSwitch("notifications.pull_requests.checks_pass", "Checks passed on the branch", "Once per push when all required checks pass.",
			func(c core.SetPRNotify) bool { return c.ChecksPass }, func(c *core.SetPRNotify, b bool) { c.ChecksPass = b }),
		prSwitch("notifications.pull_requests.after_merge", "Checks failed after the merge", "Watches base-branch checks for an hour after merging.",
			func(c core.SetPRNotify) bool { return c.AfterMerge }, func(c *core.SetPRNotify, b bool) { c.AfterMerge = b }),
		prSwitch("notifications.pull_requests.after_merge_pass", "Also when they all pass", "",
			func(c core.SetPRNotify) bool { return c.AfterMergePass }, func(c *core.SetPRNotify, b bool) { c.AfterMergePass = b }),
		prSwitch("notifications.pull_requests.after_push", "Checks after a push to the default branch", "Watches checks for an hour after pushing straight to the default branch.",
			func(c core.SetPRNotify) bool { return c.AfterPush }, func(c *core.SetPRNotify, b bool) { c.AfterPush = b }),
		prSwitch("notifications.pull_requests.review_requests", "Review requested from you", "",
			func(c core.SetPRNotify) bool { return c.ReviewRequests }, func(c *core.SetPRNotify, b bool) { c.ReviewRequests = b }),
		suggest,
	}
}

var prSuggestWords = map[core.PRSuggestMode]string{core.PRSuggestBalloon: "balloon", core.PRSuggestMark: "mark", core.PRSuggestOff: "off"}

var behindWords = map[core.BehindMode]string{core.BehindNever: "never", core.BehindAbove: "above", core.BehindAlways: "always"}

var mergedWords = map[core.MergedMode]string{core.MergedDim: "dim", core.MergedLeave: "leave"}

const (
	FixConflictsPushed    = "Fix Conflicts' prompt, a branch on origin"
	FixConflictsNotPushed = "Fix Conflicts' prompt, a branch never pushed"
)

func worktreeRows() []Row {
	behind := freshChoice("worktrees.behind", pageWorktrees, "Show how far behind", "Show commits behind the default branch on each worktree row.",
		choices("never", "Never", "above", "From a number of commits", "always", "Always"),
		func(f core.FreshnessSettings) string { return word(behindWords, f.Behind, string(f.Behind)) },
		func(f *core.FreshnessSettings, v string) { f.Behind = valueOf(behindWords, v) })
	behind.AgentHelp = "Values: never, always, or \"above\" (uses worktrees.behind_above threshold)."

	merged := freshChoice("worktrees.merged", pageWorktrees, "Merged worktrees", "",
		choices("dim", "Dim them, with the merged icon", "leave", "Leave them as they are"),
		func(f core.FreshnessSettings) string { return word(mergedWords, f.Merged, string(f.Merged)) },
		func(f *core.FreshnessSettings, v string) { f.Merged = valueOf(mergedWords, v) })
	merged.AgentHelp = "How the Spaces tree draws a merged worktree."

	lastPlace := switchRow("worktrees.last_place", pageWorktrees, core.LastPlaceLabel, "New worktree sheet defaults to the last place used; off always uses New worktrees on.", AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.LastPlaceOff }, func(_ *core.State, b bool) core.Command { return core.SetLastPlace{On: b} })
	lastPlace.AgentHelp = "Agents' create_worktrees always uses the space's New worktrees on."

	hideMerged := grouped("Spaces tree", switchRow("spaces.hide_merged", pageWorktrees, "Hide merged worktrees", "", AtOnce, switchNeutral,
		func(st core.Settings) bool { return st.Freshness.HideMerged },
		func(_ *core.State, b bool) core.Command { return core.SetHideMergedWorktrees{On: b} }))
	hideMerged.AgentHelp = "Moves merged worktrees under Hidden in the Spaces tree."
	hideNoAgents := grouped("Spaces tree", switchRow("spaces.hide_no_agents", pageWorktrees, "Hide worktrees without agents", "", AtOnce, switchNeutral,
		func(st core.Settings) bool { return st.Freshness.HideNoAgents },
		func(_ *core.State, b bool) core.Command { return core.SetHideIdleWorktrees{On: b} }))
	hideNoAgents.AgentHelp = "Moves worktrees without agents under Hidden in the Spaces tree."

	return []Row{
		behind,
		{Key: "worktrees.behind_above", Page: pageWorktrees, Label: "Show how far behind", AgentHelp: "Minimum commits behind before showing the count.", Type: Number, Min: 1, Max: 10000, Effect: AtOnce, change: numberNeutral,
			get: func(s *core.State, _ string) string { return strconv.Itoa(s.Settings.Freshness.BehindAbove()) },
			set: func(s *core.State, _, v string) (core.Command, error) {
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 {
					return nil, fmt.Errorf("%q is not a commit count", v)
				}
				f := s.Settings.Freshness
				f.Above = n
				if n == core.DefaultBehindAbove {
					f.Above = 0
				}
				return core.SetFreshnessSettings{Settings: f}, nil
			}},
		freshSwitch("worktrees.show_ahead", pageWorktrees, "Show the branch's own commits too (↑↓)", "",
			func(f core.FreshnessSettings) bool { return f.ShowsAhead() }, func(f *core.FreshnessSettings, b bool) { f.AheadOff = !b }),
		merged,
		lastPlace,
		freshSwitch("worktrees.fetch_main", pageWorktrees, "Fetch the default branch in the background", "Every 10 minutes while focused; one branch, no tags, never prompts for passwords.",
			func(f core.FreshnessSettings) bool { return !f.FetchOff }, func(f *core.FreshnessSettings, b bool) { f.FetchOff = !b }),
		Row{Key: "worktrees.merge_prompt", Page: pageWorktrees, Label: FixConflictsPushed, Help: "Prompt for Fix Conflicts when the branch is already on origin (merges).", AgentHelp: "Shown before starting; {ref} and {branch} are substituted.", Type: Text, Effect: AtOnce, change: neutral,
			get: func(s *core.State, _ string) string { return s.Settings.Freshness.MergeAgentPromptText() },
			set: func(s *core.State, _, v string) (core.Command, error) {
				f := s.Settings.Freshness
				f.MergeAgentPrompt = v
				if v == core.DefaultMergeAgentPrompt {
					f.MergeAgentPrompt = ""
				}
				return core.SetFreshnessSettings{Settings: f}, nil
			}},
		Row{Key: "worktrees.rebase_prompt", Page: pageWorktrees, Label: FixConflictsNotPushed, Help: "Prompt for Fix Conflicts when the branch was never pushed (rebases).", AgentHelp: "Shown before starting; {ref} and {branch} are substituted.", Type: Text, Effect: AtOnce, change: neutral,
			get: func(s *core.State, _ string) string { return s.Settings.Freshness.RebaseAgentPromptText() },
			set: func(s *core.State, _, v string) (core.Command, error) {
				f := s.Settings.Freshness
				f.RebaseAgentPrompt = v
				if v == core.DefaultRebaseAgentPrompt {
					f.RebaseAgentPrompt = ""
				}
				return core.SetFreshnessSettings{Settings: f}, nil
			}},
		freshSwitch("worktrees.uncommitted_count", pageWorktrees, "Show the number of uncommitted files", "",
			func(f core.FreshnessSettings) bool { return !f.DirtyOff }, func(f *core.FreshnessSettings, b bool) { f.DirtyOff = !b }),
		freshSwitch("worktrees.uncommitted_hide_working", pageWorktrees, "Hide it while an agent is working", "",
			func(f core.FreshnessSettings) bool { return f.DirtyHideWorking }, func(f *core.FreshnessSettings, b bool) { f.DirtyHideWorking = b }),
		switchRow("worktrees.remove_in_background", pageWorktrees, "Delete its files in the background", "Moves removed worktrees aside first so removal finishes immediately.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.RemoveForeground },
			func(_ *core.State, b bool) core.Command { return core.SetRemoveSettings{Foreground: !b} }),
		switchRow("push.check_origin", pageWorktrees, "Check origin when Push opens", "Fetches origin in the background so \"origin moved\" is shown before pushing.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.PushNoCheck },
			func(s *core.State, b bool) core.Command { c := pushOf(s.Settings); c.NoCheck = !b; return c }),
		switchRow("push.reuse_connection", pageWorktrees, "Keep the connection to origin open", "Reuses one ssh connection for the check and push (1 minute).", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.PushNoReuse },
			func(s *core.State, b bool) core.Command { c := pushOf(s.Settings); c.NoReuse = !b; return c }),
		switchRow("push.show_output", pageWorktrees, "Always show git's output while pushing", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.PushShowOutput },
			func(s *core.State, b bool) core.Command { c := pushOf(s.Settings); c.ShowOutput = b; return c }),
		hideMerged,
		hideNoAgents,
		movedFrom(pagePulls, grouped("Spaces tree", freshSwitch("pull_requests.show_numbers", pageWorktrees, "Show pull request numbers", "The pull request's number beside its icon on a worktree's row in the Spaces tree.",
			func(f core.FreshnessSettings) bool { return f.ShowsPRNumbers() },
			func(f *core.FreshnessSettings, b bool) { f.PRNumbersOff = !b }))),
	}
}

func pushOf(st core.Settings) core.SetPushSettings {
	return core.SetPushSettings{NoCheck: st.PushNoCheck, NoReuse: st.PushNoReuse, ShowOutput: st.PushShowOutput}
}

var networkWords = map[core.NetworkMode]string{core.NetUnset: "ask", core.NetListed: "listed", core.NetNoLocal: "no-local", core.NetOpen: "open", core.NetHost: "host"}

const PresetNetworkLabel = "Each kind's preset"

func sandboxingRows() []Row {
	defaults := func(s *core.State) core.SetSandboxDefaults {
		sb := s.Sandboxing
		return core.SetSandboxDefaults{DefaultType: sb.DefaultType, UsualNetwork: sb.UsualNetwork, Engine: sb.Engine}
	}
	var types []Choice
	for _, t := range sandbox.KindsOnThisOS() {
		types = append(types, Choice{Value: t.Key(), Label: t.Name()})
	}
	var nets []Choice
	for _, m := range []core.NetworkMode{core.NetUnset, core.NetListed, core.NetNoLocal, core.NetOpen, core.NetHost} {
		label := sandbox.NetworkName(m)
		if m == core.NetUnset {
			label = PresetNetworkLabel
		}
		nets = append(nets, Choice{Value: networkWords[m], Label: label})
	}
	newSpaces := choiceRow("sandboxing.new_spaces_run_in", pageSandboxing, "New spaces run in", "", NewSpaces, ranked("vm", "docker", "mac", "none"),
		types,
		func(s *core.State) string { return s.Sandboxing.DefaultType.Key() },
		func(s *core.State, v string) core.Command {
			c := defaults(s)
			c.DefaultType, _ = core.SandboxTypeByKey(v)
			return c
		})
	newSpaces.AgentHelp = "Default sandbox for new spaces."
	return []Row{
		newSpaces,
		choiceRow("sandboxing.usual_network", pageSandboxing, "Usual network", "Preselected network when adding a sandbox to a new space; "+PresetNetworkLabel+": the kind's own, Internet and your Mac's ports in the Mac sandbox, Internet in Docker and a Private VM.", NewSpaces, ranked("listed", "ask", "no-local", "open", "host"),
			nets,
			func(s *core.State) string {
				return word(networkWords, s.Sandboxing.UsualNetwork, string(s.Sandboxing.UsualNetwork))
			},
			func(s *core.State, v string) core.Command {
				c := defaults(s)
				c.UsualNetwork = valueOf(networkWords, v)
				return c
			}),
	}
}

var cloneWords = map[core.CloneName]string{core.CloneRepo: "repo", core.CloneOwnerRepo: "owner-repo", core.CloneOwnerFolder: "owner/repo"}

func conciergeRows() []Row {
	r := switchRow("concierge.suggestions", pageConcierge, "Suggestions", core.SuggestionsHelp, AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.Suggestions.Off },
		func(_ *core.State, b bool) core.Command { return core.SetSuggestionsOff{Off: !b} })
	r.AgentHelp = "Everything bento brings up by itself: the Concierge's suggestions (its bubble beside its button), key tips, the keys intro, the star question and the pull request suggestion's balloon. Off turns off the switches of those that have their own (keymap.key_tips, github.star_ask, pull_requests.suggest), so one can be turned on again alone; on turns on again what off had turned off."
	return []Row{r}
}

func githubRows() []Row {
	var names []Choice
	for _, n := range core.CloneNames {
		names = append(names, Choice{Value: cloneWords[n], Label: n.Label()})
	}
	starAsk := switchRow("github.star_ask", pageGitHub, "Ask about a star", "Asks at most twice after two weeks of use; off never asks.", AtOnce, switchNeutral,
		func(st core.Settings) bool { return !st.StarAsk.Off },
		func(_ *core.State, b bool) core.Command { return core.SetStarAskOff{Off: !b} })
	starAsk.AgentHelp = "Asks for a star on ThreeDotsLabs/bento after work lands; Help › Star bento on GitHub… remains available."
	cloneName := choiceRow("github.clone_name", pageGitHub, "Name", "", AtOnce, choiceNeutral,
		names,
		func(s *core.State) string {
			return word(cloneWords, s.Settings.Clone.Name, string(s.Settings.Clone.Name))
		},
		func(s *core.State, v string) core.Command {
			return core.SetCloneSettings{Settings: core.CloneSettings{Folder: s.Settings.Clone.Folder, Name: valueOf(cloneWords, v)}}
		})
	cloneName.AgentHelp = "How cloned repository folders are named."
	return []Row{
		starAsk,
		switchRow("github.viewed_sync", pageGitHub, "Tick GitHub's Viewed box with your ✓", "Sync your reviewed checkmarks with GitHub's Viewed boxes in both directions.", AtOnce, onLooser,
			func(st core.Settings) bool { return st.ViewedSyncOn() },
			func(_ *core.State, b bool) core.Command { return core.SetViewedSync{On: b} }),
		{Key: "github.clone_folder", Page: pageGitHub, Label: "Where new clones go", Help: "The folder the Concierge clones a repository into for a link you paste.", Type: Text, Effect: AtOnce, change: neutral,
			get: func(s *core.State, _ string) string { return s.Settings.Clone.FolderOrDefault() },
			set: func(s *core.State, _, v string) (core.Command, error) {
				if v == core.DefaultCloneFolder {
					v = ""
				}
				return core.SetCloneSettings{Settings: core.CloneSettings{Folder: v, Name: s.Settings.Clone.Name}}, nil
			}},
		cloneName,
	}
}

func searchRows() []Row {
	return []Row{
		switchRow("search.read_sentences", pageSearch, "Read a typed sentence as a command", "Reads Search queries as commands with a local model in bento. The text isn't sent anywhere; a pull request or issue number is looked up on the space's code host.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.NoLocalCommands },
			func(s *core.State, b bool) core.Command {
				return core.SetLocalCommands{Off: !b, NoLog: s.Settings.NoCommandLog}
			}),
		switchRow("search.keep_log", pageSearch, "Keep the sentences in commands.jsonl", "Logs typed queries and interpretations to ~/Library/Logs/bento/commands.jsonl.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.NoCommandLog },
			func(s *core.State, b bool) core.Command {
				return core.SetLocalCommands{Off: s.Settings.NoLocalCommands, NoLog: !b}
			}),
	}
}

func usagePrefs(st core.Settings) core.SetUsagePrefs {
	p := core.SetUsagePrefs{
		Show: !st.UsageHidden, Compact: st.UsageCompact,
		Warn: cmp.Or(st.UsageWarn, core.UsageWarnDefault), Alert: cmp.Or(st.UsageAlert, core.UsageAlertDefault),
		Thresholds: !st.UsageAlertsOff, Pace: !st.UsagePaceOff, Reset: !st.UsageResetOff,
		Shares: st.UsageShares, SoundPath: st.SoundUsage,
	}
	return p
}

func usageRow(r Row, get func(core.Settings) string, apply func(*core.SetUsagePrefs, string) error) Row {
	r.Page, r.Effect = pageUsage, AtOnce
	r.get = func(s *core.State, _ string) string { return get(s.Settings) }
	r.set = func(s *core.State, _, v string) (core.Command, error) {
		p := usagePrefs(s.Settings)
		if err := apply(&p, v); err != nil {
			return nil, err
		}
		if p.Warn >= p.Alert {
			return nil, fmt.Errorf("the warning threshold (%d) must be below the alert threshold (%d)", p.Warn, p.Alert)
		}
		return p, nil
	}
	return r
}

func usageSwitch(key, label, help string, get func(core.Settings) bool, set func(*core.SetUsagePrefs, bool)) Row {
	return usageRow(Row{Key: key, Label: label, Help: help, Type: Switch, change: switchNeutral},
		func(st core.Settings) string { return strconv.FormatBool(get(st)) },
		func(p *core.SetUsagePrefs, v string) error {
			b, err := parseBool(v)
			if err != nil {
				return err
			}
			set(p, b)
			return nil
		})
}

func usagePercent(key, label, help string, get func(core.Settings) int, set func(*core.SetUsagePrefs, int)) Row {
	return usageRow(Row{Key: key, Label: label, Help: help, Type: Number, Min: 1, Max: 100, change: numberNeutral},
		func(st core.Settings) string { return strconv.Itoa(get(st)) },
		func(p *core.SetUsagePrefs, v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(v, "%")))
			if err != nil || n < 1 || n > 100 {
				return fmt.Errorf("%q is not a percentage between 1 and 100", v)
			}
			set(p, n)
			return nil
		})
}

func usageRows() []Row {
	compact := usageRow(Row{Key: "usage.compact", Label: "Status bar shows: all windows, or session and the tightest weekly", AgentHelp: "Show only the session window and the tightest weekly window in the status bar, instead of every window.", Type: OneOf,
		Choices: choices("false", "all windows", "true", "session and the tightest weekly"), change: choiceNeutral},
		func(st core.Settings) string { return strconv.FormatBool(st.UsageCompact) },
		func(p *core.SetUsagePrefs, v string) error {
			v, err := oneOf(v, []string{"false", "true"})
			p.Compact = v == "true"
			return err
		})
	pace := usageSwitch("usage.pace", "Alert when it will run out early", "",
		func(s core.Settings) bool { return !s.UsagePaceOff }, func(p *core.SetUsagePrefs, b bool) { p.Pace = b })
	pace.AgentHelp = "Alert when a window will likely fill before it resets: a week by its forecast, the 5-hour session by its current pace."
	alerts := usageSwitch("usage.alerts", "Alert when a limit fills up", "",
		func(s core.Settings) bool { return !s.UsageAlertsOff }, func(p *core.SetUsagePrefs, b bool) { p.Thresholds = b })
	alerts.AgentHelp = "Alert when crossing Warn or Alert thresholds, or reaching a limit."
	reset := usageSwitch("usage.reset", "Alert when it resets", "",
		func(s core.Settings) bool { return !s.UsageResetOff }, func(p *core.SetUsagePrefs, b bool) { p.Reset = b })
	reset.AgentHelp = "Alert when a window resets after a warning."
	return []Row{
		usageSwitch("usage.show", "Show usage in the status bar", "",
			func(s core.Settings) bool { return !s.UsageHidden }, func(p *core.SetUsagePrefs, b bool) { p.Show = b }),
		compact,
		usagePercent("usage.warn", "Warn at", "Turns the meter amber at this percentage.",
			func(s core.Settings) int { return cmp.Or(s.UsageWarn, core.UsageWarnDefault) }, func(p *core.SetUsagePrefs, n int) { p.Warn = n }),
		usagePercent("usage.alert", "Alert at", "Turns the meter red and alerts at this percentage.",
			func(s core.Settings) int { return cmp.Or(s.UsageAlert, core.UsageAlertDefault) }, func(p *core.SetUsagePrefs, n int) { p.Alert = n }),
		alerts,
		pace,
		reset,
		usageRow(Row{Key: "usage.sound", Label: "Usage sound", AgentHelp: "Audio file played with a usage alert; empty for the built-in.", Type: File, change: file},
			func(st core.Settings) string { return st.SoundUsage },
			func(p *core.SetUsagePrefs, v string) error { p.SoundPath = v; return nil }),
		usageSwitch("usage.shares", "Show each agent's share of the week", "Shown in the Agents and Spaces tool windows.",
			func(s core.Settings) bool { return s.UsageShares }, func(p *core.SetUsagePrefs, b bool) { p.Shares = b }),
	}
}
