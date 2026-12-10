package appsettings

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
	out := []Row{
		editorChoice("editor.open_in", "Open files in", "Whether a file opens in the preview tab, replaced by the next, or in a tab of its own.",
			choices("preview", "Preview tab", "new_tab", "New tab"),
			func(e core.EditorSettings) string {
				if e.OpenInNewTab {
					return "new_tab"
				}
				return "preview"
			},
			func(e *core.EditorSettings, v string) { e.OpenInNewTab = v == "new_tab" }),
		editorChoice("editor.autosave", "Autosave", "When the editor saves by itself.", autosaveChoices(),
			func(e core.EditorSettings) string { return cmp.Or(e.Autosave, "default") },
			func(e *core.EditorSettings, v string) {
				if v == "default" {
					v = core.AutosaveDefault
				}
				e.Autosave = v
			}),
		editorSwitch("editor.hide_unsaved_dot", "Hide the unsaved dot on tabs", "Tabs don't mark a file not saved yet.", switchNeutral,
			func(e core.EditorSettings) bool { return e.NoModifiedMark }, func(e *core.EditorSettings, b bool) { e.NoModifiedMark = b }),
		editorText("editor.font_size", "Font size (points)", "Text size of the editor in points (8–32); empty to follow the diff's.", Number, numberNeutral,
			func(e core.EditorSettings) string { return sizeText(e.FontSize) },
			func(e *core.EditorSettings, v string) (err error) {
				e.FontSize, _, err = number(v, "pt", core.MinTerminalFontSize, core.MaxTerminalFontSize)
				return err
			}),
		editorChoice("editor.weight", "Weight", "Weight preset of the editor's text.", choices("Light", "Light", "Regular", "Regular", "Medium", "Medium"),
			func(e core.EditorSettings) string { return cmp.Or(e.FontWeight, "Regular") },
			func(e *core.EditorSettings, v string) {
				if v == "Regular" {
					v = ""
				}
				e.FontWeight = v
			}),
		editorChoice("editor.soft_wrap", "Soft wrap", "Which files wrap long lines: none, the ones matching the patterns, or all.",
			choices("off", "Off", "matching", "Files matching", "all", "All files"),
			func(e core.EditorSettings) string { return cmp.Or(e.WrapMode(), "matching") },
			func(e *core.EditorSettings, v string) {
				if v == "matching" {
					v = core.WrapMatching
				}
				e.Wrap, e.SoftWrap = v, false
			}),
		editorText("editor.wrap_patterns", "Files matching", "The names soft wrap's Files matching wraps, separated by semicolons.", Text, neutral,
			func(e core.EditorSettings) string { return strings.Join(e.WrapPatternList(), "; ") },
			func(e *core.EditorSettings, v string) error {
				e.WrapPatterns = v
				if slices.Equal(e.WrapPatternList(), (core.EditorSettings{}).WrapPatternList()) {
					e.WrapPatterns = ""
				}
				return nil
			}),
		editorSwitch("editor.wrap_indent", "Indent wrapped rows under the text", "A wrapped row starts under its line's text, not at the edge.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.WrapNoIndent }, func(e *core.EditorSettings, b bool) { e.WrapNoIndent = !b }),
		editorSwitch("editor.word_count", "Show the word count of Markdown and text files", "The status bar counts the file's words, and the selection's.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.NoWordCount }, func(e *core.EditorSettings, b bool) { e.NoWordCount = !b }),
		editorChoice("markdown.opens_in", "Opens in", "The layout a Markdown file opens in.",
			choices(core.MDRendered, "Rendered", core.MDSplit, "Split", core.MDSource, "Source"),
			func(e core.EditorSettings) string { return e.MarkdownOpensIn() },
			func(e *core.EditorSettings, v string) {
				if v == core.MDRendered {
					v = ""
				}
				e.MarkdownView = v
			}),
		editorChoice("markdown.face", "Rendered text", "The typeface Markdown files are rendered in: quiet (the interface's font), book (Literata, a serif) or writer (IBM Plex Sans with IBM Plex Mono, flat headings).",
			choices(core.MDFaceQuiet, "Quiet", core.MDFaceBook, "Book", core.MDFaceWriter, "Writer"),
			func(e core.EditorSettings) string { return e.MDFace() },
			func(e *core.EditorSettings, v string) { e.MarkdownFace = v }),
		editorText("markdown.size", "Size of Rendered text (pixels)", "Text size of rendered Markdown files in pixels: auto follows the display (16 on a laptop, 18 on a large display), auto+1 or auto-1 steps from that, a number (12–32) is one size on every display.", Text, neutral,
			markdownSizeText, setMarkdownSize),
		editorChoice("markdown.width", "Line width", "How long a line of rendered Markdown gets: narrow (about 72 characters), medium (80), wide (93) or full (the pane).",
			choices(core.MDWidthNarrow, "Narrow", core.MDWidthMedium, "Medium", core.MDWidthWide, "Wide", core.MDWidthFull, "Full"),
			func(e core.EditorSettings) string { return e.MDWidth() },
			func(e *core.EditorSettings, v string) {
				e.MarkdownWidth, e.MarkdownFullWidth = v, false
			}),
		editorSwitch("markdown.outline", "Show the outline", "Show a document's headings (its outline) beside it when the pane has the room.", switchNeutral,
			func(e core.EditorSettings) bool { return e.MDOutline() }, func(e *core.EditorSettings, b bool) { e.MarkdownNoOutline = !b }),
		editorSwitch("markdown.images", "Show images from the worktree", "Rendered Markdown draws the worktree's images.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoImages }, func(e *core.EditorSettings, b bool) { e.MarkdownNoImages = !b }),
		editorSwitch("markdown.remote_images", "Fetch and show images from the web", "Opening a document or a diff asks the servers its images are on.", onLooser,
			func(e core.EditorSettings) bool { return !e.MarkdownNoRemoteImages }, func(e *core.EditorSettings, b bool) { e.MarkdownNoRemoteImages = !b }),
		editorSwitch("markdown.source_styles", "Style bold, italic and strikethrough in source", "Markdown's source sets its marked words in their faces.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownPlainSource }, func(e *core.EditorSettings, b bool) { e.MarkdownPlainSource = !b }),
		editorSwitch("markdown.smart_lists", "Smart lists", "Return in a list starts the next item.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoSmartLists }, func(e *core.EditorSettings, b bool) { e.MarkdownNoSmartLists = !b }),
		editorSwitch("markdown.renumber", "Renumber the items after a new one", "A numbered list counts on after an item is added.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoRenumber }, func(e *core.EditorSettings, b bool) { e.MarkdownNoRenumber = !b }),
		editorSwitch("markdown.close_pairs", "Close [ ( and \" with their other half", "Typing one adds the other, or wraps the selection.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoBracketPair }, func(e *core.EditorSettings, b bool) { e.MarkdownNoBracketPair = !b }),
		editorSwitch("markdown.wrap_selection", "Typing * _ ` ~ over a selection wraps it", "A marker typed over a selection goes on both sides of it.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoWrapSelection }, func(e *core.EditorSettings, b bool) { e.MarkdownNoWrapSelection = !b }),
		editorSwitch("markdown.paste_link", "A pasted address over a selection links it", "Pasting a web address over a selection makes the selection a link to it.", switchNeutral,
			func(e core.EditorSettings) bool { return !e.MarkdownNoPasteLink }, func(e *core.EditorSettings, b bool) { e.MarkdownNoPasteLink = !b }),
		editorSwitch("editor.inline_blame", "Show who last changed the caret's line", "Author and age of the caret's line, in grey after the line.", switchNeutral,
			func(e core.EditorSettings) bool { return e.InlineBlame }, func(e *core.EditorSettings, b bool) { e.InlineBlame = b }),
		editorSwitch("editor.usages_popup", "Usages in a popup at the caret", "Usages open in a popup at the caret instead of the Find window.", switchNeutral,
			func(e core.EditorSettings) bool { return e.UsagesPopup }, func(e *core.EditorSettings, b bool) { e.UsagesPopup = b }),
		editorSwitch("editor.find_panel", "Find in Files opens in the Find window", "⇧⌘F puts the keyboard in the Find window's query instead of opening the dialog.", switchNeutral,
			func(e core.EditorSettings) bool { return e.FindPanel }, func(e *core.EditorSettings, b bool) { e.FindPanel = b }),
	}
	for _, l := range lang.ServerGroups() {
		out = append(out, editorSwitch("editor.language_servers."+l.ID, ServerRowLabel(l),
			"bento runs "+lang.TitleOf(l.Server)+" for "+lang.GroupName(l)+"'s ⌘B, implementations and usages, and offers to install it.", onLooser,
			func(e core.EditorSettings) bool { return lang.ServerOn(e.Servers, l) },
			func(e *core.EditorSettings, b bool) {
				e.Servers = lang.SetServerOn(e.Servers, l, b)
			}))
	}
	return append(out,
		editorSwitch("editor.vim", "Vim motions", "Normal, insert and visual modes in the editor.", switchNeutral,
			func(e core.EditorSettings) bool { return e.Vim }, func(e *core.EditorSettings, b bool) { e.Vim = b }),
		editorSwitch("editor.vim_yanks_only", "Only yanks go to the clipboard", "Only Vim's yanks go to the macOS clipboard; its deletes stay in the unnamed register.", switchNeutral,
			func(e core.EditorSettings) bool { return e.VimYanksOnly }, func(e *core.EditorSettings, b bool) { e.VimYanksOnly = b }),
		editorSwitch("editor.vim_hints_off", "Hide the key hints after g, z and operators", "Vim shows no hints of the keys that can follow.", switchNeutral,
			func(e core.EditorSettings) bool { return e.VimHintsOff }, func(e *core.EditorSettings, b bool) { e.VimHintsOff = b }),
	)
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
		{Key: "diff.font_size", Page: pageDiff, Label: "Font size (points)", Help: "Text size of every diff in points (8–32); empty to follow the terminal's.", Type: Number, Min: core.MinTerminalFontSize, Max: core.MaxTerminalFontSize, Effect: AtOnce, change: numberNeutral,
			get: func(s *core.State, _ string) string { return sizeText(s.Settings.DiffFontSize) },
			set: func(_ *core.State, _, v string) (core.Command, error) {
				n, _, err := number(v, "pt", core.MinTerminalFontSize, core.MaxTerminalFontSize)
				if err != nil {
					return nil, err
				}
				return core.SetDiffFontSize{Size: n}, nil
			}},
		switchRow("diff.soft_wrap", pageDiff, "Soft-wrap long lines", "Every diff wraps its long lines.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.DiffWrap },
			func(_ *core.State, b bool) core.Command { return core.SetDiffWrap{On: b} }),
		choiceRow("diff.live_changes", pageDiff, "Highlight live changes", "How lines an agent adds while a diff is open are marked.", AtOnce, choiceNeutral,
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
	out := []Row{
		choiceRow("review.group", pageReview, "Group by importance", "When diffs are grouped by importance: never, always, or above review.group_above files.", AtOnce, choiceNeutral,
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
			}),
		{Key: "review.group_above", Page: pageReview, Label: "Group by importance", Help: "File count above which diffs are grouped by importance.", Type: Number, Min: 1, Max: 10000, Effect: AtOnce, change: numberNeutral,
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
		switchRow("review.fold", pageReview, "Fold files that need no review", "Files that need no review fold into No review needed; off, they stay in place, dimmed and tagged.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.Review.KeepInPlace },
			func(_ *core.State, b bool) core.Command { return core.SetReviewKeepInPlace{On: !b} }),
		switchRow("review.count_folded_reviewed", pageReview, "Count folded files as reviewed", "Folded files count as reviewed.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.Review.FoldedNotReviewed },
			func(_ *core.State, b bool) core.Command { return core.SetReviewCountFolded{On: b} }),
	}
	for _, rule := range review.Rules {
		out = append(out, Row{Key: "review.rules." + string(rule), Page: pageReview, Label: rule.Label(),
			Help: "What the rule does with " + strings.ToLower(rule.Label()) + ": fold, lower its score (lower, or lower -5), or off.", Type: OneOf,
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
		out = append(out, switchRow("review.signals."+string(sig), pageReview, label, "Whether "+strings.ToLower(label)+" adds to a file's score.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.Review.SignalOn(string(sig)) },
			func(_ *core.State, b bool) core.Command { return core.SetReviewSignal{Signal: string(sig), On: b} }))
	}
	out = append(out,
		switchRow("review.channels", pageReview, "Deliver through Claude Code channels", "Review comments reach agents started as plain claude through Claude Code's channel API, which starts them with a --dangerously- flag.", NewAgents, onLooser,
			func(st core.Settings) bool { return st.Channels },
			func(_ *core.State, b bool) core.Command { return core.SetChannels{On: b} }))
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
	return []Row{
		prSwitch("notifications.pull_requests", "Notify me about my pull requests", "Tell the user about the pull requests they opened: comments, reviews, failed checks. The switches below pick the kinds.",
			func(c core.SetPRNotify) bool { return c.On }, func(c *core.SetPRNotify, b bool) { c.On = b }),
		prSwitch("notifications.pull_requests.comments", "Comments", "Comments and reviews with text by someone else.",
			func(c core.SetPRNotify) bool { return c.Comments }, func(c *core.SetPRNotify, b bool) { c.Comments = b }),
		prSwitch("notifications.pull_requests.bots", "Also from bots", "Also comments by accounts GitHub marks as bots (Codecov, Copilot).",
			func(c core.SetPRNotify) bool { return c.Bots }, func(c *core.SetPRNotify, b bool) { c.Bots = b }),
		prSwitch("notifications.pull_requests.reviews", "Reviews", "Approved or changes requested, and merged or closed by someone else.",
			func(c core.SetPRNotify) bool { return c.Reviews }, func(c *core.SetPRNotify, b bool) { c.Reviews = b }),
		prSwitch("notifications.pull_requests.checks", "Checks failed on the branch", "The first failed check that blocks the merge, once per push.",
			func(c core.SetPRNotify) bool { return c.Checks }, func(c *core.SetPRNotify, b bool) { c.Checks = b }),
		prSwitch("notifications.pull_requests.weak_checks", "Also checks that do not block the merge", "Also failed checks that are not required.",
			func(c core.SetPRNotify) bool { return c.WeakChecks }, func(c *core.SetPRNotify, b bool) { c.WeakChecks = b }),
		prSwitch("notifications.pull_requests.checks_pass", "Checks passed on the branch", "Tell once per push when every check finished and none that blocks the merge failed.",
			func(c core.SetPRNotify) bool { return c.ChecksPass }, func(c *core.SetPRNotify, b bool) { c.ChecksPass = b }),
		prSwitch("notifications.pull_requests.after_merge", "Checks failed after the merge", "Follow the merge commit's checks on the base branch for an hour and tell a failure.",
			func(c core.SetPRNotify) bool { return c.AfterMerge }, func(c *core.SetPRNotify, b bool) { c.AfterMerge = b }),
		prSwitch("notifications.pull_requests.after_merge_pass", "Also when they all pass", "Also tell when the merge commit's checks all pass.",
			func(c core.SetPRNotify) bool { return c.AfterMergePass }, func(c *core.SetPRNotify, b bool) { c.AfterMergePass = b }),
		prSwitch("notifications.pull_requests.after_push", "Checks after a push to the default branch", "Follow the checks of a commit the user pushed straight onto the default branch for an hour: tell a failure, and when they all pass.",
			func(c core.SetPRNotify) bool { return c.AfterPush }, func(c *core.SetPRNotify, b bool) { c.AfterPush = b }),
		prSwitch("notifications.pull_requests.review_requests", "Review requested from you", "Tell when the user's review is requested on someone else's pull request.",
			func(c core.SetPRNotify) bool { return c.ReviewRequests }, func(c *core.SetPRNotify, b bool) { c.ReviewRequests = b }),
		freshChoice("pull_requests.suggest", pagePulls, "Suggest a pull request after a push", "How bento suggests opening a pull request once a push is over.",
			choices("balloon", "Balloon and mark", "mark", "Mark only", "off", "Off"),
			func(f core.FreshnessSettings) string { return word(prSuggestWords, f.PRSuggest, string(f.PRSuggest)) },
			func(f *core.FreshnessSettings, v string) { f.PRSuggest = valueOf(prSuggestWords, v) }),
	}
}

var prSuggestWords = map[core.PRSuggestMode]string{core.PRSuggestBalloon: "balloon", core.PRSuggestMark: "mark", core.PRSuggestOff: "off"}

var behindWords = map[core.BehindMode]string{core.BehindNever: "never", core.BehindAbove: "above", core.BehindAlways: "always"}

var mergedWords = map[core.MergedMode]string{core.MergedDim: "dim", core.MergedLeave: "leave"}

const (
	GroupFixConflictsPushed    = "Fix Conflicts: a branch on origin"
	GroupFixConflictsNotPushed = "Fix Conflicts: a branch never pushed"
)

func worktreeRows() []Row {
	return []Row{
		freshChoice("worktrees.behind", pageWorktrees, "Show how far behind", "When a worktree's row counts the commits it is behind the default branch: never, always, or from worktrees.behind_above commits.",
			choices("never", "Never", "above", "From a number of commits", "always", "Always"),
			func(f core.FreshnessSettings) string { return word(behindWords, f.Behind, string(f.Behind)) },
			func(f *core.FreshnessSettings, v string) { f.Behind = valueOf(behindWords, v) }),
		{Key: "worktrees.behind_above", Page: pageWorktrees, Label: "Show how far behind", Help: "The commit count from which a worktree's row says how far behind it is.", Type: Number, Min: 1, Max: 10000, Effect: AtOnce, change: numberNeutral,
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
		freshSwitch("worktrees.show_ahead", pageWorktrees, "Show the branch's own commits too (↑5 ↓12)", "A worktree's row counts its own commits beside how far behind it is.",
			func(f core.FreshnessSettings) bool { return f.ShowAhead }, func(f *core.FreshnessSettings, b bool) { f.ShowAhead = b }),
		freshChoice("worktrees.merged", pageWorktrees, "Merged worktrees", "How the Spaces tree draws a merged worktree.",
			choices("dim", "Dim them, with the merged icon", "leave", "Leave them as they are"),
			func(f core.FreshnessSettings) string { return word(mergedWords, f.Merged, string(f.Merged)) },
			func(f *core.FreshnessSettings, v string) { f.Merged = valueOf(mergedWords, v) }),
		switchRow("worktrees.last_place", pageWorktrees, core.LastPlaceLabel, "The new worktree sheet's place starts where the space's last start from the sheet went. Off: on the space's New worktrees on, every time. Agents' create_worktrees reads New worktrees on either way.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.LastPlaceOff }, func(_ *core.State, b bool) core.Command { return core.SetLastPlace{On: b} }),
		freshSwitch("worktrees.fetch_main", pageWorktrees, "Fetch the default branch in the background", "Every 10 minutes while the window has focus: one branch, no tags, never asks for a password.",
			func(f core.FreshnessSettings) bool { return !f.FetchOff }, func(f *core.FreshnessSettings, b bool) { f.FetchOff = !b }),
		grouped(GroupFixConflictsPushed, Row{Key: "worktrees.merge_prompt", Page: pageWorktrees, Label: "Prompt", Help: "What Fix Conflicts with claude… gives the agent it opens when the branch is on origin already: it merges, so nothing pushed is rewritten. Shown before anything starts; {ref} and {branch} are filled in.", Type: Text, Effect: AtOnce, change: neutral,
			get: func(s *core.State, _ string) string { return s.Settings.Freshness.MergeAgentPromptText() },
			set: func(s *core.State, _, v string) (core.Command, error) {
				f := s.Settings.Freshness
				f.MergeAgentPrompt = v
				if v == core.DefaultMergeAgentPrompt {
					f.MergeAgentPrompt = ""
				}
				return core.SetFreshnessSettings{Settings: f}, nil
			}}),
		grouped(GroupFixConflictsNotPushed, Row{Key: "worktrees.rebase_prompt", Page: pageWorktrees, Label: "Prompt", Help: "What Fix Conflicts with claude… gives the agent it opens when the branch's commits were never pushed: they go on top of the new ones. Shown before anything starts; {ref} and {branch} are filled in.", Type: Text, Effect: AtOnce, change: neutral,
			get: func(s *core.State, _ string) string { return s.Settings.Freshness.RebaseAgentPromptText() },
			set: func(s *core.State, _, v string) (core.Command, error) {
				f := s.Settings.Freshness
				f.RebaseAgentPrompt = v
				if v == core.DefaultRebaseAgentPrompt {
					f.RebaseAgentPrompt = ""
				}
				return core.SetFreshnessSettings{Settings: f}, nil
			}}),
		freshSwitch("worktrees.uncommitted_count", pageWorktrees, "Show the number of uncommitted files", "The Spaces tree counts each worktree's files not committed.",
			func(f core.FreshnessSettings) bool { return !f.DirtyOff }, func(f *core.FreshnessSettings, b bool) { f.DirtyOff = !b }),
		freshSwitch("worktrees.uncommitted_hide_working", pageWorktrees, "Hide it while an agent is working", "The count waits while an agent works there.",
			func(f core.FreshnessSettings) bool { return f.DirtyHideWorking }, func(f *core.FreshnessSettings, b bool) { f.DirtyHideWorking = b }),
		switchRow("worktrees.remove_in_background", pageWorktrees, "Delete its files in the background", "A removed worktree's checkout is moved aside first and deleted behind, so removing takes the same time whatever its size.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.RemoveForeground },
			func(_ *core.State, b bool) core.Command { return core.SetRemoveSettings{Foreground: !b} }),
		switchRow("push.check_origin", pageWorktrees, "Check origin when Push opens", "The Push dialog fetches origin as it opens, so \"origin moved\" is known before the push; the commits show without waiting for it.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.PushNoCheck },
			func(s *core.State, b bool) core.Command { c := pushOf(s.Settings); c.NoCheck = !b; return c }),
		switchRow("push.reuse_connection", pageWorktrees, "Keep the connection to origin open", "For a minute: one ssh connection serves the check and the push.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.PushNoReuse },
			func(s *core.State, b bool) core.Command { c := pushOf(s.Settings); c.NoReuse = !b; return c }),
		switchRow("push.show_output", pageWorktrees, "Always show git's output while pushing", "A push shows what git prints.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.PushShowOutput },
			func(s *core.State, b bool) core.Command { c := pushOf(s.Settings); c.ShowOutput = b; return c }),
		grouped("Spaces tree", switchRow("spaces.hide_merged", pageWorktrees, "Hide merged worktrees", "Put merged worktrees under each space's Hidden row in the Spaces tree.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.Freshness.HideMerged },
			func(_ *core.State, b bool) core.Command { return core.SetHideMergedWorktrees{On: b} })),
		grouped("Spaces tree", switchRow("spaces.hide_no_agents", pageWorktrees, "Hide worktrees without agents", "Put worktrees without agents under each space's Hidden row in the Spaces tree.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.Freshness.HideNoAgents },
			func(_ *core.State, b bool) core.Command { return core.SetHideIdleWorktrees{On: b} })),
		movedFrom(pagePulls, grouped("Spaces tree", freshChoice("pull_requests.badge", pageWorktrees, "Pull request badge", "What a worktree's row in the Spaces tree says about its pull request.",
			choices("numbers", "Icon, number and every mark", "slim", "Icon and the most urgent mark"),
			func(f core.FreshnessSettings) string {
				if f.PRSlim {
					return "slim"
				}
				return "numbers"
			},
			func(f *core.FreshnessSettings, v string) { f.PRSlim = v == "slim" }))),
	}
}

func pushOf(st core.Settings) core.SetPushSettings {
	return core.SetPushSettings{NoCheck: st.PushNoCheck, NoReuse: st.PushNoReuse, ShowOutput: st.PushShowOutput}
}

var networkWords = map[core.NetworkMode]string{core.NetUnset: "ask", core.NetNoLocal: "no-local", core.NetOpen: "open", core.NetHost: "host"}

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
	for _, m := range []core.NetworkMode{core.NetUnset, core.NetOpen, core.NetNoLocal, core.NetHost} {
		label := sandbox.NetworkName(m)
		if m == core.NetUnset {
			label = "Ask every time"
		}
		nets = append(nets, Choice{Value: networkWords[m], Label: label})
	}
	return []Row{
		choiceRow("sandboxing.new_spaces_run_in", pageSandboxing, "New spaces run in", "Where a new space's agents run until it says otherwise: on your Mac, in the Mac sandbox, in Docker or in a Private VM.", NewSpaces, ranked("vm", "docker", "mac", "none"),
			types,
			func(s *core.State) string { return s.Sandboxing.DefaultType.Key() },
			func(s *core.State, v string) core.Command {
				c := defaults(s)
				c.DefaultType, _ = core.SandboxTypeByKey(v)
				return c
			}),
		choiceRow("sandboxing.usual_network", pageSandboxing, "My usual network choice", "The network preselected when you pick a sandbox for a new space; ask, nothing is.", NewSpaces, ranked("ask", "no-local", "open", "host"),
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

func githubRows() []Row {
	var names []Choice
	for _, n := range core.CloneNames {
		names = append(names, Choice{Value: cloneWords[n], Label: n.Label()})
	}
	return []Row{
		switchRow("github.star_ask", pageGitHub, "Ask about a star", "Once you've used bento for two weeks, it asks at most twice for a star on ThreeDotsLabs/bento, after work lands. Off, it never asks; Help › Star bento on GitHub… stays.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.StarAsk.Off },
			func(_ *core.State, b bool) core.Command { return core.SetStarAskOff{Off: !b} }),
		switchRow("github.viewed_sync", pageGitHub, "Tick GitHub's Viewed box with your ✓", "Your ✓ on a pull request's file ticks its Viewed box on github.com, and the box there your ✓: your own state on GitHub.", AtOnce, onLooser,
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
		choiceRow("github.clone_name", pageGitHub, "Name", "How a clone's folder is named: the repository's name, owner-repo, or a folder per owner.", AtOnce, choiceNeutral,
			names,
			func(s *core.State) string {
				return word(cloneWords, s.Settings.Clone.Name, string(s.Settings.Clone.Name))
			},
			func(s *core.State, v string) core.Command {
				return core.SetCloneSettings{Settings: core.CloneSettings{Folder: s.Settings.Clone.Folder, Name: valueOf(cloneWords, v)}}
			}),
	}
}

func searchRows() []Row {
	return []Row{
		switchRow("search.read_sentences", pageSearch, "Read a typed sentence as a command", "A model inside bento reads a sentence typed into Search Everywhere as a command, shown before it runs; nothing leaves this Mac.", AtOnce, switchNeutral,
			func(st core.Settings) bool { return !st.NoLocalCommands },
			func(s *core.State, b bool) core.Command {
				return core.SetLocalCommands{Off: !b, NoLog: s.Settings.NoCommandLog}
			}),
		switchRow("search.keep_log", pageSearch, "Keep the sentences in commands.jsonl", "What was typed and how it was read is kept in ~/Library/Logs/bento/commands.jsonl, on this Mac.", AtOnce, switchNeutral,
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
	compact := usageRow(Row{Key: "usage.compact", Label: "Status bar shows: all windows, or session and the tightest weekly", Help: "Show only the session window and the tightest weekly window in the status bar, instead of every window.", Type: OneOf,
		Choices: choices("false", "all windows", "true", "session and the tightest weekly"), change: choiceNeutral},
		func(st core.Settings) string { return strconv.FormatBool(st.UsageCompact) },
		func(p *core.SetUsagePrefs, v string) error {
			v, err := oneOf(v, []string{"false", "true"})
			p.Compact = v == "true"
			return err
		})
	return []Row{
		usageSwitch("usage.show", "Show usage in the status bar", "Show the plan's usage meters in the status bar.",
			func(s core.Settings) bool { return !s.UsageHidden }, func(p *core.SetUsagePrefs, b bool) { p.Show = b }),
		compact,
		usagePercent("usage.warn", "Warn at", "Percentage at which a meter turns amber.",
			func(s core.Settings) int { return cmp.Or(s.UsageWarn, core.UsageWarnDefault) }, func(p *core.SetUsagePrefs, n int) { p.Warn = n }),
		usagePercent("usage.alert", "Alert at", "Percentage at which a meter turns red and the app alerts.",
			func(s core.Settings) int { return cmp.Or(s.UsageAlert, core.UsageAlertDefault) }, func(p *core.SetUsagePrefs, n int) { p.Alert = n }),
		usageSwitch("usage.alerts", "When a threshold is crossed, and when a limit is reached", "Alert when a limit crosses the thresholds.",
			func(s core.Settings) bool { return !s.UsageAlertsOff }, func(p *core.SetUsagePrefs, b bool) { p.Thresholds = b }),
		usageSwitch("usage.pace", "When a window will likely be full before it resets", "Alert when a window will likely be full before it resets: a week by its forecast (the day it is likely full), the 5-hour session at its current pace.",
			func(s core.Settings) bool { return !s.UsagePaceOff }, func(p *core.SetUsagePrefs, b bool) { p.Pace = b }),
		usageSwitch("usage.reset", "When a window resets after a warning", "Alert when a window resets after a warning.",
			func(s core.Settings) bool { return !s.UsageResetOff }, func(p *core.SetUsagePrefs, b bool) { p.Reset = b }),
		usageRow(Row{Key: "usage.sound", Label: "Usage sound", Help: "The file played with a usage alert; empty for the built-in.", Type: File, change: file},
			func(st core.Settings) string { return st.SoundUsage },
			func(p *core.SetUsagePrefs, v string) error { p.SoundPath = v; return nil }),
		usageSwitch("usage.shares", "Show each agent's share of the week", "Estimate each agent's share of the week's usage, in the Agents and Spaces tool windows.",
			func(s core.Settings) bool { return s.UsageShares }, func(p *core.SetUsagePrefs, b bool) { p.Shares = b }),
	}
}
