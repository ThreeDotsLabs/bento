# The sandbox: what agents can and can't reach

> What each sandbox environment blocks and allows, how sandbox and network settings work, and how to verify isolation on your own machine.

Page: https://bento.threedots.tech/docs/how-it-works/sandbox/

Agents make mistakes, such as running a command in the wrong directory or deleting too much during cleanup. Inside a Bento sandbox, those commands can only affect the agent’s worktree (its own checkout of the repository). Your home directory and keys aren’t mounted in the sandbox, so an agent can’t read or delete them.

## Where agents can run {#where-agents-can-run}

Each space (a repository or folder open in Bento) runs its agents in one environment, chosen at the top of Space Settings › Sandbox.

| Where agents run                                                              | Blocks                                                                                                                 | Leaves open                                                                                             |
| ----------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| **No sandbox**                                                                | Nothing.                                                                                                               | The agent runs as your user, with access to all your files and keys.                                    |
| **Mac sandbox** (macOS only): macOS's own `sandbox-exec`                      | Writes outside the worktree. Reads of `~/.ssh`, cloud credentials, the Keychain, and browser profiles.                 | Your Mac’s ports and local network until **Network** restricts them. Other apps’ environment variables. |
| **Docker**: a Linux container                                                 | Every file Bento doesn’t mount, including your keys. Your Mac’s ports and local network until **Network** allows them. | Outbound internet access until **Network** restricts it to listed addresses.                            |
| **Private VM** (macOS only, Beta): a Linux VM per space, with its own Docker  | Everything Docker blocks, plus your Mac’s Docker engine and its other containers.                                      | Outbound internet access until **Network** restricts it to listed addresses.                            |
| **Remote environment**: a container on a Linux machine Bento reaches over ssh | Your Mac’s files and keys, since they aren’t on that machine.                                                          | Root on the remote machine can read the repository and any key you send there.                          |

If a sandbox fails to start, the agent doesn’t start either and Bento explains why. Bento never falls back to running unsandboxed. On Linux, Docker is the available sandbox.

**No sandbox**: "Agents run directly on your system and can access everything."

| What                                                  | Can the agent reach it? | How                                                 |
| ----------------------------------------------------- | ----------------------- | --------------------------------------------------- |
| The worktree                                          | Reachable               | Read and write.                                     |
| Your files outside the worktree                       | Reachable               | "the agent sees your whole disk"                    |
| Git's config and hooks                                | Reachable               | "git is fully writable"                             |
| Your keys (`~/.ssh`, cloud credentials, the Keychain) | Reachable               | "it has your whole environment and Keychain"        |
| A Claude plan's sign-in                               | Reachable               | claude's own sign-in on this Mac, as in a terminal. |
| The Docker engine                                     | Reachable               | "the agent uses your Docker, as you"                |

| On the network                                                              | Can the agent reach it? | How |
| --------------------------------------------------------------------------- | ----------------------- | --- |
| "Agents reach what your Mac reaches: nothing is blocked without a sandbox." |                         |     |
| Your Mac's ports                                                            | Reachable               |     |
| The local network                                                           | Reachable               |     |
| The internet                                                                | Reachable               |     |

**Mac sandbox**: "Built into macOS. Writes only in the worktree."

| What                                                  | Can the agent reach it? | How                                                                                                                                          |
| ----------------------------------------------------- | ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| The worktree                                          | Reachable               | Read and write.                                                                                                                              |
| Your files outside the worktree                       | Blocked                 | "writes to the worktree, caches and temp; reads toolchains and the system, not your home"                                                    |
| Git's config and hooks                                | Blocked                 | "enforced by file rules, parent folders pinned" Read-only at every Git level.                                                                |
| Your keys (`~/.ssh`, cloud credentials, the Keychain) | Blocked                 | The profile denies `~/.ssh`, `~/.aws`, `~/.config/gcloud`, `~/Library/Keychains` and the other credential stores, even under a broader rule. |
| A Claude plan's sign-in                               | Reachable               | claude signs in once for every sandbox on this Mac, and the Mac sandbox reads that sign-in's folder.                                         |
| The Docker engine                                     | Blocked                 | "the socket is your whole Mac; Docker through bento comes later"                                                                             |

| On the network                                                                                                                                                                              | Can the agent reach it? | How                                                                                                               |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------- | ----------------------------------------------------------------------------------------------------------------- |
| **Network: Internet and your Mac's ports, the default for Mac sandbox**. "Agents reach services on your Mac and local network."                                                             |                         |                                                                                                                   |
| Your Mac's ports                                                                                                                                                                            | Reachable               |                                                                                                                   |
| The local network                                                                                                                                                                           | Reachable               |                                                                                                                   |
| The internet                                                                                                                                                                                | Reachable               | Every port.                                                                                                       |
| **Network: Internet**. "Internet, your Mac's ports closed, the local network reachable"                                                                                                     |                         |                                                                                                                   |
| Your Mac's ports                                                                                                                                                                            | Blocked                 | "Blocks your Mac's ports but bento's and the ones listed under Ports."                                            |
| The local network                                                                                                                                                                           | Reachable               | "macOS's sandbox can't tell the local network from the internet. HTTPS to listed addresses closes it."            |
| The internet                                                                                                                                                                                | Reachable               | Every port.                                                                                                       |
| **Network: HTTPS and listed ports**. "bento, the ports listed under Ports, and HTTPS anywhere, your local network's included; all other ports are blocked."                                 |                         |                                                                                                                   |
| Your Mac's ports                                                                                                                                                                            | Blocked                 | Except Bento's own port and the ones listed under Ports.                                                          |
| The local network                                                                                                                                                                           | Reachable               | Over HTTPS only.                                                                                                  |
| The internet                                                                                                                                                                                | Reachable               | "Any HTTPS server is reachable: this limits ports, not where code can go."                                        |
| **Network: HTTPS to listed addresses**. "Out only through bento: the addresses listed below, the agent's model, and the MCP servers bento holds for this space, whose writes wait for you." |                         |                                                                                                                   |
| Your Mac's ports                                                                                                                                                                            | Blocked                 | "The Mac sandbox lets only HTTPS out at HTTPS to listed addresses, through bento: another port reaches nothing."  |
| The local network                                                                                                                                                                           | Blocked                 | The one level that closes the local network in the Mac sandbox.                                                   |
| The internet                                                                                                                                                                                | Blocked                 | "A listed site gets whatever the agent sends it." Except the exact names you list. A `*.` entry lets nothing out. |

**Docker**: "A Linux container. Agents can access only what bento mounts there."

| What                                                  | Can the agent reach it? | How                                                                                                                                                                                                      |
| ----------------------------------------------------- | ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The worktree                                          | Reachable               | Mounted read and write.                                                                                                                                                                                  |
| Your files outside the worktree                       | Blocked                 | "only what is mounted exists"                                                                                                                                                                            |
| Git's config and hooks                                | Blocked                 | "the repository's hooks, read-only" At the default Git level `.git/config` is read-only too. At Git: Read and write, agents can change it: where a push goes and which hooks run when you use git there. |
| Your keys (`~/.ssh`, cloud credentials, the Keychain) | Blocked                 | "nothing enters unless listed" Never mounted.                                                                                                                                                            |
| A Claude plan's sign-in                               | Reachable               | "your Claude plan's sign-in for sandboxes on this Mac" Mounted writable, so code in the sandbox can read it. An API key stays out: the agent holds a stand-in.                                           |
| The Docker engine                                     | Asks you                | "none, or your Docker's socket after a confirmation" With the socket inside, agents can mount any folder on your Mac.                                                                                    |

| On the network                                                                                                                                                                              | Can the agent reach it? | How                                                                                                                                                   |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Network: Internet and your Mac's ports**. Every port of the internet, your Mac and the local network.                                                                                     |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Reachable               |                                                                                                                                                       |
| The local network                                                                                                                                                                           | Reachable               |                                                                                                                                                       |
| The internet                                                                                                                                                                                | Reachable               | Every port.                                                                                                                                           |
| **Network: Internet, the default for Docker**. "Internet and bento; your Mac and local network only as listed in Let through."                                                              |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Asks you                | The firewall refuses it. A bar over the agent's tab then offers **Allow ‹address› for This Space**.                                                   |
| The local network                                                                                                                                                                           | Asks you                | Refused in the same way, with the same offer.                                                                                                         |
| The internet                                                                                                                                                                                | Reachable               | Every port. Name servers stay open, so a name the agent asks for can carry data out.                                                                  |
| **Network: HTTPS and listed ports**. "HTTPS to the internet, bento, and the addresses in Let through. Nothing else goes out."                                                               |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Asks you                | The firewall refuses it. A bar over the agent's tab then offers **Allow ‹address› for This Space**.                                                   |
| The local network                                                                                                                                                                           | Asks you                | Refused in the same way, with the same offer.                                                                                                         |
| The internet                                                                                                                                                                                | Reachable               | "Any HTTPS server is reachable: this limits ports, not where code can go."                                                                            |
| **Network: HTTPS to listed addresses**. "Out only through bento: the addresses listed below, the agent's model, and the MCP servers bento holds for this space, whose writes wait for you." |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Blocked                 | Except a port you list in Addresses let through.                                                                                                      |
| The local network                                                                                                                                                                           | Blocked                 | Except an address you list in Addresses let through.                                                                                                  |
| The internet                                                                                                                                                                                | Blocked                 | "A listed site gets whatever the agent sends it." Except the exact names you list. A `*.` entry lets nothing out, and the sandbox has no name server. |

**Private VM**: "A Linux VM per space, with its own Docker."

| What                                                  | Can the agent reach it? | How                                                                                                                                                                                                               |
| ----------------------------------------------------- | ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The worktree                                          | Reachable               | Mounted read and write.                                                                                                                                                                                           |
| Your files outside the worktree                       | Blocked                 | "only this repository is in the VM"                                                                                                                                                                               |
| Git's config and hooks                                | Blocked                 | "enforced by read-only mounts, as in Docker" At the default Git level `.git/config` is read-only too. At Git: Read and write, agents can change it: where a push goes and which hooks run when you use git there. |
| Your keys (`~/.ssh`, cloud credentials, the Keychain) | Blocked                 | "nothing enters unless listed" Never mounted.                                                                                                                                                                     |
| A Claude plan's sign-in                               | Reachable               | "your Claude plan's sign-in for sandboxes on this Mac" Mounted writable, so code in the sandbox can read it. An API key stays out: the agent holds a stand-in.                                                    |
| The Docker engine                                     | Blocked                 | "its own Docker daemon, separate from your Mac's" Your Mac's Docker and its other containers stay out of reach.                                                                                                   |

| On the network                                                                                                                                                                              | Can the agent reach it? | How                                                                                                                                                   |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Network: Internet and your Mac's ports**. "Your Mac's localhost and network: reachable (as in Docker) unless set to Internet or HTTPS and listed ports"                                   |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Reachable               |                                                                                                                                                       |
| The local network                                                                                                                                                                           | Reachable               |                                                                                                                                                       |
| The internet                                                                                                                                                                                | Reachable               | Every port.                                                                                                                                           |
| **Network: Internet, the default for Private VM**. "Internet and bento; your Mac and local network only as listed in Let through."                                                          |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Asks you                | The firewall refuses it. A bar over the agent's tab then offers **Allow ‹address› for This Space**.                                                   |
| The local network                                                                                                                                                                           | Asks you                | Refused in the same way, with the same offer.                                                                                                         |
| The internet                                                                                                                                                                                | Reachable               | Every port. Name servers stay open, so a name the agent asks for can carry data out.                                                                  |
| **Network: HTTPS and listed ports**. "HTTPS to the internet, bento, and the addresses in Let through. Nothing else goes out."                                                               |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Asks you                | The firewall refuses it. A bar over the agent's tab then offers **Allow ‹address› for This Space**.                                                   |
| The local network                                                                                                                                                                           | Asks you                | Refused in the same way, with the same offer.                                                                                                         |
| The internet                                                                                                                                                                                | Reachable               | "Any HTTPS server is reachable: this limits ports, not where code can go."                                                                            |
| **Network: HTTPS to listed addresses**. "Out only through bento: the addresses listed below, the agent's model, and the MCP servers bento holds for this space, whose writes wait for you." |                         |                                                                                                                                                       |
| Your Mac's ports                                                                                                                                                                            | Blocked                 | Except a port you list in Addresses let through.                                                                                                      |
| The local network                                                                                                                                                                           | Blocked                 | Except an address you list in Addresses let through.                                                                                                  |
| The internet                                                                                                                                                                                | Blocked                 | "A listed site gets whatever the agent sends it." Except the exact names you list. A `*.` entry lets nothing out, and the sandbox has no name server. |

**Remote environment**: A Docker container on a Linux machine that Bento reaches over your ssh.

| What                                                  | Can the agent reach it? | How                                                                                                          |
| ----------------------------------------------------- | ----------------------- | ------------------------------------------------------------------------------------------------------------ |
| The worktree                                          | Reachable               | The remote machine's own copy.                                                                               |
| Your Mac's files                                      | Blocked                 | None of them are there. Bento sends the repository, your git name and email, and the agent's settings.       |
| Git's config and hooks                                | Blocked                 | Read-only. Verify Sandbox Isolation tries to change the repository's config and to plant a hook.             |
| Your keys (`~/.ssh`, cloud credentials, the Keychain) | Blocked                 | They stay on your Mac. Bento's ssh connection turns agent forwarding off.                                    |
| A Claude plan's sign-in                               | Reachable               | claude signs in on the remote machine itself, and every agent of that plan there reads the sign-in's folder. |
| The remote machine's Docker                           | Blocked                 | No Docker socket is in the container. Verify Sandbox Isolation checks it.                                    |

| On the network                                                                                                                                                                                        | Can the agent reach it? | How                                                                                                                              |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| **Network: Internet and your Mac's ports**. No rule: what plain Docker reaches, except the machine's own addresses. Bento's server there connects for the agent.                                      |                         |                                                                                                                                  |
| The remote machine's own ports                                                                                                                                                                        | Blocked                 | The machine's own addresses stay refused at every network.                                                                       |
| The remote machine's local network                                                                                                                                                                    | Reachable               |                                                                                                                                  |
| The internet                                                                                                                                                                                          | Reachable               | Every port.                                                                                                                      |
| **Network: Internet**. The internet, and of the local ranges only what you let through. The container has no network of its own: Bento's server there checks each address and connects for the agent. |                         |                                                                                                                                  |
| The remote machine's own ports                                                                                                                                                                        | Blocked                 | The machine's own addresses stay refused at every network.                                                                       |
| The remote machine's local network                                                                                                                                                                    | Asks you                | Bento's server refuses it. A bar over the agent's tab then offers **Allow ‹address› for This Space**, by address, never by name. |
| The internet                                                                                                                                                                                          | Reachable               | Every port.                                                                                                                      |
| **Network: HTTPS and listed ports**. HTTPS to the internet and what you let through, as the firewall of Docker and the Private VM.                                                                    |                         |                                                                                                                                  |
| The remote machine's own ports                                                                                                                                                                        | Blocked                 | The machine's own addresses stay refused at every network.                                                                       |
| The remote machine's local network                                                                                                                                                                    | Asks you                | Bento's server refuses it. A bar over the agent's tab then offers **Allow ‹address› for This Space**, by address, never by name. |
| The internet                                                                                                                                                                                          | Reachable               | "Any HTTPS server is reachable: this limits ports, not where code can go."                                                       |
| **Network: HTTPS to listed addresses**. "Out only through bento: the addresses listed below, the agent's model, and the MCP servers bento holds for this space, whose writes wait for you."           |                         |                                                                                                                                  |
| The remote machine's own ports                                                                                                                                                                        | Blocked                 | The machine's own addresses stay refused at every network.                                                                       |
| The remote machine's local network                                                                                                                                                                    | Blocked                 | Except an address you list in Addresses let through.                                                                             |
| The internet                                                                                                                                                                                          | Blocked                 | "A listed site gets whatever the agent sends it." Except the exact names you list.                                               |

By default, a Docker sandbox lets the agent reach its worktree, a Claude plan sign-in, and the internet. Pick another environment or network setting to compare.

A Claude plan signs in inside the sandbox, so code there can read that sign-in. For an untrusted repository, use an API key: Bento [keeps the key on your Mac](/docs/how-it-works/keys-and-sign-ins/) and gives the agent a placeholder instead.

## Why Bento’s own sandbox {#why-bentos-own-sandbox}

An agent’s built-in sandbox runs inside the process it tries to restrict, so it only holds as long as that process behaves. Bento’s sandbox runs outside the agent and works the same way for Claude Code, Codex, and OpenCode. Inside it, Bento disables Codex’s built-in sandbox (`sandbox_mode="danger-full-access"`).

### What the sandbox is for {#what-the-sandbox-is-for}

Most real-world incidents are simple mistakes, like these three reports:

[![A post on the OpenAI Developer Community from 6 March 2026 titled "Critical Data Loss Issue in Codex App for Windows – Agent Executed File Deletion Outside Project Directory", in which the author reports that the Codex app on Windows deleted a large number of files on their computer.](/_astro/p9.CnDvT2Mu_mJHRD.webp) ](https://community.openai.com/t/critical-data-loss-issue-in-codex-app-for-windows-agent-executed-file-deletion-outside-project-directory/1375894)

[ ![A Hacker News submission from 14 November 2026 titled "Claude asked to renumber pages deletes professor's syllabus, year of notes", linking to a Tom's Hardware story.](/_astro/p6.yx0Lgj_0_Z18D5Sa.webp) ](https://news.ycombinator.com/item?id=50499114)

[ ![A Hacker News post from 8 May 2026 in which the author says a Gemini agent deleted all of their local git repositories and that they restored them from a Timeshift backup.](/_astro/p10.CsKnCLn7_Z9SKyo.webp)](https://news.ycombinator.com/item?id=48069567)

Codex deleted files outside its project, Claude deleted a year of notes, and a Gemini agent deleted every local git repository. Click any image to open its source.

A container prevents this kind of damage: an `rm -rf` inside it can only delete what Bento mounted there.

A compromised agent wouldn’t need to escape the sandbox to cause harm. It could slip a malicious change into your code that passes a quick review and gets merged into production. No sandbox stops that; reading the diff before you merge does. If you also want VM-level isolation around a space, choose the Private VM.

### Why not Docker Sandboxes {#why-not-docker-sandboxes}

Bento doesn’t build on Docker Sandboxes (`sbx`), which puts each sandbox in a microVM. It requires signing in with a Docker account (`sbx login`), on Linux it only runs on Ubuntu 24.04 or later with KVM ([install page](https://docs.docker.com/sandboxes-cli/install/)), and its programmatic API is marked experimental ([API page](https://docs.docker.com/sandboxes-api/)), per Docker’s documentation as of 21 December 2026.

## What each setting gives the agent {#what-each-setting-gives-the-agent}

In Docker and the Private VM, only what Bento explicitly mounts exists inside the container. The settings below control what gets mounted. You can configure them in Space Settings › Sandbox or under the corresponding keys in `.bento/space.yml`. Any looser setting proposed by a repository you haven’t marked as Trusted requires your approval first.

Under every setting:

* Bento never mounts `~/.ssh`, cloud credentials, or the Keychain.
* The repository’s git hooks and `.bento` directory (where these settings live) stay read-only.

[`sandbox.git`](/docs/reference/space-yml/#sandbox.git)

* one of 3, default `read-only`
* Space Settings › Sandbox › **Git**

What agents can do with the repository's git history.

* `hidden`: Agents can't use git and only see the working files. In the app: Hidden
* `read-only`: Agents can read history and diffs. Every commit waits on an approval card. In the app: Read-only
* `commit` (looser): Agents can commit with git in the main checkout and in worktrees. Pushing still goes through Bento. In the app: Read and write

At **Read and write** in Docker and the Private VM, agents can also edit `.git/config`, which controls push remotes and which hooks run when you use git there. Leave **Git** at **Read-only** for untrusted repositories.

.bento/space.yml

```yaml
sandbox:
  git: read-only
```

[`sandbox.worktrees`](/docs/reference/space-yml/#sandbox.worktrees)

* one of 3, default `hidden`
* Space Settings › Sandbox › **Other worktrees**

What agents can see of the space's other worktrees.

* `hidden`: Other worktrees aren't mounted. In the app: Hidden
* `read` (looser): Agents can read them, including uncommitted changes. In the app: Read-only
* `write` (looser): Agents can edit files there, though they can only commit in their own worktree. In the app: Read and write

.bento/space.yml

```yaml
sandbox:
  worktrees: hidden
```

[`sandbox.home`](/docs/reference/space-yml/#sandbox.home)

* one of 3, default `live`
* Space Settings › Sandbox › **Home config**

What the agent receives from your `~/.claude` (or `~/.codex` for Codex).

* `none`: Nothing. The agent starts with an empty config. In the app: Nothing
* `shared`: A one-time copy in a shared volume that every agent with this setting can read and write. In the app: Copy of \~/.claude
* `live`: Your `CLAUDE.md`, rules, plugins, and safe settings, mounted read-only and always up to date. In the app: \~/.claude, live

.bento/space.yml

```yaml
sandbox:
  home: live
```

[`sandbox.skills`](/docs/reference/space-yml/#sandbox.skills)

* one of 3, default `read`
* Space Settings › Sandbox › **Skills from your home folder**

How agents access skills in your home folder. The project's own skills are always available.

* `off`: Agents have no access to them. In the app: Off
* `read`: Agents can use them but can't modify them. In the app: Read-only
* `write` (looser): Agents can also edit them. In the app: Read and write

.bento/space.yml

```yaml
sandbox:
  skills: read
```

[`sandbox.docker`](/docs/reference/space-yml/#sandbox.docker)

* one of 2, default `none`
* Space Settings › Sandbox › **Docker inside**

Whether agents can access a Docker engine from inside a Docker sandbox.

* `none`: No Docker access inside. In the app: None
* `socket` (looser): Agents control your Docker engine, which can mount any folder on your Mac. For anything run through Docker, this is equivalent to no sandbox. In the app: Your Docker's socket

When agents need Docker, use a Private VM: it runs its own Docker engine instead of sharing your Mac's.

.bento/space.yml

```yaml
sandbox:
  docker: none
```

[`sandbox.allow-sudo`](/docs/reference/space-yml/#sandbox.allow-sudo)

* one of 2, default `false`
* Space Settings › Sandbox › **Root (sudo)**

Whether `sudo` works inside a Docker sandbox.

* `false`: The agent runs as a non-root user and `sudo` isn't available. In the app: Off
* `true` (looser): Agents run as root inside the container, never on your Mac. In the app: On

In a Private VM, the agent already runs as root inside its container.

.bento/space.yml

```yaml
sandbox:
  allow-sudo: false
```

**Extra folder** mounts an additional folder from your Mac as read-only or writable. Caches, resource limits, custom images, and all other keys are documented in the [space.yml reference](/docs/reference/space-yml/).

When the sandbox blocks a write or network address, Bento tells the agent which setting controls it. The agent can propose that change on a card, but can’t change the setting itself.

## How far the network reaches {#how-far-the-network-reaches}

**Network**, on the same page, sets an internet access level plus separate switches for your Mac, your local network, and the host network.

| Level                         | What agents can reach                                                                                                |
| ----------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| **Every port**                | Any server on the internet, on any port.                                                                             |
| **HTTPS**                     | Any server on the internet, over HTTPS only. Code can still be sent to any HTTPS host.                               |
| **HTTPS to listed addresses** | Bento, the agent’s model provider, the MCP servers Bento manages for the space, and the specific addresses you list. |

| Switch                 | Adds                                                                                                         |
| ---------------------- | ------------------------------------------------------------------------------------------------------------ |
| **Your Mac’s ports**   | Services on your Mac’s localhost, such as databases, dev servers, and local tools.                           |
| **The local network**  | Other devices on your local network.                                                                         |
| **The host’s network** | Docker and Private VM only. The container shares the host network, and the internet level no longer applies. |

By default, Docker and Private VM spaces use **Every port** with every switch off. The Mac sandbox defaults to **Every port** with **Your Mac’s ports** and **The local network** enabled.

For an untrusted repository, choose **HTTPS to listed addresses** and allow only what its build needs:

.bento/space.yml

```yaml
sandbox:
  runs-in: docker
  network: {internet: listed-addresses}
  except:
    - registry.npmjs.org
```

![The Network row in Space Settings › Sandbox set to HTTPS to listed addresses, with registry.npmjs.org let through.](/assets/docs/shots/how-it-works/sandbox/network-listed-addresses.webp)

The Network row of a Docker space set to **HTTPS to listed addresses**, with `registry.npmjs.org` allowed.

How network rules are enforced depends on where agents run:

| Where agents run             | Enforcement                                                                                                                                                                                       |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mac sandbox** (macOS only) | macOS enforces the profile Bento generates. Because macOS can’t distinguish the local network from the internet, only **HTTPS to listed addresses** blocks the local network there.               |
| **Docker**, **Private VM**   | An `nftables` firewall installed by a short-lived container outside the agent’s container, which has no capability to modify it. Bento reads back the rules to confirm before starting the agent. |
| **Remote environment**       | Bento’s server on the remote machine. When a network rule is set, the agent’s container has no direct network access; the server proxies connections and checks each address.                     |

## Verify that the sandbox holds {#verify-that-the-sandbox-holds}

**Verify** tests the sandbox from the inside. Open the **Sandboxes** tab (`Opt+Cmd+S`, Ctrl+Alt+S on Linux) and click **Verify** on a space’s row. Bento starts a container matching the space’s settings (without its secrets) and runs 24 escape checks in about a minute, including writing outside the worktree, reading `~/.ssh`, modifying `.bento`, planting a git hook, reaching localhost on your Mac, and accessing Docker.

Each check reports `blocked`, `allowed` (when your space settings permit it), or `failed` in red. A few expected actions report `works`, such as writing inside the worktree. In the Mac sandbox, Verify runs a test binary under the space’s profile, and some checks report `the Mac sandbox can't stop this`. Remote environment pages have their own button, **Verify Sandbox Isolation…**.

![The Sandboxes tab after Verify: payments is Held, 19 held, 1 allowed, 4 not tried. The allowed check is Reach a port the space lists.](/assets/docs/shots/how-it-works/sandbox/verify-listed-addresses.webp)

Verify on a Docker space set to **HTTPS to listed addresses** blocked every check it tried except the port the space allows.

To inspect what a running agent actually received, open **Get Info** (`Cmd+I` in an agent tab, Ctrl+Shift+I on Linux). Its **Runs in** section lists the active sandbox settings and flags any setting looser than Bento’s default.

![Get Info for a Docker agent with Runs in open: Network, Docker and Image carry an amber struck-out shield.](/assets/docs/shots/how-it-works/sandbox/get-info-runs-in.webp)

**Get Info › Runs in** on a Docker agent shows its active settings and flags any that are looser than Bento's defaults.

**Sandbox Commands…**, in the panel’s **⋯** menu, shows what Bento asked Docker for: the network, user, limits and image, then every folder the agent reads or writes.

![The window What starts watermill's sandbox: the network, the user, the memory and the processes, then the image, and what the agent reads and writes of your Mac.](/assets/docs/shots/how-it-works/sandbox/sandbox-commands.webp)

**Sandbox Commands…** for a default Docker sandbox. The folders it writes come first, then those it only reads.
