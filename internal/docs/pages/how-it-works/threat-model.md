# Threat model: what Bento defends and what it leaves to you

> What an agent can do to your files, keys, and accounts by mistake or via prompt injection, what Bento blocks, and what remains your responsibility.

Page: https://bento.threedots.tech/docs/how-it-works/threat-model/

An agent in a Bento sandbox gets its own worktree (a separate checkout of the repository) and a placeholder where your API key would be. It has no sign-in to GitHub or GitLab. Anything it wants to push or post as you goes on an approval card (a list of steps you review and approve).

| Threat                                                                    | What Bento blocks                                                                                               | What stays with you                                                     |
| ------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| **An agent’s mistake**, such as a command in the wrong folder             | The sandbox limits commands to what Bento mounted for the agent.                                                | Choosing where agents run.                                              |
| **Prompt injection**: hidden instructions in a README, skill, or web page | Your API keys and `~/.ssh` aren’t in the sandbox, and actions that leave your machine wait on an approval card. | Reviewing the card, and choosing the **Network** level.                 |
| **An untrusted repository**                                               | Its `space.yml` and MCP servers require your approval first. Inside a sandbox, git hooks are read-only.         | Choosing the account, **Git**, and **Network** settings for its agents. |
| **A tampered download**                                                   | Bento verifies checksums before keeping any agent binary or tool it downloads.                                  | Packages, custom images, and anything installed by a setup script.      |

With **No sandbox**, an agent runs as your user and can read your keys and push with your git credentials. See [The sandbox](/docs/how-it-works/sandbox/) for what each sandbox setting allows, and [Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/) for how credentials are stored.

## An agent’s mistake {#an-agents-mistake}

Most real-world incidents are simple mistakes: an `rm -rf` in the wrong folder, a cleanup that deletes personal notes, or a git reset that wipes unpushed work. [The sandbox](/docs/how-it-works/sandbox/) lists three public reports of this.

Inside a sandbox, a command can only delete what the agent is allowed to write: its worktree and any extra folders you mounted. With **Git** set to **Read-only**, the agent can’t rewrite repository history either.

## Prompt injection {#prompt-injection}

An agent reads whatever its task points it to: READMEs, issues, web pages, skills, or extensions. Any of those can contain hidden instructions you didn’t write.

[![A Hacker News submission from 30 October 2026 titled "Backdoors in official Claude Code extensions", linking to a post on cyberplace.social.](/_astro/p7.D3X2tGuY_1yzW31.webp)](https://news.ycombinator.com/item?id=50302334)

A public report from October 2026. Click the image to open its source.

Bento doesn’t filter what an agent reads, so an agent following injected instructions is still bound by the same limits:

* No API key, SSH key, or cloud credential is inside the sandbox to steal. A Claude plan is the one exception: `claude` signs in inside the sandbox, so code there can read that sign-in.
* MCP server credentials stay with Bento. Tools marked read-only by their server run automatically; all other calls wait for your approval.
* At **Every port** or **HTTPS**, an agent can still send files it can read (including your code) to external servers. **HTTPS to listed addresses** limits outbound traffic to hosts you explicitly allow.



* In the sandbox: **Agent**. Holds no sign-in to GitHub
* On your Mac: **Bento**. Pushes with your git and your sign-in
* Outside: **GitHub**

1. Agent → Bento: A push, staged with Bento's `push` tool
2. Bento: Shows the push on a card and waits for your **Approve**
3. Bento → GitHub: The push you approved
4. GitHub → Bento: Result
5. Bento → Agent: Result, or that you discarded the card

A push from a sandboxed agent when **Code** on the space's **GitHub** page is set to **Ask**. At **Allow**, Bento pushes the agent's own branch without a card. Force pushes and pushes to the base branch always ask.

The Concierge (Bento’s built-in assistant) reads issues too. Any command it proposes runs only when you approve its card, and anything it pushes or posts always waits on a card.

An agent following injected instructions doesn’t need to escape the sandbox to cause harm. It can hide a malicious change in your code so that it passes a quick review and gets merged into production. No sandbox prevents that; reviewing changes before merging does.

## Untrusted repositories {#untrusted-repositories}

Files inside a repository can ask for more access than its code needs. `.bento/space.yml` can request a looser sandbox, mount extra folders, or define scripts that run on your Mac, and `.mcp.json` can register MCP servers.

Bento asks for your approval before `space.yml` can affect anything on your Mac. When a repository’s `space.yml` configures anything that reaches your Mac, no agent starts in that space until you respond. Clicking **Allow** applies only to the exact values shown; a later commit that loosens any setting asks again.

![watermill's Overview: watermill's space.yml wants to run 4 commands on your Mac, and 2 more things that reach it. The four commands and the Network at host are listed, with the buttons Don't Allow and Allow.](/assets/docs/shots/how-it-works/threat-model/space-yml-review.webp)

A new space's `space.yml` waits for approval, listing every value that would run on your Mac or reach outside the sandbox.

Servers declared in `.mcp.json` require approval the same way. In every sandbox, the repository’s git hooks and `.bento` folder are read-only.

The agent program still reads the repository’s `CLAUDE.md`, `AGENTS.md`, and `.claude/` as instructions. For untrusted repositories, tighten the space settings:

* Set **Runs in** to Docker or a Private VM macOS only.
* Use an API key account instead of a Claude plan.
* Set **Git** to **Read-only**.
* Set **Network** to **HTTPS to listed addresses**.
* Don’t pass any **Secret**, since code in the sandbox can read every secret provided to the agent.

## What Bento installs {#what-bento-installs}

Bento verifies downloads for agents before running them:

| Item           | Verification                                                                                               |
| -------------- | ---------------------------------------------------------------------------------------------------------- |
| Agent binaries | Verified against the SHA-256 checksum published with each release.                                         |
| Space tools    | Verified against per-platform checksums stored in Bento’s lockfile.                                        |
| `packages`     | Not pinned (standard `apt` install). `frozen-packages` pins each package to a Debian snapshot and SHA-256. |

Bento doesn’t verify what a setup script, a custom Dockerfile, or the agent itself installs. For verifying Bento’s own download, see [Verifying a release](/docs/reference/verifying-a-release/).

## Secrets in a commit {#secrets-in-a-commit}

When a commit waits on an approval card, Bento scans the added lines using gitleaks rules. If a line looks like a secret, **Approve** stays disabled until you click **Untick This File** or **Not a Secret**.

![A commit step that reads .env.test, line 3, looks like a GitHub token, with the buttons Untick This File and Not a Secret.](/assets/docs/shots/how-it-works/threat-model/commit-secret.webp)

A suspected secret in a commit disables **Approve** until you exclude the file or mark it as not a secret.

The scanner doesn’t inspect commits made directly with git when **Git** is set to **Read and write**, nor does it inspect outbound network traffic.

## Verify on your machine {#verify-on-your-machine}

Click **Verify** on any space in the **Sandboxes** tab to test 24 escape attempts against that space’s sandbox ([The sandbox](/docs/how-it-works/sandbox/#verify-that-the-sandbox-holds)).

Settings › History logs every change to a setting, space, or permission for 90 days, showing who made it and providing an **Undo This** button.

![Settings › History: a list of changes. The marked row is watermill, Sandbox, Network, from Internet to Internet and your Mac's ports, with Undo This.](/assets/docs/shots/how-it-works/threat-model/history.webp)

**Settings › History** records who made each change and why, with an **Undo This** button.

## Report a vulnerability {#report-a-vulnerability}

See the [security policy](/docs/reference/security-policy/) for how to report a vulnerability and what to expect. The following are out of scope:

* Anything done by an agent running with **No sandbox**.
* Anything done through `space.yml` in a repository you marked **Trusted**.
* Anything another process running as your user (or root on a remote machine) can do.
* Escapes from the macOS sandbox, Docker, or the VM hypervisor itself. Bento is responsible for how it configures them. On Linux desktops, Docker usually runs as root, so a container escape grants root access on the host.

The repository’s [THREAT-MODEL.md](https://github.com/ThreeDotsLabs/bento/blob/main/THREAT-MODEL.md) lists every entry point.
