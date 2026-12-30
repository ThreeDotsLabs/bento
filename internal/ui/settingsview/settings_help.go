package settingsview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const RemEnvsIntro = "A computer you reach with ssh. Agents run there in Docker and keep working when this Mac sleeps."

func appPageHelp(p uiview.SettingsPage) []string {
	switch p {
	case uiview.PageRemEnvs:
		return []string{RemEnvsIntro}
	case uiview.PageHistory:
		return []string{HistoryPageHelp}
	case uiview.PageGitHub:
		return []string{viewedSyncWords}
	}
	return nil
}

func spacePageHelp(t uiview.SpaceTab) []string {
	switch t {
	case uiview.SpaceTabSandbox:
		return sandboxPageHelp()
	case uiview.SpaceTabImage:
		return imagePageHelp
	}
	return nil
}

func sandboxPageHelp() []string {
	var out []string
	for _, t := range sandbox.KindsOnThisOS() {
		out = append(out, uiview.PresetName(t)+": "+sandbox.WordsOf(t).Line)
	}
	for _, w := range sandbox.NetworkWords(core.SandboxDocker) {
		out = append(out, "Network, "+w.Name+": works with "+w.Works+"; breaks "+w.Wont+".")
	}
	return append(out,
		"bento's MCP is the tools bento gives an agent. On: an agent can ask bento to commit, push, open a pull request or start a worktree with an agent; each is a card you approve. It reads your Agents list as far as Your other spaces lets it. Off: agents here have no connection to bento: no cards from them and nothing read; they work in their files and terminal only.",
		"Your other spaces: whatever you pick, an agent starts in another space only when you approve its card, and agents commit only in their own space. What they would see, under a row, is what an agent reads of that space now.",
		"Kept in the space's files, read from its main checkout only. No sandbox can write them, so nothing an agent edits from inside loosens it.",
		"A space's own sandbox is copied from Settings › Sandboxing when the space is made. A change there is for new spaces; a space keeps what it has here.",
	)
}

var imagePageHelp = []string{
	"Base: bento's image, built on this Mac and never pulled: Debian's own packages for what every agent needs, and no language: those are the tools. Your own Dockerfile replaces it; start it FROM bento's image. The Mac sandbox has no image: agents run on macOS there.",
	"Rebuild builds it again from nothing (a newer Debian, the packages again). Running agents keep theirs; new agents get the new one. The Private VM builds its own copy at its next start; your Dockerfile is built at an agent's start when it or its folder changed.",
	"Tools: from bento's picks and mise's registry, kept in " + tools.StoreDir + ", read-only and shared by every space; the Mac sandbox gets the same files in ~/Library/Caches/bento/tools. bento turns a version like 24 into an exact one, the same for Linux and the Mac, and keeps it in its lock; it checks once a day and new agents get a newer one. A version's first use is a step of the agent's start. No version is read from the project's files.",
	"Debian packages: installed as root when the image is built, never on your Mac, a layer on bento's image tagged by its hash; Linux only. What an agent installs itself with sudo goes with its container (Sandbox › Root).",
	"Your own image: a Dockerfile of the repository, built on this Mac. Start it FROM bento's image to keep claude, bento-agent, the tools and the agent user working; bento asks before its first build and when it changes.",
}
