# Threat model: what Bento defends and what it leaves to you

> What an agent can do to your files, keys and accounts, by mistake or on someone else's instructions: each threat with what Bento puts in its way and what stays with you.

Page: https://bento.threedots.tech/docs/how-it-works/threat-model/

An agent in a Bento sandbox gets its worktree, its own checkout of the repository, and a stand-in where your API key would be. It gets no sign-in to GitHub or GitLab. What it wants to push or post as you goes on a list of changes you approve, called a card.

| Threat                                                                                    | What Bento puts in its way                                                                          | What stays with you                                       |
| ----------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- | --------------------------------------------------------- |
| **An agent’s mistake**, such as a command in the wrong folder                             | The sandbox. The command reaches only what Bento put there for the agent.                           | Picking where agents run.                                 |
| **Prompt injection**: instructions an agent picks up from a README, a skill or a web page | Your API keys and `~/.ssh` aren’t in the sandbox, and what leaves as you waits on a card.           | Reading the card, and the **Network** level.              |
| **A repository you don’t trust**                                                          | Its `space.yml` and its MCP servers wait for your answer. In a sandbox its git hooks are read-only. | The account, **Git** and **Network** you give its agents. |
| **A download that isn’t what it claims**                                                  | Bento keeps an agent program or a tool it downloads only when the checksum matches.                 | Packages, the image, and what a setup script installs.    |

With **No sandbox** an agent runs as you: it can read your keys and push with your own git. What each sandbox setting opens is on [The sandbox](/docs/how-it-works/sandbox/), and who holds each key on [Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/).

## An agent’s mistake {#an-agents-mistake}

What goes wrong in practice is a mistake: an `rm -rf` in the wrong folder, a cleanup that deletes your notes, a reset that throws away unpushed work. [The sandbox](/docs/how-it-works/sandbox/) shows three public reports of it.

In a sandbox the command deletes only what the agent may write: its worktree and what the space’s settings add. At **Git** **Read-only** the agent can’t rewrite the repository’s history either.

## Prompt injection {#prompt-injection}

An agent reads what its task puts in front of it: a README, an issue, a web page, a skill or an extension you installed. Any of them can carry instructions you never read.

[![A Hacker News submission from 30 October 2026 titled "Backdoors in official Claude Code extensions", linking to a post on cyberplace.social.](/_astro/p7.D3X2tGuY_1yzW31.webp)](https://news.ycombinator.com/item?id=50302334)

A public report from October 2026. The picture opens its source.

Bento doesn’t filter what an agent reads. An agent that follows such text still works inside the same limits:

* No API key, ssh key or cloud credential is in the sandbox to send away. A Claude plan is the exception: claude signs in inside the sandbox, so code there can read that sign-in.
* An MCP server’s credential stays with Bento. A tool its server marks read-only runs, and any other call waits for you.
* At **Every port** and at **HTTPS**, an agent can send what it can read, your code included, to any server. **HTTPS to listed addresses** narrows that to the addresses you list.



* In the sandbox: **Agent**. Holds no sign-in to GitHub
* On your Mac: **Bento**. Pushes with your git and your sign-in
* Outside: **GitHub**

1. Agent → Bento: A push, staged with Bento's `push` tool
2. Bento: Shows the push on a card and waits for your **Approve**
3. Bento → GitHub: The push you approved
4. GitHub → Bento: Result
5. Bento → Agent: Result, or that you discarded the card

A push from a sandboxed agent while **Code** on the space's **GitHub** page says **Ask**. At **Allow**, Bento pushes the agent's own branch without a card. A forced push, or one to the base branch, still asks.

The Concierge, Bento’s own assistant, reads issues too. A command it writes runs only from its card, and what it pushes or posts always waits on a card.

An agent that follows such instructions would not need to break out of its sandbox. It can change your code, hide the change well enough to pass a quick review, and reach production through your own merge. No sandbox stops that. Reading the change before you merge it does.

## Untrusted repositories {#untrusted-repositories}

A repository’s own files can ask for more than its code needs. `.bento/space.yml` can name a looser sandbox, a folder to mount or a script that runs on your Mac, and `.mcp.json` can add a server.

Bento asks you before `space.yml` can change anything on your Mac. When the file sets something that reaches your Mac, no agent starts in the new space until you answer. Your **Allow** holds for the exact values shown: a later commit that loosens one waits for you again.

![watermill's Overview: watermill's space.yml wants to run 4 commands on your Mac, and 2 more things that reach it. The commands, the Network at host and the Extra folder \~/.aws are listed, with the buttons Don't Allow and Allow.](/assets/docs/shots/how-it-works/threat-model/space-yml-review.webp)

A new space's `space.yml` waits for you, and each value says what it would run on your Mac or open past the sandbox.

A server from the repository’s `.mcp.json` waits the same way. In every sandbox the repository’s git hooks and its `.bento` folder are read-only.

The agent program still reads the repository’s `CLAUDE.md`, `AGENTS.md` and `.claude/` as instructions. So give such a repository’s agents less to reach:

* **Runs in** at Docker, or at a Private VM macOS only.
* An API key account in place of a Claude plan.
* **Git** at **Read-only**.
* **Network** at **HTTPS to listed addresses**.
* No **Secret**: code in the sandbox can read every secret you gave the agent.

## What Bento installs {#what-bento-installs}

Bento verifies what it downloads for an agent before the agent runs it.

| Bento installs    | Verified by                                                                                         |
| ----------------- | --------------------------------------------------------------------------------------------------- |
| The agent program | The SHA-256 that its release names.                                                                 |
| The space’s tools | A checksum per platform, kept in Bento’s lock.                                                      |
| `packages`        | Nothing: a plain `apt` install. `frozen-packages` pins each one to a Debian snapshot and a SHA-256. |

Bento doesn’t verify what a setup script, the space’s own Dockerfile or the agent itself installs. For Bento’s own download, see [Verifying a release](/docs/reference/verifying-a-release/).

## Secrets in a commit {#secrets-in-a-commit}

When a commit waits on a card, Bento scans the lines it adds with gitleaks’ rules. A line that looks like a key holds **Approve** until you pick **Untick This File** or **Not a Secret**.

![A commit step that reads Looks like a GitHub token: .env.test:3, with the buttons Untick This File and Not a Secret.](/assets/docs/shots/how-it-works/threat-model/commit-secret.webp)

A possible secret on a commit step holds **Approve** until you pick one of its two buttons.

The scanner doesn’t see a commit an agent makes with git itself at **Git** **Read and write**, or what an agent sends over the network.

## Verify on your machine {#verify-on-your-machine}

Press **Verify** on a space’s row of the **Sandboxes** tab, and Bento tries 24 ways out of that space’s sandbox ([The sandbox](/docs/how-it-works/sandbox/#verify-that-the-sandbox-holds)).

Settings › History keeps every change of a setting, a space or a permission for 90 days, with who made it and **Undo This**.

![Settings › History: a list of changes. The marked row is watermill, Sandbox, Network, from Internet to Internet and your Mac's ports, with Undo This.](/assets/docs/shots/how-it-works/threat-model/history.webp)

**Settings › History** lists each change with who made it and why, and **Undo This** undoes one.

## Report a vulnerability {#report-a-vulnerability}

The [security policy](/docs/reference/security-policy/) says how to report one and what happens next. These are expected, and the policy doesn’t count them:

* Anything an agent with **No sandbox** does.
* Anything a repository you marked **Trusted** does through its `space.yml`.
* Anything another program running as your user can do, or root on a remote environment’s machine.
* An escape from the macOS sandbox, Docker or the VM itself. Bento answers for how it configures them. On a Linux desktop Docker usually runs as root, so an escape from the container is root on the machine.

The repository’s [THREAT-MODEL.md](https://github.com/ThreeDotsLabs/bento/blob/main/THREAT-MODEL.md) lists every entry point.
