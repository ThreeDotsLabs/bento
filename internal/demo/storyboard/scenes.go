package storyboard

import (
	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
)

type Scene struct {
	Keys       []string
	Head, Line string
	Subject    []Outline
	Apart      bool
}

var Scenes = []Scene{
	{Keys: []string{"j-bento", "j-start"}, Head: "This is bento. Say what you want built.",
		Line:    "One sentence: a worktree of its own and an agent in it.",
		Subject: []Outline{{In: scene.Label("field:task-box")}}},
	{Keys: []string{"j-three-folders"}, Head: "Every agent works in its own worktree.",
		Line:    "Two agents changed cart/cart.go in the same minute. Both tests pass: nobody overwrote anybody.",
		Subject: []Outline{{In: scene.Target{Prefix: "overview-tile:", Nth: 0}}, {In: scene.Target{Prefix: "overview-tile:", Nth: 2}}}},
	{Keys: []string{"j-asks"}, Head: "The agent that needs you comes to you.",
		Line: "No hunting through tabs: its question is in front, and its row turned red.",
		Subject: []Outline{{Words: "Round only the total, or each line too?", In: scene.Prefixed("overview:card:")},
			{Words: "3. Type something.", In: scene.Prefixed("overview:card:")}}},
	{Keys: []string{"j-answer-39", "j-sandbox"}, Head: "Agents run without asking. The sandbox says no for you.",
		Line: "Tests ran unasked, in Docker. Your SSH key and your home folder aren't in it.",
		Subject: []Outline{{Words: sandboxKey, In: scene.Prefixed("overview:card:"), Not: scene.Target{Prefix: "overview-tile:", Nth: 0}},
			{Words: sandboxHome, In: scene.Prefixed("overview:card:"), Not: scene.Target{Prefix: "overview-tile:", Nth: 0}}}},
	{Keys: []string{"j-back-board", "j-done"}, Head: "Finished? Its work comes to you.",
		Line:    "Every step it wants to take, before it takes any. Nothing has left your Mac.",
		Subject: []Outline{{In: scene.Prefixed("overview:card:"), Top: scene.Prefixed("overview-card-head:")}}},
	{Keys: []string{"j-ship"}, Head: "Open the code it wrote.",
		Line:    "Each step with its diff. Nothing is pushed while you read.",
		Subject: []Outline{{In: scene.Label("diff:rows")}}},
	{Keys: []string{"j-pr"}, Head: "One press: commit, push, pull request.",
		Line:    "This is the first thing that left your Mac, and you read it first.",
		Subject: []Outline{{In: scene.Label("md:pr-body:53"), Top: scene.Label("avatar:you")}}},
	{Keys: []string{"j-concierge-reads", "j-ask-one"}, Head: "A job from an issue? Just ask.",
		Line:    "The Concierge reads #47, names the worktree and briefs its agent.",
		Subject: []Outline{{In: scene.Label("term-input:concierge")}}},
	{Keys: []string{"j-reply-one", "j-plan-one", "j-four", "j-ask"}, Head: "Now every open issue.",
		Line:    "One more sentence instead of four worktrees by hand.",
		Subject: []Outline{{In: scene.Label("term-input:concierge")}}},
	{Keys: []string{"j-reply", "j-plan"}, Head: "The plan comes first.",
		Line: "Four worktrees, an agent each. Nothing runs until you approve.",
		Subject: []Outline{{In: scene.Label("sheet:concierge:title")}, {In: scene.Around("card:concierge:row:", ":tick")},
			{In: scene.Label("sheet:concierge:more")}}},
	{Keys: []string{"j-eight"}, Head: "Eight worktrees on one screen.",
		Line:    "Six agents at work, two done. Each in its own folder and sandbox.",
		Subject: []Outline{{In: scene.Label("overview:board")}}},
	{Keys: []string{"j-three-wait", "j-question"}, Head: "Three need you in the same minute. Take them one by one.",
		Line: "The first is already in front: one question, two choices.",
		Subject: []Outline{{Words: issueAsks[0].question, In: scene.Prefixed("overview:card:")},
			{Words: "2. " + issueAskChoices[48][1], In: scene.Prefixed("overview:card:")}}},
	{Keys: []string{"j-answer-48", "j-next-question"}, Head: "Answer one. The next is already here.",
		Line:    "No list to work through: bento brings each to you in turn.",
		Subject: []Outline{{Words: issueAsks[1].question, In: scene.Prefixed("overview:card:")}}},
}

func SceneOf(name string) (Scene, int, bool) {
	for i, sc := range Scenes {
		for j, n := range sc.Keys {
			if n == name {
				return sc, i + 1, j == len(sc.Keys)-1
			}
		}
	}
	return Scene{}, 0, false
}

func subjectWords(k Keyframe) []string {
	sc, n, rest := SceneOf(k.Name)
	if n == 0 || !rest {
		return nil
	}
	var words []string
	for _, o := range sc.Subject {
		if o.Words != "" {
			words = append(words, o.Words)
		}
	}
	return words
}

func SceneFirst(name string) string {
	sc, n, _ := SceneOf(name)
	if n == 0 {
		return name
	}
	return sc.Keys[0]
}
