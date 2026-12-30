# Changelog

> Release notes for every version of Bento, newest first. The app's What's New tab shows the same notes for versions newer than yours.

Page: https://bento.threedots.tech/docs/changelog/

| Version          | Released         | What you get                                                                                                              |
| ---------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------- |
| [0.2.6](#v0-2-6) | 30 December 2026 | Keep your computer awake while agents work, start work from a typed sentence, and a clearer look for settings and dialogs |
| [0.2.5](#v0-2-5) | 22 December 2026 | Fixes for sandboxes, MCP approvals and commits, and agents start in Docker on more Linux systems                          |
| [0.2.4](#v0-2-4) | 22 December 2026 | Set Bento up from the projects you already have, install agents from New Space, and more                                  |
| [0.2.3](#v0-2-3) | 21 December 2026 | See what an update brings before you take it, let a sandbox reach only the addresses you list, and more                   |
| [0.2.1](#v0-2-1) | 17 December 2026 | Open bento on minimal Linux desktops, such as i3 on Debian or Ubuntu                                                      |
| [0.2.0](#v0-2-0) | 17 December 2026 | Install bento on Linux as a package, work with self-hosted GitLab, and see the language server's errors in the editor     |
| 0.1.0 – 0.1.8    |                  | Released before the changelog                                                                                             |

## 0.2.6 {#v0-2-6}

30 December 2026

### Highlights

[![Keep your computer awake while agents work, with the lid closed too](/_astro/changelog-1135-awake-menu-held-dark.scXANtR6_ZEUeNU.webp)](/_astro/changelog-1135-awake-menu-held-dark.scXANtR6.png)

**Keep your computer awake while agents work, with the lid closed too**

Turn it on in the status bar or in Settings › Agents. The display can still turn off and lock.

*@m110*

[![Start work by typing a sentence in Search Everywhere](/_astro/changelog-typed-start-picked-dark.B4kf-iGT_d7IlB.webp)](/_astro/changelog-typed-start-picked-dark.B4kf-iGT.png)

**Start work by typing a sentence in Search Everywhere**

"new worktree bench in shop on codex: fix the login test", "work on issue 12", "commit with message …".

*@roblaszczak*

[![Edit Markdown files as they are rendered](/_astro/changelog-123-editor-md-live-bold-dark.C1n-488s_1lX5va.webp)](/_astro/changelog-123-editor-md-live-bold-dark.C1n-488s.png)

**Edit Markdown files as they are rendered**

Pick Live in the bar above a .md file.

*@m110*

### New

* **See what a turn changed and ask for a pull request, on a bar over the agent**

  *@roblaszczak*

* **Browse every change of a branch, committed or not, in the Branch window**

  *@m110*

* **Start in your own project from the first window, with nothing to set up**

  *@roblaszczak*

* **Add a folder by dropping it on the window, or with bento \<folder> in a terminal**

  *@roblaszczak*

* **Let a sandbox's agents edit files and run commands without asking**

  Off until you allow it in Settings › your space › Sandbox › Edits and commands.

  *@roblaszczak*

* **Ship work done on main: bento makes the branch first**

  *@roblaszczak*

### Changed

* **See first what needs you: settings, dialogs, menus and balloons are redesigned**

  *@roblaszczak*

* **Read terminals, code and diffs in Source Code Pro by default**

  To go back to JetBrains Mono, pick it in Settings › Terminal › Font, also if you had picked it before.

  *@roblaszczak*

* **Code shows each character as typed: --> and != are no longer joined**

  *@m110*

* **An action that can't run says why instead of doing nothing**

  *@roblaszczak*

### Fixed

* **Read merge requests on a self-hosted GitLab Community Edition**

  *@m110*

* **GitHub and GitLab lists load again after a connection goes silent**

  *@m110*

* **Fewer and shorter freezes, most of all while many agents start**

  *@roblaszczak*

* **A restarted agent's tab scrolls back through its whole conversation**

  *@roblaszczak*

* **Agents keep their model, effort, name and budget when you move them**

  *@roblaszczak*

* **A Codex conversation moved out of a sandbox no longer keeps its full access**

  *@roblaszczak*

* **A pull request that stopped for a GitHub sign-in goes on once you sign in**

  *@roblaszczak*

* **bento no longer writes its whole state to disk every few seconds**

  *@roblaszczak*

* **No more crashes on Move Line Down and on some undos in the editor**

  *@m110*

* **Smaller fixes and improvements**

  *@roblaszczak, @m110*

## 0.2.5 {#v0-2-5}

22 December 2026

### New

* **See why Docker can't limit the network, and how to go on**

  The failed start names the fix for your computer, or starts the agent without the limits.

  *@roblaszczak*

### Fixed

* **Allowing an MCP server in one worktree no longer undoes it in another**

  *@m110*

* **An agent's commit step now commits a submodule it names**

  *@m110*

* **Bento opens even when its daemon stops answering**

  It says the daemon doesn't answer, with End Daemon….

  *@m110*

* **The pointer over Bento is the same size as on the rest of your desktop**

  *@m110*

* **Sandboxes hold when a worktree's or a space's folder is gone**

  Its agents start nothing, instead of running without their sandbox or writing your home.

  *@m110*

* **Agents start in Docker on more Linux systems**

  *@roblaszczak*

* **See at once that your Claude sign-in for sandboxes worked**

  *@roblaszczak*

* **No more freezes while Bento attaches to its agents after a start**

  *@roblaszczak*

* **Smaller fixes and improvements**

  *@roblaszczak, @m110*

## 0.2.4 {#v0-2-4}

22 December 2026

### Highlights

[![Set Bento up from the projects and tools you already have](/_astro/changelog-1001d-start-story-3-dark.CtRRf_90_Z2hwL1J.webp)](/_astro/changelog-1001d-start-story-3-dark.CtRRf_90.png)

**Set Bento up from the projects and tools you already have**

The Concierge asks where your projects are, reads what your IDE or agent runner left in them, then asks one question at a time or proposes the whole setup for you to correct.

*@roblaszczak*

[![Install Claude Code, Codex or OpenCode from New Space](/_astro/changelog-1040-new-space-install-offered-dark.DT5cyvHD_ScmzR.webp)](/_astro/changelog-1040-new-space-install-offered-dark.DT5cyvHD.png)

**Install Claude Code, Codex or OpenCode from New Space**

Bento runs the agent's install line and picks the agent up when it ends; Use Docker gets it in the container instead.

*@roblaszczak*

[![Install Bento on a Mac by dragging it to Applications](/_astro/changelog-uh-image-dark.D-9Y3C8A_1ILbzH.webp)](/_astro/changelog-uh-image-dark.D-9Y3C8A.png)

**Install Bento on a Mac by dragging it to Applications**

Download for macOS is a disk image; Homebrew installs as before. Bento says when it runs from a place it can't update itself from.

*@roblaszczak*

### New

* **Run a space's command from its right-click menu, under a name of your own**

  *@roblaszczak*

* **Run OpenCode Go and Zen models on a remote environment's own sign-in**

  *@roblaszczak*

### Changed

* **Adding many folders at once no longer starts an agent in each**

  *@roblaszczak*

### Fixed

* **Agents kept running by Bento no longer say "Lacks Account" for good**

  *@m110*

* **Tick a step by clicking its name, not only its little box**

  *@m110*

* **Press Ctrl+Enter to send now in Claude Code on Linux**

  A bar's main button moves to Ctrl+Alt+Enter.

  *@m110*

* **Agents and shells keep their whole scrollback when Bento restarts**

  *@roblaszczak*

* **On Linux, Bento checks its server's signature before sending it to a remote**

  *@roblaszczak*

* **No more freezes while Bento starts its agents or opens New Worktree**

  *@roblaszczak*

* **Smaller fixes and improvements**

  *@roblaszczak, @m110*

## 0.2.3 {#v0-2-3}

21 December 2026

### Highlights

[![See what an update brings before you update](/_astro/changelog-wn1-offered-dark.C7M5kJSi_ZvCfHe.webp)](/_astro/changelog-wn1-offered-dark.C7M5kJSi.png)

**See what an update brings before you update**

What's New beside Update lists the versions you don't have yet, with pictures.

*@roblaszczak*

[![Let a sandbox reach only the addresses you list](/_astro/changelog-V1-docker-listed-addresses-dark.DVJhO5i3_Z1hmW1S.webp)](/_astro/changelog-V1-docker-listed-addresses-dark.DVJhO5i3.png)

**Let a sandbox reach only the addresses you list**

Pick HTTPS to listed addresses: the agent reaches its model, bento and what the space lists.

*@roblaszczak*

[![See a name's documentation by resting the pointer on it](/_astro/changelog-1121-docs-interface-dark.CNCYXqnx_ZVDFa.webp)](/_astro/changelog-1121-docs-interface-dark.CNCYXqnx.png)

**See a name's documentation by resting the pointer on it**

It comes from the language server, with links to the declaration and usages.

*@roblaszczak*

### New

* **Use OpenCode everywhere you use Claude Code, the Concierge included**

  Sign in once from bento; it runs in every sandbox and remote environment, and after you quit bento.

  *@roblaszczak*

* **Choose each part of a sandbox's network, and verify what it lets through**

  *@roblaszczak*

* **Format a file with ⌥⌘L, or on save**

  *@roblaszczak*

* **Read any commit of main or the branch in the Branch window**

  *@m110*

* **Decide what agents may change, also right from their request**

  *@roblaszczak*

### Changed

* **See what each budget in Settings › Usage is set on, and change it there**

  *@roblaszczak*

* **See when a space's space.yml waits for your review, on its tabs**

  *@m110*

* **Agents can propose changes in other spaces they see, and commands for your Mac**

  *@roblaszczak*

* **A remote Docker or VM space without a network set runs at Internet**

  It no longer reaches the machine's ports and local network; tick them in Settings › Sandbox if you need them.

  *@roblaszczak*

* **A network made of your own parts needs bento 0.2.3 everywhere**

  *@roblaszczak*

### Fixed

* **Thai and other scripts show as letters, not empty boxes**

  *@roblaszczak*

* **The Restart bar no longer comes back right after you restart an agent**

  *@roblaszczak*

* **Agents start on Linux with Podman as the Docker engine**

  *@roblaszczak*

* **See why an agent didn't start when bento's daemon refused it**

  *@roblaszczak*

* **Codex agents start again with "Keep agents running" on**

  *@roblaszczak*

* **Run Claude Code, Codex or OpenCode in Docker without installing it on your Mac**

  *@roblaszczak*

* **The local network in Docker and the VM no longer opens your Mac**

  *@roblaszczak*

* **bento's GitHub sign-in goes only to pushes and fetches to github.com**

  *@roblaszczak*

* **Push and fetch with the passwords your git already has**

  *@roblaszczak*

* **No more freezes of seconds when agents start, or right after bento starts**

  *@roblaszczak*

1 more fixed ↓

* **Smaller fixes and improvements**

  *@roblaszczak, @m110*

## 0.2.1 {#v0-2-1}

17 December 2026

### Fixed

* **bento opens on minimal Linux desktops, such as i3 on Debian or Ubuntu**

  The .deb and .rpm packages now install the OpenGL ES library bento draws its window with. The AppImage and the archive name the missing library and the command that installs it.

  *@roblaszczak*

* **No more freezes in the first second after bento starts**

  Up to 0.8 seconds, when many agents connected to their MCP servers at once.

  *@roblaszczak*

* **A downloaded archive can't write outside the folder it unpacks into**

  For language servers and for tools an agent suggests for the sandbox.

  *@roblaszczak*

## 0.2.0 {#v0-2-0}

17 December 2026

### Highlights

[![A repository you clone can't run anything on your Mac until you allow it](/_astro/changelog-1100-space-file-diff-ask-dark.RPbzB2Tt_Z1SjTgN.webp)](/_astro/changelog-1100-space-file-diff-ask-dark.RPbzB2Tt.png)

**A repository you clone can't run anything on your Mac until you allow it**

What .bento/space.yml sets (commands, secrets, sandbox openings, other gateways) waits for one Allow, shown as a diff of exactly what it asks for, with what runs code and what sends requests elsewhere listed first. It holds in every sandbox, on a remote environment and for every agent program. New Space offers Restricted or Trusted, and a Trusted repository applies its file without asking. After the update each space asks once, and what it used before keeps working until you answer.

*@m110, @roblaszczak*

[![See the language server's errors right in the editor](/_astro/changelog-1106-code-problems-dark.gHdiy1oT_21ancY.webp)](/_astro/changelog-1106-code-problems-dark.gHdiy1oT.png)

**See the language server's errors right in the editor**

Underlined in the code, marked beside the line, counted in the status bar and listed in Find. Agents read the same list.

*@roblaszczak*

[![Get the Java or .NET SDK a project needs with one press](/_astro/changelog-1095-fix-java-dark.CRjx0nVv_yV9oX.webp)](/_astro/changelog-1095-fix-java-dark.CRjx0nVv.png)

**Get the Java or .NET SDK a project needs with one press**

The editor offers it, for example Get Java 17. It comes from Adoptium or Microsoft, checked against their hash, and stays in bento's own folder.

*@roblaszczak*

### New

* **Get bento's updates with your system's updates**

  Install it as a .deb or .rpm, which adds bento's apt or dnf repository, as an AppImage, or with a PKGBUILD for Arch, on amd64 and arm64. For a package, the Update button opens a terminal tab with the update command typed, for you to run.

  *@roblaszczak*

* **Update bento with one button, also when you installed it without Homebrew**

  From the install script, as an AppImage, or as an archive or a Bento.app you unpacked by hand. On Linux the update checks the release's signature first.

  *@roblaszczak*

* **Work with your self-hosted GitLab or GitHub Enterprise**

  bento recognises the server on first use. One it can't identify offers Use as GitLab, Try Again and Not Supported, and Settings › GitLab lists each server with its kind. Pull requests, issues and sign-in use the host's own words.

  *@m110*

* **Set up a fresh worktree's dependencies from the editor**

  When node_modules, .venv, vendor or compile_commands.json is missing, a strip over the file runs the project's own set-up command in a shell tab.

  [![Set up a fresh worktree's dependencies from the editor](/_astro/changelog-1103-setup-dark.BPKJVYRS_iFdwh.webp)](/_astro/changelog-1103-setup-dark.BPKJVYRS.png)

  *@roblaszczak*

* **Jump into the source of a library or of the JDK with Cmd+B**

  Search Everywhere opens it too, read-only, also when it is packed in an archive.

  *@roblaszczak*

* **Know why the editor finds nothing when a language server can't work**

  A sentence over the file says what is wrong, with Show Log. It used to say nothing.

  *@roblaszczak*

* **See your branch against its base in the Branch window, Cmd+3**

  From local git, with its commits folded in one row and its files in a tree. The Commit window moves to Opt+Cmd+K, and a second press hides it.

  *@m110*

* **Review a commit an agent opens for you, and comment on it**

  It opens in a Commit tab of its own with its files and diff, and your comments there go to the agent.

  *@roblaszczak*

* **Run agents on your own server for a repository with no origin remote**

  A space without an origin remote, or a plain folder of this Mac, can start worktrees and agents on a remote environment: bento sends the branches itself.

  *@roblaszczak*

* **Let each agent sign in to its MCP servers itself, also in a sandbox**

  A switch in Settings › MCP Sign-ins picks between through bento and each agent on its own, which asks once and names the costs. The sign-in page reaches your browser and comes back to the sandbox, and a Client Secret typed into the ask keeps the address you added in Google Cloud.

  *@roblaszczak*

8 more new ↓

* **Get answers about bento that match the version you run**

  Agents and the Concierge, bento's own assistant, search and read bento's docs from its tools, with no network.

  *@roblaszczak*

* **Let an agent propose adding a repository you don't have in bento yet**

  It asks to add it as a space, for you to approve.

  *@roblaszczak*

* **Hide the tool windows you never use from the sidebar**

  Keep in Sidebar is in each tool window's menu and under Settings › General. A hidden window still opens by its key, from Search or from a link.

  *@m110*

* **Write feedback with room for your text and pictures**

  Share Feedback is a tab of its own, and says at the top that the report will be public.

  *@roblaszczak*

* **Reach Recent Tabs and Feedback from the title bar**

  Feedback shows a speech bubble and its name, or the bubble alone in a narrow window.

  *@roblaszczak*

* **Find the worktree or agent on screen in the sidebar with one click**

  A crosshair in the Spaces and Agents headers selects it and scrolls to it, as Opt+F1 does.

  *@roblaszczak*

* **See what runs in a shell tab at a glance**

  The tab shows the running tool's mark, such as Node, Docker, Go or git, and a dot once a command has run for 10 seconds.

  *@roblaszczak*

* **Show only the files you changed in the Worktree window**

  Hide Unchanged Files is in its funnel menu.

  *@m110*

### Changed

* **A repository can't start its MCP servers until you allow them**

  This holds with a sandbox and without, even when the repository's own Claude Code settings turn them all on. A server whose definition changed asks again. OpenCode still loads a project's servers by itself.

  *@m110*

* **A budget hold no longer freezes an agent all night in silence**

  The held request ends after 10 minutes with bento's own sentence, each hold rings once wherever you are, and a balloon warns when you send to an agent near its budget. Also for agents kept running in the background and on remote environments.

  *@roblaszczak*

* **A start that fails gives back your words and everything you picked**

  The New Worktree sheet keeps them, also after you quit. The sheet says before Start what will stop it.

  *@roblaszczak*

* **A restart after an update never stops an agent it can't start again**

  While nothing holds it up it is one line in the status bar, and the balloon lists only the agents that hold it up, with why.

  *@roblaszczak*

* **Change an agent's proposed start before it runs**

  It opens as the New Worktree sheet, filled with the agent's choices, model and effort included. It waits for a pause, never opens over another sheet, comes back after a restart, and Esc keeps your choices on its card.

  *@roblaszczak*

* **Fork a conversation at once, even in the middle of a turn**

  Fork Conversation starts right away, and the agent goes on with its turn.

  *@roblaszczak*

* **Move an agent without stopping its turn**

  Move Now lets the agent go on until the place it moves to is ready. It used to stop the turn and wait for the whole repository to be copied.

  *@roblaszczak*

* **bento opens faster**

  The window opens while the agents load, the shown tab's shell starts before the first frame, and the agents' last screens and Claude Code's check take less work.

  *@roblaszczak*

* **New agents on a remote environment start faster**

  Your \~/.claude goes over several files at once, and what Claude Code downloads or deletes by itself stays behind.

  *@roblaszczak*

* **Search Everywhere acts on what you were working on**

  The row you were on comes first, each result names its target and key, and a row that can't run stays below, greyed, with why. Typing "fork" lists the actions of the agent in view once.

  *@roblaszczak*

24 more changed ↓

* **Budget warnings say what each answer covers and for how long**

  Hold This Agent or Always Hold at 20% an Hour, and Only Tell Me at 50% in 12 Hours. Raise goes up five points, with Set Its Budget… beside it.

  *@roblaszczak*

* **Allowing your skills folder brings in only the links you choose**

  Skills: Write no longer brings every link in the folder that leads somewhere else. Settings names those links when you allow it, and the ones you choose come along, read-only.

  *@m110*

* **Pick the account each agent type starts on in one place**

  Settings › Accounts opens on a New agents group: the account each agent type starts on, each OpenCode provider's, and the agent for new spaces. A search for "default account" finds it.

  *@roblaszczak*

* **A start stuck past its usual time offers Try Again**

  It gives up the stuck build and starts anew. Restarting an agent whose start is under way does the same.

  *@roblaszczak*

* **Kotlin's language server keeps working after its build expires**

  It installs in its newest version, because JetBrains' builds stop working about a month after they are made. One that expired says so and offers Update.

  *@roblaszczak*

* **See how long a language server's download will take**

  It shows the speed and the time left, and a server starts again by itself when the project's toolchain changes.

  *@roblaszczak*

* **Spaces rows show their marks without numbers, each with its own card**

  "±" and "↓" show their card after a pause or a click. A click on a mark never opens its worktree, the pull request's icon opens the pull request, pull request numbers and your own commits show by default, and a worktree's files chevron shows only under the pointer.

  *@m110*

* **The Pull Requests window is now the GitHub window, or GitLab's**

  Its lists sit behind one switch, and one pull request opens in their place.

  *@m110*

* **Settings saves and closes even with a wrong value in it**

  The wrong value holds back only itself.

  *@roblaszczak*

* **See what a sandbox lacks, and add it all with one press**

  New Space and Settings › the space › Sandbox name the missing tools first, with Add All and an Undo on each row.

  *@m110*

* **Set up a remote environment in a narrow pane**

  The five steps sit in one group, what is already there shows as chips, the sudo lines fold, and one footer holds Start Setup or Continue Setup.

  *@m110*

* **Hide asleep agents, and those idle for over a day**

  Hide Asleep and Hide Idle for Over a Day join Hide Idle in the Agents list's funnel menu. What needs you never hides.

  *@roblaszczak*

* **The Agents list keeps each row's branch in view beside a long title**

  A long branch is cut in the middle, and shows whole under the pointer.

  *@roblaszczak*

* **Needs you is a pill in the status bar that stays, muted, at zero**

  It reads "Needs you N", and the usage strip is one button.

  *@m110, @roblaszczak*

* **Fold a space or worktree row with a double-click**

  Every pair of presses toggles it, as its chevron does. A folder in the file tree needs its presses within 250 ms.

  *@m110*

* **Rename a space or worktree with Shift+Cmd+R**

  The key works in Spaces, where Shift+F6 no longer renames them.

  *@m110*

* **The move sheet says whether each file git ignores goes or stays**

  *@roblaszczak*

* **Settings › the space › Tools and permissions is now MCP and permissions**

  *@roblaszczak*

* **Settings, tooltips, sheets, banners and notices read plainer and shorter**

  *@m110*

* **Key hints under popups and dialogs name only the keys you can't guess**

  A confirm sheet's buttons carry Esc and Return, and Settings' shortcut recording names only Backspace to remove and the prefix key.

  *@m110*

* **The pointing hand shows only over links**

  Marks, values that open a menu, radio circles and check boxes show a hover instead.

  *@m110*

* **Every check box looks the same, and a feedback row's name ticks it**

  *@m110*

* **A restart names a lost MCP server plainly**

  As "no jetbrains MCP server", not as something the agent gets.

  *@m110*

* **The box of changed lines matches the cards and plain buttons**

  *@m110*

### Fixed

* **An agent can't use a link in its worktree to reach files outside it**

  bento no longer follows such a link to read or change a file: in New, Paste, Delete, Rollback and their Undo, diffs, Find in Files, uploads to GitHub or GitLab, messages to other agents, moves to a remote environment and building a space's image.

  *@m110*

* **Docker and VM sandboxes refuse a folder an agent swapped for a link**

  They check the folders they mount before every start, and the agent's tab names what was left out.

  *@m110*

* **An agent in the Mac's sandbox can't widen its next start through links**

  Swapping a folder it writes for a link, or renaming a folder above it away, no longer works, and a move no longer copies files through a link the agent planted.

  *@m110*

* **Sandboxed agents in shell tabs and their MCP servers follow the network rule**

  No local network and Listed no longer reach the Mac's localhost and LAN, in any spelling such as IPv6 and NAT64, and an agent restored after a restart keeps the rule its sandbox started with.

  *@m110*

* **Git on your Mac won't run commands an agent planted in a worktree**

  A submodule's filter or upload-pack no longer runs from a worktree an agent wrote, also when starting from a folder set aside or committing. A push remote, branch or ref that starts with "-" is refused.

  *@m110*

* **A repository's MCP server isn't contacted before you allow it**

  No variable of your computer is filled into its address or headers, and changing which variable an allowed header names asks again.

  *@m110*

* **A repository's space.yml can't make bento's tool installer run a command**

  Nor can it install another package under a tool's name.

  *@m110*

* **Your GitHub sign-in goes only to GitHub's own download hosts**

  An address that only looks like GitHub's, such as other.example?.githubusercontent.com, or a redirect to another host no longer gets it.

  *@m110*

* **GITLAB_TOKEN and GH_TOKEN go only to their own hosts**

  GITLAB_TOKEN to gitlab.com or the host GITLAB_HOST names, GH_TOKEN to github.com, never to a host a remote or a link names. A self-managed GitLab signs in with glab or bento's sign-in unless GITLAB_HOST is set.

  *@m110*

* **An MCP call that names a key twice is refused**

  This holds in any letter case, so bento and the server can't read it two different ways.

  *@m110*

35 more fixed ↓

* **Typing and scrolling stay smooth while agents run big builds**

  Saving bento's state no longer drops frames either.

  *@roblaszczak*

* **No more freezes of up to two seconds on paste, on links and at launch**

  On Cmd+V, a Cmd+click on a link or file, a launch with agents on remote environments, a starting agent's restart ask, the Branch window of a repository with thousands of commits, and a pull or checkout that changes .bento/space.yml.

  *@roblaszczak, @m110*

* **A maximized window on a second display scrolls at full speed again**

  It dropped most of its frames, on macOS.

  *@roblaszczak*

* **A spent usage week no longer holds agents whose model doesn't draw on it**

  A spent Fable week no longer shows the red limit pill or holds an Opus agent, and an agent that moves to another model is judged again at once.

  *@roblaszczak*

* **An agent is no longer held all night on a usage week stuck at 97%**

  What waits for a reading counts no more than the week has left.

  *@roblaszczak*

* **Budgets hold for a Claude plan used only on remote environments**

  When the usage endpoint refuses its token, the meter comes from the server's window.

  *@roblaszczak*

* **Quitting no longer cuts off an answer an agent is still giving**

  For an agent kept running in the background, bento waits for the answer quietly, up to 5 minutes.

  *@roblaszczak*

* **Resizing a window no longer copies the last answer into the scrollback**

  This happened when Claude Code repaints inline. Clear Buffer (Cmd+K) no longer moves a program's box and footer.

  *@roblaszczak*

* **An agent goes on with its turn after a restart or a move, without your typing**

  Restart Now, a move to another account and a cut Move Now wake it with bento's words, also on a remote environment.

  *@roblaszczak*

* **Keys you type while bento wakes an agent no longer jump ahead of its words**

  They wait and follow, with Return when you pressed it.

  *@roblaszczak*

* **Agents in Docker start again after your Mac restarts**

  bento looked for Docker before it was up and left them stopped.

  *@roblaszczak*

* **An agent no longer stays Working for 10 minutes after a subagent reports**

  A restart waiting for the turn no longer waits with it either.

  *@roblaszczak*

* **An Agents row's time counts from your answer to the agent's question**

  A subagent's hand-back no longer counts as your prompt.

  *@roblaszczak*

* **Sounds no longer ask for the microphone**

  Don't Allow no longer takes the microphone from programs in your tabs. The system plays the sound now, up to 30 seconds.

  *@roblaszczak*

* **Paste pictures into the Concierge's chat**

  Both Cmd+V and Ctrl+V work.

  *@roblaszczak*

* **A sent card no longer hides over the Overview and takes every click**

  The Overview is the board of your agents' cards.

  *@roblaszczak*

* **Moving an idle agent off a remote environment no longer stops for no reason**

  This happened when Docker had already removed its container.

  *@roblaszczak*

* **bento no longer says another account signed in when nobody did**

  *@roblaszczak*

* **The built-in demo's zoom no longer stutters**

  *@roblaszczak*

* **Updating main over a merge is quick and stops on no conflict it resolved**

  Updating main from origin/main where main holds a merge now merges instead of replaying it.

  *@roblaszczak*

* **A background shell tab remembers its folder across a Mac restart**

  A relative link in it resolves there, and its dot goes away when its command ended while bento was restarting.

  *@m110, @roblaszczak*

* **The Pull Requests window no longer offers a pull request of the default branch**

  *@m110*

* **A merge request with no size shows its file count, not "+0 −0 · 0 files"**

  *@m110*

* **GitLab sign-in and merge requests work with an ssh alias as the remote**

  A remote like git\@alias:group/project.git is read as the host the alias in \~/.ssh/config leads to.

  *@m110*

* **The C# language server starts with a .NET installed by Homebrew**

  Java files keep their colours when the language server answers first.

  *@roblaszczak*

* **Comments and replies on a repository outside GitHub no longer go to GitHub**

  *@m110*

* **Move an agent to a remote environment that has no clone of its space yet**

  It used to be greyed out.

  *@roblaszczak*

* **A freeze or a package added on New Space or the Sandbox page now runs**

  *@m110*

* **Renaming an account keeps the first letter you type**

  Return renames it.

  *@m110*

* **A click on a tab no longer shifts its letters or the tabs after it**

  Its title is cut at the same letter in front and behind.

  *@m110*

* **Each Pull Requests list keeps its own scroll**

  Settings' sidebar also scrolls apart from the Keymap rows.

  *@m110*

* **A link's underline and press area end where its words do**

  *@m110*

* **A usage row's words sit in the middle of the row**

  Info's keys no longer touch Shell in This Sandbox.

  *@m110*

* **Restart to update? no longer lists agents that restart anyway**

  They restart for an MCP change, so it no longer reads as if updating restarts them.

  *@roblaszczak*

* **Space picks the highlighted row in menus with a filter field**

  Such as the space menu on the New Worktree sheet, instead of typing a blank into the field.

  *@roblaszczak*
