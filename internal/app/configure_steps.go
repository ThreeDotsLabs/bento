package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	stepWhere = "Next, when setting Bento up: ask which projects to set up, in the chat. Stage no card yet, and end your turn with these three paragraphs, word for word and nothing before them (when they named a project or a folder already, skip them): " +
		"\"I'm the Concierge. I set Bento up for your projects. I can't run commands or edit your files, and **nothing changes until you approve it on a card**.\" " +
		"\"**Which projects should I set up?** Name one project's folder, or a few, such as ~/src/shop and ~/src/api. To pick from a list instead, name the folder they are all in. For a project that isn't on this Mac yet, paste its git link.\" " +
		"\"**Say which projects to set up.**\" " +
		stepWhole + "Else their answer names projects: " + stepAddSpaces +
		"A folder with projects in it: check_folder's answer says how to ask which of them to set up. " +
		"Projects named with no folder: ask once where they are, and never guess a path. Only when they can't name the folder, or want to pick it: request_folder_read with no path, whose card has Choose…."
	stepWhole     = "Asked for a whole setup (to read the projects, to go through it together, or to bring another tool's settings): propose no space yet. request_folder_read with the folder as they gave it, ~/src and not the projects in it, then request_approval; its answer says how to go on. "
	stepAddSpaces = "check_folder each, then at once one card with all of them: propose_space for each, runs on_your_mac and no settings from its findings, then request_approval. No read card and no question first. " +
		"Your message says in one line that a sandbox can come after, when they ask: \"Set up a sandbox for shop.\", with their project's name. Asked for a sandbox already: runs names it, with every setting its findings need. "
	stepOpen = "Next, when setting Bento up: it has spaces already. Say what is set, by name, and ask only what is open, one question."

	stepWrite = " Next, once everything for this request is staged: call request_approval with summary, one sentence with no Markdown that says what the user does on the card and names its button as above, after what is theirs first (\"Paste STRIPE_KEY's value, then press Add 2 Spaces.\"). " +
		"It answers at once; write to the user after it, not before."
	stepWriteRead = " Next: call request_approval. It answers at once; write to the user after it, not before."

	stepAsked = "Proposal {proposal} is on the approval card, and the user decides there. The card's button reads \"{button}\". " +
		"Now end your turn with your message to the user, the last thing you write, with no tool call after it: what is on the card, one sentence on what on it is wider than Bento's default, and as its last line, a paragraph of its own in bold, what they press. " +
		stepDecided
	stepAskedRead = "The read card is open, and the user decides there. The card's button reads \"{button}\". " +
		"Now end your turn with your message to the user, the last thing you write, with no tool call after it: the words the answer that staged the card gave you, or, where it gave none, what you want to read and why; and as its last line, a paragraph of its own in bold, what they press. " +
		stepDecided
	stepDecided  = "Nothing is decided yet. Bento types their decision to you as a message (\"Approved: …\", \"Allowed: …\", \"Discarded the card.\", \"Sent back: …\"). Your first call then is request_approval, before any other tool: only its answer has the results and what comes next."
	stepApplying = "approved; Bento is applying it: {where}. Nothing waits on the user. End your turn: Bento types to you how it ended, and request_approval then has the results. You can't stop a card that applies; its Cancel is on the card, for the user."
	stepReadOne  = " Your message, word for word: \"{folder} is on the card above. I can't read anything until you press Allow there.\" \"**Press Allow on the card above.**\""
	stepReadMany = " Your message, word for word: \"{folders} are on the card above; untick one you want left alone. I can't read anything until you press Allow there.\" \"**Press Allow on the card above.**\""
	stepChoose   = " Your message, word for word: \"**Press Choose… on the card above, pick the folder, then press Allow.**\""

	stepAllowed = "The user allowed reading {folder}, the folder they chose: check_folder it, then read it with read_project_file and search_project_files, folder \"{folder}\". "
	stepRead    = "In this order, before you write anything: (1) read how each project is set up: README, Makefile or scripts, CI, compose, .env files, manifests. " +
		"(2) List its hidden folders too, and open every file another tool left there: an editor's project folder, an agent runner's file, a dev container, a terminal setup. " +
		"(3) An editor or an agent runner that left files there keeps its own settings in a folder of its own, under ~/Library/Application Support, under ~/.config, or in ~ with a dot before its name: look in all three with check_folder, for every tool you found, and ask for those that are there, all on one card (request_folder_read with folders). " +
		stepFound
	stepPicked = "The user picked {folder}: it is the project to add, or holds the projects. Don't read its files now, and write nothing yet. Next: " + stepAddSpaces +
		"(Only a user who asked for a whole setup is told what its files say first: read_project_file, folder \"{folder}\".)"
	stepDocs = "Read how Bento runs agents too, with read_docs: page how-it-works/sandbox. "
	stepWays = "Ask none of it yet: end with the two ways, numbered, and wait for the user's pick: \"1. **I ask you** about them, one question at a time, and say what each answer means for your projects.\" " +
		"\"2. **I propose** the whole setup now and mark what I assumed. You tell me what to change.\" Say which you recommend and why inside that choice; the last line, a paragraph of its own, is **Reply 1 or 2.** " +
		"Where the files leave nothing open, propose the whole setup instead."
	stepFound       = stepDocs + "When all is read, write what you found: a line a project and a line a tool, with what you couldn't open, then what no file says, by example. " + stepWays
	stepReadSeveral = "Read them now: check_folder a folder with projects in it; another tool's folder, its settings files. " + stepFound
	stepNotRead     = " Say in one line what you didn't read. " + stepFound

	stepLink = "Next, when setting it up: nothing of it can be read before it is cloned, so ask for no read. Propose it as it is: propose_space with the link, runs on_your_mac unless they asked for a sandbox, then request_approval; say in one line that it is cloned on Approve and that a sandbox can come after."

	stepUnread = "Next: this is what the check sees. A project to add needs no more: propose_space. For what another tool keeps here, its files are read once the user allows it: unless they already said no, ask with request_folder_read before you write what you found (folders, when there are several: one card)."

	stepRepositories = "Next: each folder in repositories_inside is a project. The user named the folder, not the projects: unless they said which ones they mean, name the projects and ask which ones to set up, in a message that ends your turn (its last line, in bold: **Say which ones to set up.**), and never set up all of them unasked. " +
		stepWhole + "Once they allowed it: " + stepRead + " " +
		"Else, for the ones they mean: " + stepAddSpaces
	stepManyRepositories = "Next: each folder in repositories_inside is a project, {total} in all. Name the {named} changed most recently, say \"and {rest} more\", and ask which ones Bento should work on. For those: " + stepAddSpaces

	stepCard  = " In the message that ends your turn: one sentence on what on it is wider than Bento's default, and in the last line what is the user's first (a secret's value to paste)."
	stepAdded = "Tell the user, briefly: what was done, what wasn't and why, and what only they can do (signing in to GitHub, when it isn't). Then the last line, in bold, is the next step: Press {key} to start your first agent in {space}."
	stepTried = "Bento is trying {space}'s sandbox now: its agent starts there once, with no tab. Call check_sandbox with space {space}, whose answer comes when the try ends or waits for the user, and tell the user that result: that it works, what it waits for, or why it failed and what fixes it. Never say it works before. Then the last line, in bold, is what they do now."
)

const projectsNamed = 8

func stepSaid(step string, pairs ...string) string {
	for i := 0; i+1 < len(pairs); i += 2 {
		step = strings.ReplaceAll(step, "{"+pairs[i]+"}", pairs[i+1])
	}
	return step
}

func conciergeSteps() map[string]string {
	return map[string]string{
		"where": stepWhere, "open": stepOpen, "allowed": stepAllowed, "read": stepRead, "read_several": stepReadSeveral,
		"repositories": stepRepositories, "many_repositories": stepManyRepositories, "card": stepCard, "added": stepAdded,
		"tried": stepTried, "picked": stepPicked, "link": stepLink, "unread": stepUnread, "write": stepWrite, "write_read": stepWriteRead, "asked": stepAsked, "asked_read": stepAskedRead, "read_one": stepReadOne, "read_many": stepReadMany, "choose": stepChoose, "not_read": stepNotRead,
	}
}

func (a *App) macStep() string {
	switch {
	case len(a.State.Spaces) == 0:
		return stepWhere
	case a.State.Concierge.SettingUp():
		return stepOpen
	}
	return ""
}

func folderStep(inside *repositoriesOut, allowed bool) string {
	switch {
	case inside == nil || inside.Total == 0 && allowed:
		return ""
	case inside.Total == 0:
		return stepUnread
	case inside.Total > projectsNamed:
		return stepSaid(stepManyRepositories, "total", strconv.Itoa(inside.Total), "named", strconv.Itoa(projectsNamed), "rest", strconv.Itoa(inside.Total-projectsNamed))
	}
	return stepRepositories
}

func (a *App) conciergeReads(root string) bool {
	if _, ok := a.State.SpaceAtFolder(root, a.expand); ok {
		return true
	}
	return slices.ContainsFunc(a.State.FolderReadsStanding(a.expand), func(g core.FolderRead) bool {
		return g.Path == root || strings.HasPrefix(root, g.Path+"/")
	})
}

func (a *App) approvedStep(card core.ApprovalCard) (string, bool) {
	if card.Caller != core.CallerConcierge || card.State != core.CardDone {
		return "", false
	}
	for _, it := range card.Items {
		if core.ProposesSpace(it) && it.Result == core.ResultDone {
			return stepSaid(stepAdded, "key", a.State.KeyOf(core.KeyNewWorktree), "space", it.Param(core.UseParamName)), true
		}
	}
	for i := range a.State.Spaces {
		if t, ok := a.State.SandboxTryOf(a.State.Spaces[i].ID); ok && t.CardID == card.ID {
			return stepSaid(stepTried, "space", a.State.Spaces[i].Name), true
		}
	}
	return "", false
}
