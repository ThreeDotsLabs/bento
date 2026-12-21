# The sandbox, and why it is Bento's own

> Bento can run a space's agents in its own sandbox, working the same way for Claude Code, Codex, and OpenCode. Here is what each sandbox type blocks, what it leaves open, and why we built it this way.

Page: https://bento.threedots.tech/docs/how-it-works/sandbox/

## Four places an agent can run {#four-places-an-agent-can-run}

You choose one per space, in Space Settings›​then Sandbox or with [`sandbox.runs-in`](/docs/reference/settings/#sandbox.runs-in). New spaces start with no sandbox, and Bento never falls back to running unsandboxed on its own. If a sandbox can’t start, Bento stops and tells you why.

| Where             | Stops                                                                                                                                                                     | Leaves open                                                                                                                                                                               |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| No sandbox `none` | Nothing.                                                                                                                                                                  | The agent runs as you, with all your files and keys.                                                                                                                                      |
| Mac sandbox `mac` | Writes outside the worktree. `~/.ssh`, cloud credentials, the Keychain and browser profiles, even where a broader rule would allow them.                                  | Your local network, and your Mac’s ports with **Internet and your Mac’s ports**. Other apps’ environment variables. It shares the macOS kernel, so it doesn’t add kernel-level isolation. |
| Docker `docker`   | Every file Bento does not mount, your keys, the repository’s hooks, git config below Git: Read and write, the clipboard. The agent’s container has no Linux capabilities. | It shares your Mac’s Docker VM with other containers. With the Docker socket granted, it stops nothing.                                                                                   |
| Private VM `vm`   | Your files outside this space, your Mac’s Docker and its other containers.                                                                                                | Your localhost and network, unless the network setting is **Internet** or **HTTPS and listed ports**. Beta.                                                                               |

## What the sandbox is for {#what-the-sandbox-is-for}

The sandbox is built for everyday mistakes: an `rm -rf` in the wrong folder, a cleanup script that deletes your notes, or a git reset that throws away unpushed work. Those are the failures people run into, and a container stops them well.

It is not built to stop a determined attacker. Someone who takes over your agent through a poisoned dependency or a prompt hidden in an issue has a better target than your laptop: the code you are about to ship. A backdoor in your next release reaches production, and no sandbox can catch that. Reading the change before it merges does, which is why code review sits in the same window as your agents.

### Built to stop

* **Deleting or overwriting files outside the worktree**Only the paths Bento mounts exist inside.
* **Reading your keys**`~/.ssh`, cloud credentials and the Keychain are never mounted.
* **Rewriting git behind your back**The hooks are read-only at every level. `.git/config` is too, except at Git: Read and write in Docker and the Private VM, where agents can change where a push goes and which hooks run when you use git.
* **Loosening its own sandbox**`.bento` is read-only in every sandbox.

### Not built to stop

* **Malicious code in the change itself**You catch it in review, before you merge.
* **Sending data to the internet**Internet blocks your Mac and private ranges, HTTPS and listed ports every port but HTTPS. Either way, any site stays reachable.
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
* .git objects, refs, logs, configat Git: Read and write only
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

* the repository's hooks
* another worktree's .git pointer
* .bento/

The mounts of a Docker sandbox at the default settings: git read-only, other worktrees hidden, home config live and read-only.

## The network {#the-network}

Each space picks one of four choices, in Space Settings›​then Sandbox›​then Network or with [`sandbox.network`](/docs/reference/settings/#sandbox.network). Every sandbox runs every choice. A space with none runs its kind’s preset: **Internet and your Mac’s ports** in the Mac sandbox, **Internet** in Docker and the Private VM.

| Choice                               | Mac sandbox                                                                                                            | Docker and Private VM                                                                       |
| ------------------------------------ | ---------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| HTTPS and listed ports `listed`      | Bento, the ports listed under Ports, and HTTPS anywhere, your local network’s included.                                | HTTPS to the internet, Bento, and the addresses in `sandbox.except`. Nothing else goes out. |
| Internet `no-local`                  | The internet and your local network. Your Mac’s ports are blocked, apart from Bento’s and the ones listed under Ports. | The internet and Bento. Your Mac and local network only as listed in `sandbox.except`.      |
| Internet and your Mac’s ports `open` | Everything, your Mac’s services included.                                                                              | Everything, your Mac’s services included, as `host.docker.internal`.                        |
| Host `host`                          | The same as Internet and your Mac’s ports: the Mac sandbox is on your Mac’s network already.                           | The engine’s own network, with nothing in between.                                          |

Each choice is made of parts, and the row in Settings sets each one on its own: the internet’s level, **Every port**, **HTTPS** or **HTTPS to listed addresses**, and the boxes **Your Mac’s ports**, **The local network** and **The host’s network** (Docker and the Private VM only; ticked, nothing else applies). A combination none of the four words names is written as its parts, `network: {internet: listed-addresses, mac-ports: true}`, and an older Bento can’t read it. In the Mac sandbox **The local network** stays ticked below **HTTPS to listed addresses**: macOS can’t tell it from the internet.

**HTTPS to listed addresses** lets out only Bento, the agent’s model, the MCP servers Bento holds for the space, and what `sandbox.except` lists. In Docker and the Private VM on your Mac, an entry with a port other than 443 goes straight out, through the firewall; in the Mac sandbox and on a remote environment it goes through Bento’s proxy like the rest, so a program reaches it only through the proxy (`HTTPS_PROXY`). Every other entry is HTTPS through Bento’s proxy, which lets a name out only where an entry is that exact name, before it looks the name up: a `*.` entry lets nothing out there, nor does one naming a model provider’s API (`api.anthropic.com`, `api.openai.com`, `chatgpt.com`, `openrouter.ai`): the agent’s model goes through Bento already, and the host listed would take any account’s key. An address goes out only where it is listed as itself. With The local network ticked, its addresses and `.local` names go out too, never your Mac’s own. There is no name server in the sandbox at this level, so nothing leaves as a DNS question: in Docker and the Private VM a listed name with a port of its own is in the sandbox’s hosts file, at the address your Mac finds for it when the sandbox starts. On an API key or a gateway the agent’s model goes out only with what Bento handed the agent: a request with another key is refused. A Claude plan’s token is claude’s own, and Bento doesn’t ask whose it is, so Anthropic’s API takes any account’s sign-in there. A Claude plan’s agent renews its sign-in at `platform.claude.com`, and reaches nothing else there. OpenCode signed in to a provider by itself, outside Bento’s accounts, reaches its providers’ hosts over HTTPS (Anthropic’s, OpenAI’s, ChatGPT’s, OpenRouter, `opencode.ai`), on whichever account it sends.

In Docker and the Private VM, **Internet** and **HTTPS and listed ports** are `nftables` rules, installed by a short-lived container that joins the agent’s network and then exits. Because the agent’s container has no Linux capabilities, nothing inside it can change them. They apply in this order, and Bento reads them back before the agent starts:

1. Loopback, replies, and DNS to any name server*allow*
2. **Bento's port**, for its tools and the MCP proxy*allow*
3. Addresses in `sandbox.except`*allow*
4. The Mac, as `host.docker.internal`*reject*
5. Private ranges `10/8` `172.16/12` `192.168/16` `169.254/16` `100.64/10` `198.18/15` `0.250.250.0/24` `fc00::/7` `fe80::/10`*reject*
6. With **HTTPS and listed ports**: HTTPS (TCP 443) to the rest of the internet*allow*
7. With **HTTPS and listed ports**: everything else*reject*
8. With **Internet**: the rest of the internet*allow*

HTTPS also goes through Bento’s proxy, which checks the resolved IP address before connecting, so a DNS name pointing to your router is blocked too. The firewall, the proxy and a remote environment’s server read one table of these rules, and automated tests check it against every kind of address.

The Mac sandbox’s rules are macOS’s own. macOS can tell your Mac’s addresses from the rest, but not your local network from the internet, so the Mac sandbox’s **Internet** keeps other machines on your local network reachable, and Settings says so under the row. It blocks every server on your Mac’s ports, the ones an agent starts too, unless they are listed under Ports.

Limit

Neither **Internet** nor **HTTPS and listed ports** is an internet allowlist. An agent can still download from any package registry or post to any public site, over HTTPS at least (though Bento pins the tools it installs itself).

**HTTPS to listed addresses** is one, but a listed site gets whatever the agent sends it: list a site where anyone can post (a code host, a package registry, a paste service) and the agent can post your code there. A listed name behind a shared CDN can lead elsewhere by domain fronting, where the name Bento checks isn’t the one the CDN serves. And with **Your Mac’s ports** or **The local network** ticked, programs there can pass data on to the internet.

## Check it yourself {#check-it-yourself}

**Verify Sandbox Isolation**, in the agent’s menu, runs a set of escape tests from inside a running sandbox: modifying the repository’s hooks, reaching Bento’s server, using the host’s Docker socket, reading your home folder, and reaching cloud metadata. Each check returns a grade.

In the Mac sandbox, Docker and a Private VM it also tries the network the way an agent would: a website over HTTPS, the same website over plain HTTP (port 80), the first port the space lists, a name server, a listed site straight at its address past Bento (under **HTTPS to listed addresses** only), a server on your Mac’s localhost, your Mac at its address on the local network, and the cloud’s metadata. Each is judged by the space’s network choice: **Allowed** where the choice lets it through, **Blocked** where it doesn’t, and red where the choice should have held and didn’t. Under **HTTPS and listed ports** in Docker, HTTPS, the name server and the listed port are allowed and the other four are blocked by the firewall. Under **HTTPS to listed addresses** only the listed port is: no name server answers, so the website’s name isn’t looked up, and the listed site straight is blocked by the firewall. A remote environment’s run tries a website over HTTPS and plain HTTP and the first port the space lists, judged the same way, then its own services, the local network beside it, and the cloud’s metadata.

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
* The tools Bento pins for a space need a Mac with Apple silicon. On Linux or an Intel Mac, put them in the space’s own Dockerfile.
* Commits and pushes you approve run on the Mac with your git, so the repository’s hooks run outside the sandbox. The commit bar reminds you of this.
* The base image, `debian:trixie-slim`, is not pinned by digest yet.
