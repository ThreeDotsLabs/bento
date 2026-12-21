# Threat model

> Where untrusted input enters Bento, who controls it, what is at risk, what protects against it, and what is left to you.

Page: https://bento.threedots.tech/docs/how-it-works/threat-model/

This document explains where untrusted input enters Bento, who controls it, what is at risk, what protects against it, and what Bento leaves up to you by design. Use it to decide where to run your agents, and check it before reporting a vulnerability, since anything listed as left to you is expected behavior. It covers Bento on macOS and Linux across every environment where agents can run: no sandbox, the Mac sandbox, Docker, a Private VM, or a remote environment.

The main thing to know is that without a sandbox, an agent runs as you and can do anything you can do in a terminal. A sandbox is what separates the agent from the rest of your machine. Approval cards, permissions, and prompts show you what an agent is asking to do, but without a sandbox, nothing stops it from doing those things on its own.

## 1. Where an agent runs {#1-where-an-agent-runs}

Here is what an agent can reach in each environment with the default settings.

|                                              | No sandbox              | Mac sandbox                                             | Docker                   | Private VM                    | Remote environment              |
| -------------------------------------------- | ----------------------- | ------------------------------------------------------- | ------------------------ | ----------------------------- | ------------------------------- |
| Isolated by                                  | Nothing                 | macOS’s sandbox                                         | A container              | A container in a VM per space | A container on your remote host |
| Your files                                   | All, read and write     | Writes to the worktree and listed folders; reads more ¹ | Only mounted folders     | Only mounted folders ²        | None of your Mac’s files ³      |
| `~/.ssh`, Keychain, `~/.aws`, `~/.config/gh` | Can read them           | Blocked ⁴                                               | Not mounted              | Not mounted                   | Stay on your Mac                |
| git hooks, git config, `.bento/`             | Writable                | Read-only                                               | Read-only                | Read-only ²                   | Read-only                       |
| Your model key                               | Can read it             | Placeholder key                                         | Placeholder key          | Placeholder key               | Placeholder key ⁵               |
| Network, by default                          | Everything              | Everything ⁶                                            | Internet ⁷               | Internet ⁷                    | Checked by Bento ⁸              |
| GitHub and GitLab                            | Your own `git` and `gh` | Through Bento, on a card                                | Through Bento, on a card | Through Bento, on a card      | Through Bento, on a card        |
| Shared with other spaces                     | Everything              | Your Mac and its ports                                  | One Docker engine        | Its own Docker engine         | Your remote host account        |

1. Can write to the worktree, its own cache and temp folders, and any folders listed in the space settings. It can read more, including system and toolchain folders and every folder on your `PATH`. It runs as your user on the same kernel, on macOS only.
2. Inside the container. The VM itself holds a writable copy of the main checkout and your `~/.claude` folder.
3. Bento sends the repository, your git name and email, and the agent’s settings to the remote host.
4. Blocked along with Claude’s credentials file and Bento’s own folder.
5. The real key stays in memory in Bento’s server on the remote host.
6. Includes services on your Mac and your local network. Internet blocks your Mac’s ports but Bento’s and the ones you list; macOS can’t block the local network. HTTPS and listed ports still allows HTTPS to any address.
7. A firewall inside the container blocks your Mac’s localhost and private network ranges, except for addresses you explicitly allow. HTTPS and listed ports also blocks every other port but HTTPS.
8. When a network rule is set, the container has no direct network access. Bento’s server on the host checks each address and connects on its behalf.

On a Linux desktop, Docker runs as root on the host, so escaping the container gives root access on the machine. In a space’s settings, **Verify Sandbox Isolation** tests common escape paths from the space’s sandbox.

What Bento leaves to you:

* An agent without a sandbox runs as your user. It can read your keys directly and push using your own git setup. Approval cards still show up there, but they cannot stop the agent.
* Everything inside one sandbox runs as the same user. A setup script or package there can read any secrets you gave the agent and use its model key.

## 2. Between a sandbox and your machine {#2-between-a-sandbox-and-your-machine}

Here, the risk is a compromised agent inside a sandbox, for example from prompt injection, a bad dependency, or a malicious repository.

| Entry point                                                                                       | What is at risk                                                                                       | What protects against it                                                                                                                                                                               |
| ------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Files the agent writes that Bento or its tools read (git, the editor, language servers, services) | Running a program on your Mac outside the sandbox, or reading and changing files outside the worktree | Sandboxes keep git hooks and `.bento/` read-only, and git config too, except at Git: Read and write in Docker or the Private VM, where agents can change it; the rest depends on which sandbox you use |
| Secrets, model keys, logins, and tools Bento passes into the sandbox                              | Exposing the keys and secrets themselves                                                              | Agents only get a placeholder model key and no GitHub or GitLab logins                                                                                                                                 |
| Network access from the sandbox, and connections Bento makes for it                               | Reaching services on your Mac or local network, or sending data out                                   | Controlled by the space’s network setting                                                                                                                                                              |
| Ports forwarded from the sandbox to your Mac                                                      | Local programs connecting to localhost, or taking over a port another tool expects                    | Ports are only forwarded if the space lists them or you allow them, bound to localhost by default                                                                                                      |
| Moving work between environments (Move Changes, Move Agent)                                       | Files copied into the target environment, and the target itself                                       | Moving an agent waits on an approval card                                                                                                                                                              |
| One space running next to another                                                                 | Another space’s files, secrets, and agents                                                            | Each sandbox mounts only its own space; reading another space’s terminal asks you first                                                                                                                |

What Bento leaves to you:

* If you grant broad permissions, agents can use all of them. For example, sharing the Docker socket lets a space’s agents mount any folder on your Mac. Setting Home config to Shared gives every space that uses it the same writable copy of Claude’s settings.
* By default, an agent can read the terminal screens of other tabs in the same space. Bento hides secrets it recognizes, and you can turn this off in Settings.
* An agent in the Mac sandbox can listen on your Mac’s localhost, and any forwarded port is reachable by every program on your Mac.

## 3. Agents asking Bento {#3-agents-asking-bento}

Agents talk to Bento through its tools and proxies. For a sandboxed agent, these are the only ways to reach outside the sandbox, so they are the first thing a compromised agent will try to abuse.

| Entry point                                                                                   | What is at risk                                                                         | What protects against it                                                                                                                                     |
| --------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Bento’s tools, hooks, and approval cards                                                      | Acting as you on GitHub or GitLab, loosening a sandbox, or running commands on your Mac | Every call is checked against what that agent is allowed to do. Changes wait on an approval card and run with the exact details shown when you approve them. |
| The Concierge (Bento’s own agent) and the text it reads (issues, pull requests, your prompts) | Anything Bento’s tools can reach across all your spaces                                 | Limited to the permission level you set in Settings › Concierge; its changes wait on an approval card                                                        |
| Text Bento sends to an agent (pull request comments, CI logs, another agent’s prompt)         | Steering what the agent does next                                                       | Sent as a single paste with control characters stripped                                                                                                      |
| The proxy for model API calls, and Bento’s certificate authority                              | Your model key, your conversations, and which HTTPS sites your agents trust             | Calls require the agent’s own secret; Bento only attaches the real key when talking to that account’s provider                                               |
| Bento’s MCP proxy (which calls MCP servers using your logins) and MCP sign-in flows           | Your MCP logins, actions taken as you on those services, and your Mac’s network         | Agents must pass their own secret; tools you disabled are blocked; sign-in only opens web URLs and requires matching the secret that started the flow        |

What Bento leaves to you:

* Choosing “Always Allow” in a space applies to every agent in that space, now and in the future, until you revoke it.
* Text an agent reads (comments, CI logs, MCP server responses) can steer its behavior. Bento does not filter this text, and it relies on each MCP server to say which of its tools are read-only.
* An agent can use your API key or plan for any request the account allows. Set a budget if you want to limit spending.
* Bento’s certificate authority can sign certificates for any site. Another program running as your user that reads its private key could impersonate any HTTPS site to your agents.

## 4. What comes from outside {#4-what-comes-from-outside}

Repositories, external services, and installed tools are all written or run by other people.

| Entry point                                                                                                           | Who controls it                                | What is at risk                                                                                  | What protects against it                                                                                                                      |
| --------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------- | ------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------- |
| A repository you add (`.bento/space.yml`, `.mcp.json`, `.gitmodules`, Dockerfiles, scripts)                           | Anyone who can change the repository           | Commands running on your Mac, a looser sandbox, or your files and variables being sent elsewhere | `space.yml` only takes effect after you approve it, unless you marked the repository as Trusted                                               |
| Agent config loaded from your home folder or the repository (`.claude/`, `AGENTS.md`, `.mcp.json`, and similar files) | You, the repository, or an agent that edits it | Hooks and commands the agent runs, MCP servers it starts, or settings that give it more access   | A sandboxed agent gets its own copy; changes only come back to your Mac for a short list of settings, and only when you click Use             |
| External services (model providers, gateways, MCP servers, code hosts)                                                | Their operators                                | Your conversations and code, the keys you send them, and how Bento acts on their responses       | They can read anything you send them                                                                                                          |
| Installed software (Bento, its server, sandbox images, packages, tools, agent programs)                               | Whoever controls the download source           | Everything the installed program can reach                                                       | Bento’s server, mise, language servers, and packages are pinned or signed; anything installed by a space’s own setup is not verified by Bento |

What Bento leaves to you:

* If you mark a repository as Trusted, its `space.yml` applies without asking. That means anyone who can edit that file can run commands on your Mac. Repositories start as Restricted by default.
* Approving a repository’s `space.yml` applies to the whole file. Once approved, all of its settings take effect: mounting listed folders, sending variables to the configured account address, and running the repository’s image.
* How Claude Code, Codex, and OpenCode handle their own config files (like `.claude/` or `AGENTS.md`) is up to those tools. That includes Claude Code’s trust prompt, which it skips for a new worktree inside a folder you already trusted.
* If you use an API gateway, it sees your full conversation and holds the key you use with it.
* Usage analytics are on by default and sent to us. They only include counts and fixed menu choices, never names, paths, or text. You can turn them off in Settings › Analytics, or by setting `DO_NOT_TRACK` or `BENTO_ANALYTICS=0`.

## 5. What you see {#5-what-you-see}

Everything a program prints goes through Bento’s terminal, and Bento renders Markdown, diagrams, images, and pull request text written by other people.

| Entry point                                                                                 | Who controls it                                      | What is at risk                                                                                                | What protects against it                                                                 |
| ------------------------------------------------------------------------------------------- | ---------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Terminal output and rendered content (Markdown, diagrams, images, links, pull request text) | Any program in a tab, a repository, or the code host | Your clipboard, links or files opened on your machine, text typed into a shell, or misleading output on screen | A program can only access your clipboard right after you click or press a key in its tab |
| Prompts and notifications an agent sends to your Mac                                        | An agent, or a remote host acting for one            | Tricking you into approving something that isn’t what it looks like                                            | Agent notifications include the tab’s name and have control characters stripped          |

## 6. Your machine {#6-your-machine}

Bento stores keys in the macOS Keychain. On Linux, it uses the desktop keyring, or a file only your user can read if no keyring is available.

| Entry point                                                                        | Who controls it                                      | What is at risk                                             | What protects against it                                                                                                                             |
| ---------------------------------------------------------------------------------- | ---------------------------------------------------- | ----------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Bento’s daemon, which keeps your tabs and programs running while the app is closed | Another user or another program running as your user | Input and output of every tab, and the keys those tabs use  | Its socket checks that the connecting process belongs to your user                                                                                   |
| Bento’s sockets, local port, and files (saved screens, logs, saved approvals)      | Another user or another program running as your user | Bento’s keys, your tab contents, and your approval settings | Sockets check who is connecting, the local port requires each agent’s secret, and saved screens and keys are stored in files only your user can open |

What Bento leaves to you:

* Another program running as your user can talk to Bento’s daemon (which holds your tabs and the keys they need), and it can put its own `git` earlier on your `PATH`.

## 7. Remote environments and the Private VM {#7-remote-environments-and-the-private-vm}

| Entry point                                       | Who controls it                                                             | What is at risk                                                              | What protects against it                                                                                              |
| ------------------------------------------------- | --------------------------------------------------------------------------- | ---------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| The connection between your Mac and a remote host | The remote host and the network in between                                  | Your SSH agent, your Mac’s ports, and output shown on your Mac from the host | Bento’s SSH connection disables agent forwarding and port forwarding, and stops if the host key changes               |
| The remote host itself                            | Other accounts on the host, other programs running as your account, or root | Keys you sent to the host, the repository, and the agents running there      | Each agent’s sockets are mounted only into its own container, and Bento’s server socket is restricted to your account |
| A Private VM itself                               | Anything that escapes the container inside the VM                           | The main checkout and your `~/.claude` folder, which live in the VM          | A separate VM per space sits between the container and your Mac                                                       |

What Bento leaves to you:

* Root on a remote host (or anyone who takes over the host) gets access to the repository and every key you sent there, and can impersonate the agents running on it. If the host uses Docker, anyone in its docker group has root access.
* A shell tab on a remote host runs directly on the host, outside any container.
* In a Private VM, the container is what enforces the sandbox rules.

## Out of scope {#out-of-scope}

* Someone who can already run code as your user, or has access to your machine while it is unlocked.
* Escapes from the macOS sandbox, Docker, the hypervisor, or the kernel. Those are outside Bento’s control, and this document only covers how Bento configures them.
* A model provider reading what an agent sends to it.
* What an agent does inside its own worktree and sandbox. Reviewing commits for bad code is still up to you.
* An agent using up CPU or disk inside its own tab.

To report a vulnerability, see [SECURITY.md](/docs/reference/security-policy/).

Last reviewed against bento 0.2.0.
