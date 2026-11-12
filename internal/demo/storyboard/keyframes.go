package storyboard

import (
	"time"

	"gioui.org/f32"

	"github.com/ThreeDotsLabs/bento/internal/core"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

func bar1a(at time.Duration) Bar {
	return Bar{Chapter: 1, Chapters: 2, Step: "1a By hand", Elapsed: at, Length: 40 * time.Second}
}

var Keyframes = []Keyframe{
	{
		Name: "first-window", Mock: "m01", Shows: "The first window: bento's icon, See How It Works.",
		Spec:  Spec{Read: []Read{{Target: scene.Label("btn:see-how-it-works"), Px: 40}, {Target: scene.Label("btn:skip-to-own-folder"), Px: 24}}, Empty: 0.98},
		First: true,
	},
	{
		Name: "pull-out", Mock: "m02", Shows: "The camera pulls out: your empty bento beside the demo's acme-shop.",
		Spec:  Spec{Read: []Read{{Target: scene.Label("btn:exit-demo"), Px: 40}}, Empty: 0.85},
		Seeds: []Seed{acmeShop, windows("spaces")},
		Look:  ui.Hidden,
		Pull:  0.4,
		Bar:   bar1a(0),
	},
	{
		Name: "by-hand", Mock: "m03", Shows: "By hand: acme-shop's pull requests, #41 first.",
		Spec:   Spec{Read: []Read{{Target: scene.Label("pr:41"), Px: 80}, {Target: scene.Label("pr:46"), Px: 80}}, Empty: 0.55},
		Seeds:  []Seed{acmeShop, windows("pulls"), wideSide, prList("main")},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("pr:41")}, Context: append([]scene.Target{scene.Prefixed("toolwindow:pull requests")}, prRows...)},
		Stop: &Stop{Head: "By hand.", Line: "One pull request, its own worktree.", Anchor: scene.Label("pr:41"),
			At: [2]f32.Point{pt(40, 2), pt(432, 52)}, Watch: prRows},
		Hand: Hand{Shown: true, On: scene.Label("pr:41"), Off: pt(20, 8)},
		Bar:  bar1a(2 * time.Second),
	},
	{
		Name: "menu-41", Mock: "m04", Shows: "#41's menu: Open in Worktree.",
		Spec:   Spec{Read: []Read{{Target: scene.Label("menu:pr-checkout"), Px: 48}}, Empty: 0.55},
		Seeds:  []Seed{acmeShop, windows("pulls"), wideSide, prList("main")},
		UI:     []scene.Step{scene.Click{Target: scene.Label("pr:41"), Right: true, X: 0.92}, scene.Hover{Target: scene.Label("menu:pr-checkout")}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("menu:pr-checkout")}, Context: append([]scene.Target{scene.Prefixed("toolwindow:pull requests"), scene.Label("menu:pr-open"), scene.Label("menu:pr-copy-url")}, prRows...)},
		Hand:   Hand{Shown: true, On: scene.Label("menu:pr-checkout"), Off: pt(-10, 4)},
		Bar:    bar1a(5 * time.Second),
	},
	{
		Name: "prompt-41", Mock: "m05", Shows: "claude in #41's own worktree; the hand types the prompt.",
		Spec:   Spec{Read: []Read{{Target: scene.Prefixed("term-input:"), Px: 60}}, Words: []string{PromptByHand}},
		Seeds:  []Seed{acmeShop, windows("pulls"), worktreeFor("fix-cart-rounding", 41)},
		Terms:  []Term{{Of: "fix-cart-rounding", Lines: Welcome(cwdOf("fix-cart-rounding")), Box: true, Input: PromptByHand}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Prefixed("term-input:")}, Context: []scene.Target{scene.Label("tabs"), scene.Prefixed("term:")}},
		Hand:   Hand{Shown: true, On: scene.Prefixed("term-input:"), Off: pt(-260, 10)},
		Bar:    Bar{Chapter: 1, Chapters: 2, Step: "1a By hand", Elapsed: 8 * time.Second, Length: 40 * time.Second, Keycap: "Return"},
	},
	{
		Name: "comment-card", Mock: "m06", Shows: "claude asks before it posts: the comment as GitHub will show it.",
		Spec: Spec{Read: []Read{{Target: scene.Around("card:", ":approve"), Px: 48}}},
		Seeds: []Seed{acmeShop, windows("pulls"), worktreeFor("fix-cart-rounding", 41), titled("fix-cart-rounding", "Review PR #41", core.Working),
			commentCard("fix-cart-rounding", 41, Comment41), largeCard("fix-cart-rounding")},
		Terms:  []Term{{Of: "fix-cart-rounding", Lines: claude41, New: len(claude41) - len(claude41Before), Box: true}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("sheet:approval")}, Context: []scene.Target{scene.Label("tabs"), scene.Label("sheet:approval:scrim")}},
		Hand:   Hand{Shown: true, On: scene.Around("card:", ":approve"), Off: pt(-6, -36)},
		Bar:    bar1a(11 * time.Second),
	},
	{
		Name: "comment-41", Mock: "m07", Shows: "The comment is on #41, in bento's view of the pull request.",
		Spec: Spec{Read: []Read{{Target: scene.Label("pr-tab:41"), Px: 40}}},
		Seeds: []Seed{acmeShop, windows("pulls"), worktreeFor("fix-cart-rounding", 41), titled("fix-cart-rounding", "Review PR #41", core.Working),
			commentCard("fix-cart-rounding", 41, Comment41), commented("fix-cart-rounding", 41, Comment41), statusOf("fix-cart-rounding", core.Done),
			prTab("fix-cart-rounding", 41)},
		Terms:  []Term{{Of: "fix-cart-rounding", Lines: claude41Done, Box: true}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("pr-tab:41")}, Context: []scene.Target{scene.Label("tabs"), scene.Prefixed("toolwindow:pull requests"), scene.Label("pr-tab:41"), scene.Label("field:pr-comment")}},
		Bar:    bar1a(13 * time.Second),
	},
	{
		Name: "menu-42", Mock: "m08", Shows: "#42 the same way, by hand, and the hand stops half-way.",
		Spec: Spec{Read: []Read{{Target: scene.Label("menu:pr-checkout"), Px: 48}}, Empty: 0.55},
		Seeds: []Seed{acmeShop, windows("pulls"), worktreeFor("fix-cart-rounding", 41), titled("fix-cart-rounding", "Review PR #41", core.Working),
			commentCard("fix-cart-rounding", 41, Comment41), commented("fix-cart-rounding", 41, Comment41), statusOf("fix-cart-rounding", core.Done),
			front("main"), wideSide, prList("main")},
		Terms:  []Term{{Of: "fix-cart-rounding", Lines: claude41Done, Box: true}},
		UI:     []scene.Step{scene.Click{Target: scene.Label("pr:42"), Right: true, X: 0.92}, scene.Hover{Target: scene.Label("menu:pr-checkout")}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("menu:pr-checkout")}, Context: append([]scene.Target{scene.Prefixed("toolwindow:pull requests"), scene.Label("menu:pr-open"), scene.Label("menu:pr-copy-url")}, prRows...)},
		Hand:   Hand{Shown: true, On: scene.Label("menu:pr-checkout"), Off: pt(-10, 4)},
		Bar:    bar1a(15 * time.Second),
	},
	{
		Name: "or-just-ask", Mock: "m09", Shows: "Hard cut to black: Or just ask.",
		Spec:  Spec{Absent: []scene.Target{scene.Label("menu:pr-checkout")}, Empty: 1},
		Seeds: []Seed{acmeShop, windows("pulls"), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done), front("main")},
		Terms: []Term{{Of: "fix-cart-rounding", Lines: claude41Done, Box: true}},
		Look:  ui.Hidden,
		Title: "Or just ask.",
		Bar:   bar1b(18 * time.Second),
	},
	{
		Name: "ask-concierge", Mock: "m10", Shows: "Crash zoom onto the Concierge; the sentence is pasted.",
		Spec:  Spec{Read: []Read{{Target: scene.Label("term-input:concierge"), Px: 100}}, Words: []string{AskConcierge}, Empty: 0.4},
		Seeds: []Seed{acmeShop, windows("spaces", "concierge"), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done), front("main")},
		Terms: []Term{
			{Of: "fix-cart-rounding", Lines: claude41Done, Box: true},
			{Of: "concierge", Lines: conciergeWelcome, Box: true, Input: AskConcierge},
		},
		Look: ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("term-input:concierge")}, Context: []scene.Target{scene.Prefixed("toolwindow:concierge"), scene.Label("term:concierge")},
			Land: []scene.Target{scene.Label("term-input:concierge")}},
		Hand: Hand{Shown: true, On: scene.Label("term-input:concierge"), Off: pt(60, 30)},
		Bar:  Bar{Chapter: 1, Chapters: 2, Step: "1b Or just ask", Elapsed: 19 * time.Second, Length: 40 * time.Second, Keycap: "⌘V"},
	},
	{
		Name: "plan", Mock: "m11", Shows: "The plan comes first: five worktrees, listed before anything runs.",
		Spec: Spec{Read: []Read{{Target: scene.Label("card:concierge:title"), Px: 32}, {Target: scene.Label("card:concierge:approve"), Px: 36}}},
		Seeds: []Seed{acmeShop, windows("spaces", "concierge"), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done), front("main"),
			conciergeAsked, plan},
		Terms: []Term{
			{Of: "fix-cart-rounding", Lines: claude41Done, Box: true},
			{Of: "concierge", Lines: conciergePlan, New: len(conciergePlan) - len(conciergeBefore), Box: true},
		},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("card:concierge:title")}, Context: []scene.Target{scene.Prefixed("toolwindow:concierge"), scene.Label("card:concierge:title"), scene.Label("card:concierge:approve")}},
		Stop: &Stop{Head: "The plan comes first.", Line: "Five worktrees, listed before anything runs.", Anchor: scene.Label("card:concierge:title"),
			At: [2]f32.Point{pt(-36, 0), pt(400, 30)}},
		Bar: bar1b(22 * time.Second),
	},
	{
		Name: "five-arrive", Mock: "m12", Shows: "Create 5 Worktrees: they arrive one by one, each with claude.",
		Spec: Spec{Read: []Read{{Target: scene.Label("card:concierge:title"), Px: 30}}},
		Seeds: []Seed{acmeShop, windows("spaces", "concierge"), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done), front("main"),
			conciergeAsked, plan, planRunning(3), reviewWorktrees(3, core.Idle)},
		Terms: []Term{
			{Of: "fix-cart-rounding", Lines: claude41Done, Box: true},
			{Of: "concierge", Lines: conciergePlan, New: len(conciergePlan) - len(conciergeBefore), Box: true},
		},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("card:concierge:title")}, Context: []scene.Target{scene.Prefixed("toolwindow:concierge"), scene.Label("card:concierge:title"), scene.Label("card:concierge:cancel")}},
		Bar:    bar1b(26 * time.Second),
	},
	{
		Name: "overview", Mock: "m13", Shows: "Overview: six agents at work, time ×10.",
		Spec: Spec{Read: []Read{{Target: scene.Target{Prefix: "overview-tile:", Nth: 4}, Px: 300}}, Words: []string{"Writing the review"}},
		Seeds: []Seed{acmeShop, windows(), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done),
			conciergeAsked, plan, planDone, reviewWorktrees(5, core.Working), overviewDown},
		Terms:  reviewTerms(0, 0, 0, 0, 0),
		Look:   ui.Hidden,
		Camera: Camera{Context: []scene.Target{scene.Prefixed("toolwindow:overview"), scene.Label("overview:board")}},
		Bar:    Bar{Chapter: 1, Chapters: 2, Step: "1b Or just ask", Elapsed: 28 * time.Second, Length: 40 * time.Second, Speed: 10, Clock: Start.Add(6 * time.Minute)},
	},
	{
		Name: "sandbox-says-no", Mock: "m14", Shows: "The sandbox says no: #43's agent can't read ~/.ssh.",
		Spec: Spec{Read: []Read{{Target: scene.Target{Prefix: "overview-tile:", Nth: 3}, Px: 29, Row: ui.OverviewTermRow}}, Words: []string{"Operation not permitted"}},
		Seeds: []Seed{acmeShop, windows(), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done),
			conciergeAsked, plan, planDone, reviewWorktrees(5, core.Working), overviewDown},
		Terms:  reviewTerms(0, 0, 0, 0, 0),
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{{Prefix: "overview-tile:", Nth: 3}}, Context: []scene.Target{{Prefix: "overview-tile:", Nth: 1}, {Prefix: "overview-tile:", Nth: 3}}},
		Stop: &Stop{Head: "The sandbox says no.", Line: "An agent can't read outside its worktree.", Anchor: scene.Target{Prefix: "overview-tile:", Nth: 3},
			At: [2]f32.Point{pt(28, -64), pt(300, -50)}, FromFoot: true},
		Bar: Bar{Chapter: 1, Chapters: 2, Step: "1b Or just ask", Elapsed: 31 * time.Second, Length: 40 * time.Second, Speed: 10, Clock: Start.Add(9 * time.Minute)},
	},
	{
		Name: "comment-waits", Mock: "m15", Shows: "Each comment waits for you on its agent's card; one press posts it.",
		Spec: Spec{Read: []Read{{Target: scene.Around("card:", ":approve"), Px: 40}}, Words: []string{"Comment on #46"}, Cut: []scene.Target{scene.Prefixed("overview-tile:")}},
		Seeds: []Seed{acmeShop, windows(), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done),
			conciergeAsked, plan, planDone, reviewWorktrees(5, core.Working), reviewsAsk(46), overview},
		Terms:  reviewTerms(0, 0, 0, 0, 1),
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Around("card:", ":approve")}, Context: []scene.Target{scene.Prefixed("toolwindow:overview"), scene.Prefixed("overview:card:")}},
		Stop: &Stop{Head: "Each comment waits for you.", Line: "One press posts it.", Anchor: scene.Around("card:", ":approve"), Ink: true,
			Watch: []scene.Target{scene.Around("card:", ":reject")}, Panel: pt(-286, -117)},
		Hand: Hand{Shown: true, On: scene.Around("card:", ":approve"), Off: pt(-8, 6)},
		Bar:  Bar{Chapter: 1, Chapters: 2, Step: "1b Or just ask", Elapsed: 33 * time.Second, Length: 40 * time.Second, Speed: 10, Clock: Start.Add(10 * time.Minute)},
	},
	{
		Name: "chapter-2", Mock: "m16", Shows: "Six comments posted; chapter 2: review comments.",
		Spec: Spec{Words: []string{"Posted comment on #42", "Posted comment on #46"}},
		Seeds: []Seed{acmeShop, windows(), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done),
			conciergeAsked, plan, planDone, reviewWorktrees(5, core.Working), reviewsPosted, overviewDown},
		Terms:  reviewTerms(2, 2, 2, 2, 2),
		UI:     allDone,
		Look:   ui.Hidden,
		Stop:   &Stop{Head: "Next: review comments.", Line: "A pull request with three of them."},
		Camera: Camera{Context: []scene.Target{scene.Prefixed("toolwindow:overview"), scene.Label("overview:board")}},
		Bar:    Bar{Chapter: 1, Chapters: 2, Step: "1b Or just ask", Elapsed: 36 * time.Second, Length: 40 * time.Second},
	},
	{
		Name: "worktree-38", Mock: "m17", Shows: "#38's link and a sentence: the Concierge proposes one worktree.",
		Spec: Spec{Read: []Read{{Target: scene.Label("start:concierge:title"), Px: 34}, {Target: scene.Label("card:concierge:approve"), Px: 48}}},
		Seeds: []Seed{acmeShop, windows("spaces", "concierge"), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done),
			titled("fix-cart-rounding", "Review PR #41", core.Done), conciergeAsked, plan, planDone, reviewWorktrees(5, core.Done), plan38},
		Terms: []Term{
			{Of: "fix-cart-rounding", Lines: claude41Done, Box: true},
			{Of: "concierge", Lines: concierge38, New: len(concierge38) - len(conciergeStarted), Box: true},
		},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("start:concierge:title")}, Context: []scene.Target{scene.Prefixed("toolwindow:concierge"), scene.Label("start:concierge:title"), scene.Label("card:concierge:approve")}},
		Hand:   Hand{Shown: true, On: scene.Label("card:concierge:approve"), Off: pt(-10, 6)},
		Bar:    bar2(7 * time.Second),
	},
	{
		Name: "ship-38", Mock: "m18", Shows: "claude's ship of #38 in the Ship tab: the diff, line 38.",
		Spec:   Spec{Read: []Read{{Target: scene.Label("discount"), Px: 40}}, Empty: 0.42},
		Seeds:  []Seed{acmeShop, windows(), reviewWorktrees(5, core.Done), worktreeFor("fix-coupon-stacking", 38), titled("fix-coupon-stacking", "Fix coupon stacking", core.Idle), unified, ship38(false)},
		Terms:  []Term{{Of: "fix-coupon-stacking", Lines: claude38, Box: true}},
		UI:     []scene.Step{scene.Click{Target: scene.Label("change:ship:draft:file:cart/coupons.go")}, scene.Hover{Target: scene.Target{Label: "discount", Nth: 0}}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{{Label: "discount", Nth: 0}}, Context: []scene.Target{scene.Label("tabs"), scene.Label("ship:title"), {Label: "discount", Nth: 0}}},
		Hand:   Hand{Shown: true, On: scene.Target{Label: "discount", Nth: 0}, Off: pt(30, 6)},
		Bar:    bar2(16 * time.Second),
	},
	{
		Name: "note-38", Mock: "m19", Shows: "A note on line 38, typed where you read it.",
		Spec:  Spec{Read: []Read{{Target: scene.Label("field:composer"), Px: 60}}},
		Seeds: []Seed{acmeShop, windows(), reviewWorktrees(5, core.Done), worktreeFor("fix-coupon-stacking", 38), titled("fix-coupon-stacking", "Fix coupon stacking", core.Idle), unified, ship38(false)},
		Terms: []Term{{Of: "fix-coupon-stacking", Lines: claude38, Box: true}},
		UI: []scene.Step{scene.Click{Target: scene.Label("change:ship:draft:file:cart/coupons.go")},
			scene.Click{Target: scene.Target{Label: "discount", Nth: 0}, Right: true}, scene.Click{Target: scene.Label("menu:diff-comment")},
			scene.Type{Text: Note38}, scene.Hover{Target: scene.Label("btn:composer-send")}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("field:composer")}, Context: []scene.Target{scene.Label("tabs"), scene.Label("ship:title"), scene.Label("change:ship:draft:file:cart/coupons.go"), scene.Label("diff:rows"), scene.Label("field:composer"), scene.Label("btn:composer-send"), {Label: "discount", Nth: 0}}},
		Bar:    bar2(19 * time.Second),
	},
	{
		Name: "note-reaches", Mock: "m20", Shows: "The note reaches claude: into its terminal, with the line it is on.",
		Spec:   Spec{Words: []string{"Your note on cart/coupons.go:38", Note38}},
		Seeds:  []Seed{acmeShop, windows(), reviewWorktrees(5, core.Done), worktreeFor("fix-coupon-stacking", 38), titled("fix-coupon-stacking", "Fix coupon stacking", core.Working)},
		Terms:  []Term{{Of: "fix-coupon-stacking", Lines: claude38Note, New: len(claude38Note) - len(claude38) + len(waiting), Box: true}},
		Look:   ui.Hidden,
		Camera: Camera{Context: []scene.Target{scene.Label("tabs"), scene.Prefixed("term:")}},
		Stop: &Stop{Head: "The note reaches claude.", Line: "Into claude's terminal, with the line it is on.", Anchor: scene.Prefixed("term:"),
			At: [2]f32.Point{pt(4, 360), pt(420, 416)}},
		Bar: bar2(24 * time.Second),
	},
	{
		Name: "proposal-2", Mock: "m21", Shows: "Proposal 2: only line 38 is new; the replies as GitHub will show them.",
		Spec:   Spec{Read: []Read{{Target: scene.Label("ship:title"), Px: 30}, {Target: scene.Label("ship:approve"), Px: 40}}},
		Seeds:  []Seed{acmeShop, windows(), reviewWorktrees(5, core.Done), worktreeFor("fix-coupon-stacking", 38), titled("fix-coupon-stacking", "Fix coupon stacking", core.Idle), unified, ship38(true)},
		Terms:  []Term{{Of: "fix-coupon-stacking", Lines: claude38Note, Box: true}},
		UI:     []scene.Step{scene.Click{Target: scene.Label("ship:title")}, scene.Key{Chord: "⌘⌃Down"}, scene.Key{Chord: "⌘⌃Down"}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("ship:step-view:reply")}, Context: []scene.Target{scene.Label("ship:title"), scene.Label("ship:step-view:reply")}},
		Bar:    bar2(32 * time.Second),
	},
	{
		Name: "one-press", Mock: "m22", Shows: "One press, four steps: commit, push, replies, re-review.",
		Spec:  Spec{Read: []Read{{Target: scene.Label("ship:approve"), Px: 40}}},
		Seeds: []Seed{acmeShop, windows(), reviewWorktrees(5, core.Done), worktreeFor("fix-coupon-stacking", 38), titled("fix-coupon-stacking", "Fix coupon stacking", core.Idle), unified, ship38(true)},
		Terms: []Term{{Of: "fix-coupon-stacking", Lines: claude38Note, Box: true}},
		UI:    []scene.Step{scene.Click{Target: scene.Label("change:ship:draft")}},
		Look:  ui.Hidden,
		Stop: &Stop{Head: "One press, four steps.", Line: "Commit, push, replies, re-review.", Anchor: scene.Label("ship:approve"), Ink: true,
			Watch: []scene.Target{scene.Label("ship:reject"), scene.Label("ship:title")}},
		Hand:   Hand{Shown: true, On: scene.Label("ship:approve"), Off: pt(-20, -6)},
		Camera: Camera{Subject: []scene.Target{scene.Label("ship:approve")}, Context: []scene.Target{scene.Label("ship:title"), scene.Label("ship:approve"), scene.Label("ship:step:commit:sec:files")}},
		Bar:    bar2(38 * time.Second),
	},
	{
		Name: "replies-38", Mock: "m23", Shows: "The replies are on #38, in bento's view of it; dana is asked to review again.",
		Spec: Spec{Read: []Read{{Target: scene.Label("pr-tab:38"), Px: 40}}},
		Seeds: []Seed{acmeShop, windows("pulls"), reviewWorktrees(5, core.Done), worktreeFor("fix-coupon-stacking", 38), titled("fix-coupon-stacking", "Fix coupon stacking", core.Done),
			ship38(true), replied38, prTab("fix-coupon-stacking", 38)},
		Terms:  []Term{{Of: "fix-coupon-stacking", Lines: claude38Note, Box: true}},
		Look:   ui.Hidden,
		Camera: Camera{Subject: []scene.Target{scene.Label("pr-tab:38")}, Context: []scene.Target{scene.Label("tabs"), scene.Prefixed("toolwindow:pull requests"), scene.Label("pr-tab:38"), scene.Label("pr-side")}},
		Bar:    bar2(42 * time.Second),
	},
	{
		Name: "end", Mock: "m24", Shows: "The camera pulls back over the finished work; the end card: Now on your own code.",
		Spec: Spec{Read: []Read{{Target: scene.Label("btn:demo-new-space"), Px: 40}, {Target: scene.Label("btn:demo-watch-again"), Px: 40}}, Empty: 0.45},
		Seeds: []Seed{acmeShop, windows(), worktreeFor("fix-cart-rounding", 41), statusOf("fix-cart-rounding", core.Done),
			reviewWorktrees(5, core.Working), reviewsPosted, worktreeFor("fix-coupon-stacking", 38), titled("fix-coupon-stacking", "Fix coupon stacking", core.Done), overviewDown},
		Terms:  append(reviewTerms(2, 2, 2, 2, 2), Term{Of: "fix-coupon-stacking", Lines: claude38Done, Box: true}),
		UI:     allDone,
		Look:   ui.Hidden,
		Camera: Camera{Back: 0.86},
		Setup:  true,
		Bar:    bar2(45 * time.Second),
	},
}

func bar1b(at time.Duration) Bar {
	return Bar{Chapter: 1, Chapters: 2, Step: "1b Or just ask", Elapsed: at, Length: 40 * time.Second}
}

func bar2(at time.Duration) Bar {
	return Bar{Chapter: 2, Chapters: 2, Step: "2 Review comments", Elapsed: at, Length: 45 * time.Second}
}

func reviewTerms(stages ...int) []Term {
	out := []Term{{Of: "fix-cart-rounding", Lines: claude41Done, Box: true}}
	for i, r := range reviews {
		out = append(out, Term{Of: branchOf(r.n), Lines: reviewScreen(r.n, stages[i]), New: 3, Box: true})
	}
	return out
}

var prRows = []scene.Target{scene.Label("pr:41"), scene.Label("pr:38")}

var allDone = []scene.Step{scene.Click{Target: scene.Label("overview:done-all")}, scene.Wait{For: 1500 * time.Millisecond}}
