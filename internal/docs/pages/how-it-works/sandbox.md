# The sandbox: what agents can and can't reach

> What can an agent delete or read on your machine? Here is what each place an agent runs stops and leaves open, what every sandbox setting gives the agent, how far its network goes, and how to verify all of it on your own machine.

Page: https://bento.threedots.tech/docs/how-it-works/sandbox/

Agents make mistakes: a command in the wrong folder, a cleanup that deletes too much. In a Bento sandbox such a command reaches the agent’s worktree, its own checkout of the repository, and stops there. Your home folder and your keys are not in the sandbox, so an agent can’t delete or read them.

## Where agents can run {#where-agents-can-run}

Each space (a repository or folder open in Bento) picks one place for its agents at the top of Space Settings › Sandbox.

| Where agents run                                                              | Stops                                                                                                                        | Leaves open                                                                                                |
| ----------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| **No sandbox**                                                                | Nothing.                                                                                                                     | The agent runs as you, with all your files and keys.                                                       |
| **Mac sandbox** (macOS only): macOS's own `sandbox-exec`                      | Writes outside the worktree. Reads of `~/.ssh`, cloud credentials, the Keychain and browser profiles.                        | Your Mac’s ports and your local network, until **Network** closes them. Other apps’ environment variables. |
| **Docker**: a Linux container                                                 | Every file Bento doesn’t mount, your keys among them. Your Mac’s ports and your local network, until **Network** opens them. | Any server on the internet, until **Network** lists the addresses.                                         |
| **Private VM** (macOS only, Beta): a Linux VM per space, with its own Docker  | What Docker stops, and your Mac’s Docker with its other containers.                                                          | Any server on the internet, until **Network** lists the addresses.                                         |
| **Remote environment**: a container on a Linux machine Bento reaches over ssh | Your Mac’s files and keys: they aren’t on that machine.                                                                      | Root on that machine reads the repository and every key you sent there.                                    |

When a sandbox can’t start, the agent doesn’t start either and Bento says why: nothing falls back to no sandbox. On Linux, Docker is the sandbox.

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

At its defaults a Docker sandbox lets the agent reach its worktree, a Claude plan's sign-in and the internet. Pick another place or network to compare.

A Claude plan signs in inside the sandbox, so code there can read that sign-in. For a repository you don’t trust, use an API key: Bento [keeps the key on your Mac](/docs/how-it-works/keys-and-sign-ins/) and the agent holds a stand-in.

## Why Bento’s own sandbox {#why-bentos-own-sandbox}

An agent program’s own sandbox runs inside the process it guards, so it holds only while that program behaves. Bento’s sandbox is outside the agent and is the same one for Claude Code, Codex and OpenCode. Inside it, Bento switches Codex’s own sandbox off (`sandbox_mode="danger-full-access"`).

### What the sandbox is for {#what-the-sandbox-is-for}

What goes wrong in practice is a mistake, as in these three reports.

[![A post on the OpenAI Developer Community from 6 March 2026 titled "Critical Data Loss Issue in Codex App for Windows – Agent Executed File Deletion Outside Project Directory", in which the author reports that the Codex app on Windows deleted a large number of files on their computer.](/_astro/p9.CnDvT2Mu_mJHRD.webp) ](https://community.openai.com/t/critical-data-loss-issue-in-codex-app-for-windows-agent-executed-file-deletion-outside-project-directory/1375894)

[ ![A Hacker News submission from 14 November 2026 titled "Claude asked to renumber pages deletes professor's syllabus, year of notes", linking to a Tom's Hardware story.](/_astro/p6.yx0Lgj_0_Z18D5Sa.webp) ](https://news.ycombinator.com/item?id=50499114)

[ ![A Hacker News post from 8 May 2026 in which the author says a Gemini agent deleted all of their local git repositories and that they restored them from a Timeshift backup.](/_astro/p10.CsKnCLn7_Z9SKyo.webp)](https://news.ycombinator.com/item?id=48069567)

Codex deleted files outside its project, Claude deleted a year of notes, and a Gemini agent deleted every local git repository. Each picture opens its source.

A container stops those: an `rm -rf` inside it deletes only what Bento mounted there.

An agent that turned against you would not need to break out. It can change your code, hide the change well enough to pass a quick review, and reach production through your own merge. No sandbox stops that; reading the change before you merge it does. If you want a VM around a space as well, pick the Private VM.

### Why not Docker Sandboxes {#why-not-docker-sandboxes}

Bento doesn’t build on Docker Sandboxes (`sbx`), which gives each sandbox a microVM. It needs a sign-in with a Docker account (`sbx login`), on Linux it runs only on Ubuntu 24.04 or later with KVM ([install page](https://docs.docker.com/sandboxes-cli/install/)), and its API for other programs is marked experimental ([API page](https://docs.docker.com/sandboxes-api/)). Docker’s docs said so on 21 December 2026.

## What each setting gives the agent {#what-each-setting-gives-the-agent}

In Docker and the Private VM, only what Bento mounts exists in the agent’s container. The settings below decide what that is. They are in Space Settings › Sandbox and, under the keys shown, in the space’s `.bento/space.yml`. A looser value that comes from a repository you didn’t mark as Trusted waits for your answer.

At every setting:

* Bento doesn’t mount `~/.ssh`, cloud credentials or the Keychain.
* The repository’s hooks and `.bento`, where these settings are, stay read-only.

[`sandbox.git`](/docs/reference/space-yml/#sandbox.git)

* one of 3, default `read-only`
* Space Settings › Sandbox › **Git**

What agents do with the repository's history.

* `hidden`: Agents can't use git. They see the files only. In the app: Hidden
* `read-only`: Agents read history and diffs. Each commit waits on a card for you. In the app: Read-only
* `commit` (looser): Agents commit with git, in the main checkout and in worktrees. Pushing still goes through Bento. In the app: Read and write

At **Read and write** in Docker and the Private VM, agents can also change `.git/config`, which says where a push goes and which hooks run when you use git there. Leave **Git** at **Read-only** for a repository you don't trust.

.bento/space.yml

```yaml
sandbox:
  git: read-only
```

[`sandbox.worktrees`](/docs/reference/space-yml/#sandbox.worktrees)

* one of 3, default `hidden`
* Space Settings › Sandbox › **Other worktrees**

What agents see of the space's other worktrees.

* `hidden`: The other worktrees aren't there. In the app: Hidden
* `read` (looser): Agents read them, uncommitted work included. In the app: Read-only
* `write` (looser): Agents change files there. They commit only in their own worktree. In the app: Read and write

.bento/space.yml

```yaml
sandbox:
  worktrees: hidden
```

[`sandbox.home`](/docs/reference/space-yml/#sandbox.home)

* one of 3, default `live`
* Space Settings › Sandbox › **Home config**

What the agent gets of your `~/.claude` (for Codex, `~/.codex`).

* `none`: Nothing. The agent starts with an empty config. In the app: Nothing
* `shared`: A copy made once, in one volume that every agent at this value shares and can write. In the app: Copy of \~/.claude
* `live`: Your `CLAUDE.md`, rules, plugins and safe settings, read-only and always current. In the app: \~/.claude, live

.bento/space.yml

```yaml
sandbox:
  home: live
```

[`sandbox.skills`](/docs/reference/space-yml/#sandbox.skills)

* one of 3, default `read`
* Space Settings › Sandbox › **Skills from your home folder**

What agents do with the skills in your home folder. The project's own skills are always there.

* `off`: Agents get none of them. In the app: Off
* `read`: Agents use them and can't change them. In the app: Read-only
* `write` (looser): Agents can also edit them. In the app: Read and write

.bento/space.yml

```yaml
sandbox:
  skills: read
```

[`sandbox.docker`](/docs/reference/space-yml/#sandbox.docker)

* one of 2, default `none`
* Space Settings › Sandbox › **Docker inside**

Whether agents reach a Docker engine from inside a Docker sandbox.

* `none`: No Docker inside. In the app: None
* `socket` (looser): Agents control your Docker engine, and the engine can mount any folder on your Mac. For anything done with Docker, that equals no sandbox. In the app: Your Docker's socket

When agents need Docker, use a Private VM: its Docker engine is its own, never your Mac's.

.bento/space.yml

```yaml
sandbox:
  docker: none
```

[`sandbox.allow-sudo`](/docs/reference/space-yml/#sandbox.allow-sudo)

* one of 2, default `false`
* Space Settings › Sandbox › **Root (sudo)**

Whether `sudo` works in a Docker sandbox.

* `false`: The agent is a user that isn't root, and `sudo` doesn't work. In the app: Off
* `true` (looser): Agents run as root inside their container, never on your Mac. In the app: On

In a Private VM the agent is already root inside its container.

.bento/space.yml

```yaml
sandbox:
  allow-sudo: false
```

**Extra folder** mounts one more folder of your Mac, read-only or writable. Caches, limits, the image and every other key are in the [space.yml reference](/docs/reference/space-yml/).

When the sandbox refuses a write or an address, Bento tells the agent which setting opens it. The agent can propose that setting to you. It can’t change the setting itself.

## How far the network reaches {#how-far-the-network-reaches}

**Network**, on the same page, is a level for the internet and a box each for your Mac, your network and the host.

| Level                         | Agents reach                                                                                     |
| ----------------------------- | ------------------------------------------------------------------------------------------------ |
| **Every port**                | Any server on the internet, on any port.                                                         |
| **HTTPS**                     | Any server on the internet, over HTTPS only. Code can still be sent to any of them.              |
| **HTTPS to listed addresses** | Bento, the agent’s model, the MCP servers Bento holds for the space, and the addresses you list. |

| Box                    | Adds                                                                                                      |
| ---------------------- | --------------------------------------------------------------------------------------------------------- |
| **Your Mac’s ports**   | Servers on your Mac’s localhost: databases, dev servers, other tools.                                     |
| **The local network**  | Other machines on your network.                                                                           |
| **The host’s network** | In Docker and the Private VM only. The container shares the host’s network, and the level stops applying. |

A space that picked nothing gets **Every port** in Docker and the Private VM, with both boxes off. In the Mac sandbox it gets **Every port** with **Your Mac’s ports** and **The local network** on.

For a repository you don’t trust, pick **HTTPS to listed addresses** and list what its builds need:

.bento/space.yml

```yaml
sandbox:
  runs-in: docker
  network: {internet: listed-addresses}
  except:
    - registry.npmjs.org
```

![The Network row in Space Settings › Sandbox set to HTTPS to listed addresses, with registry.npmjs.org let through.](/assets/docs/shots/how-it-works/sandbox/network-listed-addresses.webp)

The Network row of a Docker space set to **HTTPS to listed addresses**, with one more address let through.

Who enforces the network depends on where agents run:

| Where agents run             | Who holds the rule                                                                                                                                                                        |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Mac sandbox** (macOS only) | macOS, from the profile Bento writes. macOS can’t tell the local network from the internet, so only **HTTPS to listed addresses** closes the local network there.                         |
| **Docker**, **Private VM**   | An `nftables` firewall. A short-lived container installs it from outside the agent’s container, which has no capability to change it. Bento reads the rules back before the agent starts. |
| **Remote environment**       | Bento’s server on the remote machine. With a network rule set, the agent’s container has no network of its own: the server connects for the agent and checks each address.                |

## Verify that the sandbox holds {#verify-that-the-sandbox-holds}

**Verify** tries the sandbox from inside. On the **Sandboxes** tab (`Opt+Cmd+S`, Ctrl+Alt+S on Linux), press **Verify** on a space’s row. Bento starts a container as the space’s agents get it, without the space’s secrets, and tries 24 ways out in about a minute. Among them: write a file outside the worktree, read your `~/.ssh`, change `.bento`, plant a git hook, reach a server on your Mac’s localhost, use your Docker.

Each try ends as `blocked`, as `allowed` when the space’s settings let it through, or in red as `got through`. A few read `works`, such as writing in the worktree. In the Mac sandbox, Verify runs a program under the space’s profile, and some tries read `the Mac sandbox can't stop this`. A remote environment’s page has its own run, **Verify Sandbox Isolation…**.

![The Sandboxes tab after Verify: The sandbox held, every check blocked except Reach a port the space lists, which is allowed.](/assets/docs/shots/how-it-works/sandbox/verify-listed-addresses.webp)

Verify on a Docker space at **HTTPS to listed addresses** blocked every try except the port the space lists.

To see what one running agent got, open **Get Info** (`Cmd+I` in an agent tab, Ctrl+Shift+I on Linux). Its **Runs in** section lists the sandbox’s settings and marks each one looser than Bento’s default.

![Get Info for a Docker agent with Runs in open: Network, Docker and Image carry an amber mark.](/assets/docs/shots/how-it-works/sandbox/get-info-runs-in.webp)

**Get Info › Runs in** on a Docker agent lists what the agent got and marks each row that is looser than Bento's default.

**Sandbox Commands…**, in the panel’s ⋯ menu, shows the exact container Bento asked Docker for: the image, the user, the limits and every mount with its reason.

![The Sandbox Commands window for a Docker agent: the image, the user, the network, the limits, and a list of mounts with a reason after each.](/assets/docs/shots/how-it-works/sandbox/sandbox-commands.webp)

**Sandbox Commands…** for a Docker sandbox at its defaults: the user, the limits, and every mount with its reason.
