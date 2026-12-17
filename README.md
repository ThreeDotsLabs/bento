<p align="center">
  <img src="docs/images/bento.svg" width="96" height="96" alt="Bento's app icon">
</p>

<h1 align="center">Bento</h1>

<p align="center">
  <b>Stop alt-tabbing between your terminal, IDE and browser.</b>
</p>

<p align="center">
  Bento is an agent multiplexer and a full IDE in one window,<br>
  built from scratch for agentic development.
</p>

<p align="center">
  <a href="https://bento.threedots.tech">Website</a> ·
  <a href="https://bento.threedots.tech/docs/">Docs</a> ·
  <a href="#install">Install</a> ·
  <a href="https://github.com/ThreeDotsLabs/bento/releases">Releases</a>
</p>

<p align="center">
  <a href="https://github.com/ThreeDotsLabs/bento/releases"><img src="https://img.shields.io/github/v/release/ThreeDotsLabs/bento?include_prereleases" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/ThreeDotsLabs/bento" alt="License"></a>
</p>

<p align="center">
  <img src="docs/images/agents.png" alt="Bento's window: worktrees and agents listed on the left, and an agent's terminal beside them. The agent has fixed a bug and asks a question.">
</p>

Bento runs coding agents alongside a code editor, diff viewer, and
terminals. You can start a task, inspect what the agent changed, leave
comments for it, and open a pull request without leaving the app.

It's built for backend engineers who want to understand and own the code
they ship, even when an agent writes it.

Bento is free, open source, and doesn't require an account. It's in beta
and runs on macOS and Linux.

## Install

**macOS** (Apple silicon, macOS 12 or later):

```sh
brew install --cask threedotslabs/tap/bento
```

Or download [Bento-arm64.zip](https://bento.threedots.tech/dl/latest/Bento-arm64.zip),
unpack it, and move `Bento.app` to Applications. Intel Macs aren't
supported.

**Linux** (amd64 and arm64, Wayland or X11, glibc 2.28 or later):

```sh
curl -fsSL https://bento.threedots.tech/install.sh | sh
```

The [install script](scripts/linux/install.sh) downloads the latest
release, checks its signature, and puts `bento` in `~/.local/bin`. It
doesn't need `sudo`.

Packages for Debian, Ubuntu, Fedora, RHEL, openSUSE, and Arch, as well as an AppImage
and `.tar.gz`, are also available. See the
[install guide](https://bento.threedots.tech/docs/start/install/) for all
options, updates, and uninstall instructions.

You'll also need at least one supported agent installed (Claude Code,
Codex, or OpenCode), though you can set that up after installing Bento.

Windows support is coming soon.
[Subscribe to the newsletter](https://bento.threedots.tech/#newsletter)
to get notified when it's ready.

## What Bento does

### Run many agents at once

![Bento's Overview: six agents on one board, each in its own worktree. Two of them wait for you, four are working.](docs/images/overview.png)

- **One worktree and agent per task.** Describe what you want to do and
  press Return. Bento generates a branch name from your prompt, creates a
  git worktree, and launches the agent, so you don't have to stash
  changes or open another window.
- **See which agent needs attention.** The Agents list shows what each
  agent is doing and highlights in red when one is waiting on you for an
  answer, a permission, or a review. The Overview shows all active
  terminals on one screen.
- **Use your existing agents and subscriptions.** Claude Code, Codex, and
  OpenCode are supported natively via their official CLIs and logins
  (Claude and ChatGPT plans), as well as API keys and gateways like
  OpenRouter or LiteLLM.
- **Run agents on remote servers.** Connect to any Linux server over SSH.
  Your MCP servers, skills, and `CLAUDE.md` are synced to the remote
  environment while your SSH keys remain local, and agents keep running
  after you close your laptop.
- **Split work across multiple agents.** Paste a list of tasks or ask an
  agent to build something in a new worktree. Bento suggests a branch and
  an agent for each task, and waits for your confirmation before starting
  them.

### Read the code in a real editor

When agents write most of the code, you spend most of your time reading
and navigating it.

![Bento's editor with a list of the five implementations of an interface, opened over the code.](docs/images/editor.png)

- **Code navigation.** Go to Declaration, Go to Implementation, Find
  Usages, and Go to Symbol via language servers.
- **Broad language support.** Go, TypeScript, JavaScript, Rust, Python,
  C, C++, Java, Kotlin, C#, PHP, Swift, and shell. Bento detects
  installed language servers or offers to install them.
- **Familiar keybindings.** Standard IDE shortcuts out of the box, tmux
  bindings for panes, and optional Vim motions. Over 300 actions are
  available, and every one can be rebound.

### Review and ship without leaving the window

![Bento's review of a change of 99 files: the commit, push and pull request as steps, the files sorted by importance, and a note for the agent on one line of the diff.](docs/images/review.png)

- **Large diffs without lag.** Diffs are read directly from local git, so
  changes spanning thousands of files still open smoothly. Files are
  sorted by importance, with generated and repetitive changes folded by
  default.
- **Send review comments to the agent.** Leave a comment on any line in
  the diff and send it directly back to the agent that made the change.
- **Commit, push, and open PRs in one place.** Committing, pushing, and
  creating a pull request happen in a single flow where you can edit the
  commit message and PR description before approving each step.
- **GitHub and GitLab integration.** Pull requests and merge requests
  open in the same review view, and failed CI checks can be sent to an
  agent with one click.

### Keep agents in a sandbox

Agents can accidentally modify or delete files outside the project, or be
tricked by a skill or extension into reading credentials. Sandboxing
keeps them away from your SSH keys and home directory.

- **macOS sandbox** (Seatbelt, macOS only): blocks writes outside the
  worktree and reads of `~/.ssh`, cloud credentials, and the Keychain.
- **Docker**: runs the agent in a container with an isolated home
  directory.
- **Private VM** (Lima): a dedicated Linux VM per project (beta).

On Linux, you choose between Docker and the Private VM.

By default, git is read-only inside sandboxes, so commits and pushes
still require your approval.
[How the sandbox works](https://bento.threedots.tech/docs/how-it-works/sandbox/)
lists what each sandbox stops and what it leaves open.

## Native and fast

Bento is written in Go. Its UI is built with [Gio](https://gioui.org) and
drawn on the GPU using Metal on macOS and Vulkan or OpenGL ES on Linux,
with no Electron or JVM. Terminal tabs are powered by libghostty, the
same core used by [Ghostty](https://ghostty.org).

On an Apple M5 Max MacBook Pro, Bento's window is ready 0.39 s after
launch, with 48 agents to resume.

## Privacy and security

- Bento collects anonymous usage counters, which you can turn off in
  **Settings › Analytics**. Reports contain numbers only, never code,
  prompts, or file paths. Both the client code and the analytics server
  ([backend/analytics](backend/analytics)) are open source.
  [See what is sent](https://bento.threedots.tech/docs/reference/analytics/).
- [THREAT-MODEL.md](THREAT-MODEL.md) outlines what Bento protects against
  and what remains your responsibility.
- [SECURITY.md](SECURITY.md) explains how to report security
  vulnerabilities (please don't open a public issue).
- Releases are built in CI from tagged commits with build provenance
  attestations. See [VERIFYING.md](VERIFYING.md) for instructions on
  verifying downloads.

## Build from source

You need Go (the version in [go.mod](go.mod)) and a C compiler.

```sh
git clone https://github.com/ThreeDotsLabs/bento.git
cd bento
make        # builds ./bento
make app    # macOS only: builds Bento.app
```

On Debian and Ubuntu, install these packages first:

```sh
sudo apt-get install gcc pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
  libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev \
  libxcursor-dev libvulkan-dev
```

## Bugs, ideas, and contributing

We don't accept pull requests, as this repository is a release mirror of
our private repo (one commit per release). If you run into a bug or have
a suggestion, please
[open an issue](https://github.com/ThreeDotsLabs/bento/issues) or use
**Help › Share Feedback…** inside Bento.

See [CONTRIBUTING.md](CONTRIBUTING.md) for details on what to include in
a bug report.

## Who we are

We're Robert and Miłosz from [Three Dots Labs](https://threedots.tech),
the creators of [Watermill](https://github.com/ThreeDotsLabs/watermill),
the most popular Go library for building event-driven services. We use
Bento every day for our own work with coding agents.

Three Dots Labs is independent and bootstrapped, currently funded by
[our trainings](https://threedots.tech/learn/). The IDE will stay open
source, and we plan to offer secure remote environments as a paid service
later on.

## License

Bento is licensed under the GNU General Public License v3.0 only
(`GPL-3.0-only`). See [LICENSE](LICENSE) and [COPYRIGHT](COPYRIGHT).
Third-party code under `third_party/` retains its own licenses.
