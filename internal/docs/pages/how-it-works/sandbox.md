# The sandbox, and why it is Bento's own

> Bento can run a space's agents in its own sandbox, working the same way for Claude Code, Codex, and OpenCode. Here is what each sandbox type blocks, what it leaves open, and why we built it this way.

Page: https://bento.threedots.tech/docs/how-it-works/sandbox/

## Four places an agent can run {#four-places-an-agent-can-run}

You choose one per space, in Space Settings›​then Sandbox or with [`sandbox.runs-in`](/docs/reference/settings/#sandbox.runs-in). New spaces start with no sandbox, and Bento never falls back to running unsandboxed on its own. If a sandbox can’t start, Bento stops and tells you why.

| Where             | Stops                                                                                                                                    | Leaves open                                                                                                                                                    |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| No sandbox `none` | Nothing.                                                                                                                                 | The agent runs as you, with all your files and keys.                                                                                                           |
| Mac sandbox `mac` | Writes outside the worktree. `~/.ssh`, cloud credentials, the Keychain and browser profiles, even where a broader rule would allow them. | Your localhost and network while the network is Open. Other apps’ environment variables. It shares the macOS kernel, so it doesn’t add kernel-level isolation. |
| Docker `docker`   | Every file Bento does not mount, your keys, git config and hooks, the clipboard. The agent’s container has no Linux capabilities.        | It shares your Mac’s Docker VM with other containers. With the Docker socket granted, it stops nothing.                                                        |
| Private VM `vm`   | Your files outside this space, your Mac’s Docker and its other containers.                                                               | Your localhost and network, unless the network setting is **No local network**. Beta.                                                                          |

## What the sandbox is for {#what-the-sandbox-is-for}

The sandbox is built for everyday mistakes: an `rm -rf` in the wrong folder, a cleanup script that deletes your notes, or a git reset that throws away unpushed work. Those are the failures people run into, and a container stops them well.

It is not built to stop a determined attacker. Someone who takes over your agent through a poisoned dependency or a prompt hidden in an issue has a better target than your laptop: the code you are about to ship. A backdoor in your next release reaches production, and no sandbox can catch that. Reading the change before it merges does, which is why code review sits in the same window as your agents.

### Built to stop

* **Deleting or overwriting files outside the worktree**Only the paths Bento mounts exist inside.
* **Reading your keys**`~/.ssh`, cloud credentials and the Keychain are never mounted.
* **Rewriting git behind your back**`.git/config` and hooks are read-only at every level.
* **Loosening its own sandbox**`.bento` is read-only in every sandbox.

### Not built to stop

* **Malicious code in the change itself**You catch it in review, before you merge.
* **Sending data to the internet**No local network blocks your Mac and private ranges. The rest of the internet stays open.
* **Escaping through a granted Docker socket**The socket controls the engine, and the engine can mount any folder.

## Why Bento’s own sandbox, and not the agent’s {#why-bentos-own-sandbox-and-not-the-agents}

Claude Code and Codex each have a sandbox of their own. Bento doesn’t rely on either, for three reasons.

* **One boundary for every agent.** A space’s rules apply the same way whether it runs Claude Code, Codex or OpenCode, and Get Info shows the same facts for each.
* **The agent’s own sandbox runs inside the process it guards.** Its hooks and rules belong to the process they limit, and a hook can fail open when that process is killed. An outer container doesn’t depend on the agent behaving.
* **Their limits are known.** Anthropic says Claude Code’s sandbox can read most of the machine, including `~/.ssh`, and that MCP servers and hooks run outside it.

Inside a Bento sandbox, Codex’s own sandbox is turned off on purpose so the two don’t conflict. Bento never adds `--dangerously-skip-permissions` to Claude Code; if your own agent command does, Get Info says so.

## Why Docker is enough {#why-docker-is-enough}

For the mistakes above, a container that sees only the worktree is enough, and it runs on the Docker engine you already have. A microVM per sandbox, like Docker’s own AI sandboxes, mainly protects against container escapes. If you want that extra isolation anyway, the Private VM option gives each space its own Lima VM.

## What a Docker sandbox sees {#what-a-docker-sandbox-sees}

In Docker and the Private VM, only mounted paths exist. Each mount is documented in Bento’s source, and **Get Info › Runs in** lists them for a running agent.

### Read and write

The agent's own work.

* the worktree
* .git objects, refs, logsat the Commit level only
* package cachesas volumes
* \~/.claude/projects/\<folder>the conversation itself

### Read only

What it needs and must not change.

* .bento/the space's settings
* claude, codex, opencodethe versions on your Mac
* /opt/bento/toolsthe space's pinned tools
* CLAUDE.md, agents, skills

### Not there

Hidden unless a setting adds it.

* the space's other worktreessandbox.worktrees
* \~/.ssh, \~/.aws, the Keychain
* your other folderssandbox.folders adds one
* the Docker socketsandbox.docker, with a grant

### Never writable

At any setting.

* .git/config
* the repository's hooks
* another worktree's .git pointer
* .bento/

The mounts of a Docker sandbox at the default settings: git read-only, other worktrees hidden, home config live and read-only.

## The network {#the-network}

A space with **No local network** keeps the agent off your Mac and your local network. The rules use `nftables`, installed by a short-lived container that joins the agent’s network and then exits. Because the agent’s container has no Linux capabilities, nothing inside it can change them. They apply in this order:

1. Loopback, replies and DNS*allow*
2. **Bento's port**, for its tools and the MCP proxy*allow*
3. Addresses in `sandbox.except`*allow*
4. The Mac, as `host.docker.internal`*reject*
5. Private ranges `10/8` `172.16/12` `192.168/16` `169.254/16` `100.64/10` `198.18/15` `0.250.250.0/24` `fc00::/7` `fe80::/10`*reject*
6. The rest of the internet*allow*

HTTPS also goes through Bento’s proxy, which checks the resolved IP address before connecting, so a DNS name pointing to your router is blocked too. An automated test keeps the proxy’s blocked ranges in sync with the firewall.

Limit

**No local network** is not an internet allowlist. An agent can still download from any package registry or post to any public site (though Bento pins the tools it installs itself).

## Check it yourself {#check-it-yourself}

**Verify Sandbox Isolation**, in the agent’s menu, runs a set of escape tests from inside a running sandbox: modifying the repository’s hooks, reaching Bento’s server, using the host’s Docker socket, reading your home folder, and reaching cloud metadata. Each check returns a grade.

* Blocked

  The sandbox stopped it.

* Works

  The escape succeeded. This sandbox does not stop it.

* Through Bento

  It reached its target only through Bento.

* Allowed by a setting

  A setting of this space allows it.

* Limit of this sandbox

  This kind of sandbox can't stop it.

## Limits {#limits}

* Docker and the Private VM can’t build macOS or iOS apps. The Mac sandbox can’t run Docker or Chromium.
* There is no Linux sandbox other than Docker and the VM. The Mac sandbox is macOS’s own `sandbox-exec`.
* Commits and pushes you approve run on the Mac with your git, so the repository’s hooks run outside the sandbox. The commit bar reminds you of this.
* The base image, `debian:trixie-slim`, is not pinned by digest yet.
