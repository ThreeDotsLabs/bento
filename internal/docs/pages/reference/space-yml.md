# space.yml

> Look up a key of .bento/space.yml or a row of Space Settings: the values it takes, its default, the files that may hold it and when a change reaches your agents. Each entry comes from the table Bento draws Space Settings from, with the same labels and help lines.

Page: https://bento.threedots.tech/docs/reference/space-yml/

## Files and precedence {#files-and-precedence}

A space (a repository or folder open in Bento) takes each setting from the first of these that names it:

1. `.bento/space.local.yml`, which is yours. Bento keeps it out of git.
2. `.bento/space.yml`, the team’s file, committed with the code. A value there that could loosen the sandbox or run a command on your Mac waits for your Allow first, unless you marked the repository Trusted ([`mac.repository-trust`](#mac.repository-trust)).
3. Bento’s default.

The keys that start with `mac.` are in neither file. Bento keeps them in its own state on This Mac (the computer Bento runs on), in `~/.config/bento/state.json`, and you change them in Space Settings.

Bento reads both files from the space’s main checkout each time an agent tab starts, so a `git pull` applies to the next tab. When Bento writes a file, it changes one key and leaves every other line as it was, comments and order included.

Bento ignores a key it doesn’t know and keeps it when it writes the file. Under `sandbox:` an unknown key is an error, because a typo such as `runs_in` could leave agents with less sandbox than you wrote. Bento names the line, and new agents use the file’s last working version.

If the repository commits `space.local.yml`, that file is the repository’s and Bento doesn’t read it. Bento then keeps your own settings for the checkout in `~/.config/bento/space-local-files`.

## How to read an entry {#how-to-read-an-entry}

* The key is the path in the file: `sandbox.git` is `git:` under `sandbox:`. A `*` stands for a name you choose, such as a variable or a server. The key is also the entry’s address on this page: `#sandbox.git`.
* “Not set” as a default means that neither file has the key until you add it.
* A value marked “looser” lets agents do more than the default.
* When a change in `space.yml` waits for your Allow, agents start with the values in use until you answer. In a repository you marked Trusted, every change applies.

## Overview {#overview}

### `icon` {#icon}

* text, default `auto`
* Space Settings › Overview › **Icon**

Tile icon in sidebars and pickers.

Values: auto (inferred from name, or letters), letters, or a Phosphor icon name (phosphoricons.com).

* Takes: `auto | letters | a Phosphor icon's name (phosphoricons.com): database, git-branch` (the space's tile)
* Set in: `space.yml` or `space.local.yml`
* Reaches: Shows at once
* A change in `space.yml` applies without your Allow

.bento/space.yml

```yaml
icon: auto
```

### `colour` {#colour}

* one of 11, default `auto`
* Space Settings › Overview › **Colour**

Tile colour: auto (from the space name) or a preset colour.

* `auto`
* `blue`
* `indigo`
* `purple`
* `magenta`
* `pink`
* `orange`
* `brown`
* `teal`
* `mint`
* `forest`

- Set in: `space.yml` or `space.local.yml`
- Reaches: Shows at once
- A change in `space.yml` applies without your Allow

.bento/space.yml

```yaml
colour: auto
```

### `mac.new-worktrees-on` {#mac.new-worktrees-on}

* text, default `This Mac`
* Space Settings › Overview › **New worktrees on**

Default location for new worktrees (This Mac or a remote environment).

* Set in: This Mac
* Reaches: New worktrees only

## Agent {#agent}

### `agent.command` {#agent.command}

* text, default `claude`
* Space Settings › Agent › **Command**

Command run for each new agent (supports wrappers).

* `agent` takes: `command, dir, effort: low | medium | high | xhigh | max` (in its sandbox too)
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
agent:
  command: claude
```

### `agent.dir` {#agent.dir}

* text, default `.`
* Space Settings › Agent › **Starts in**

Worktree subfolder where agents start.

* Set in: `space.yml` or `space.local.yml`
* Reaches: Needs a new conversation
* A change in `space.yml` applies without your Allow

.bento/space.yml

```yaml
agent:
  dir: .
```

### `agent.effort` {#agent.effort}

* one of 5, default not set
* Space Settings › Agent › **Effort**

Reasoning effort for new agents.

Empty uses the model's default. Maps to claude's --effort or codex's model_reasoning_effort.

* `low`
* `medium`
* `high`
* `xhigh`. In the app: Extra high
* `max`

- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` applies without your Allow

.bento/space.yml

```yaml
agent:
  effort: high
```

### `run` {#run}

* text, default not set
* Space Settings › Agent › **Run**

Command started on your Mac in the active worktree.

* Takes: `command the Run button starts, on your Mac, in the active worktree`
* Set in: `space.yml` or `space.local.yml`
* Reaches: From each agent's next call: no restart
* A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
run: make run
```

### `run-name` {#run-name}

* text, default not set
* Space Settings › Agent › **Run is called**

What menus call the Run command.

Empty: the command itself.

* Takes: `what menus call it, "Build and run"; the command itself when left out`
* Set in: `space.yml` or `space.local.yml`
* Reaches: Shows at once
* A change in `space.yml` applies without your Allow

.bento/space.yml

```yaml
run-name: Build and run
```

### `account` {#account}

* text, default not set
* Space Settings › Agent › **Account**

Account name used by this space's agents.

* Takes: `name of an account: one below, or one of this Mac's`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* Any change in `space.yml` waits for your Allow

.bento/space.yml

```yaml
account: team
```

### `accounts.*` {#accounts.*}

* one per name, default not set
* Space Settings › Agent › **Account of this repository**

Repository-defined account and the script on your Mac that fetches its key.

* Takes: `{name: {for: claude | codex | your agent's command, kind: plan | api-key | gateway, key: script | {script | env | file | terminal: true, as: variable, variable: NAME, keep: minutes | until-quit}, gateway: {url, opus, sonnet, haiku, model}, gets: {NAME: value}}}`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter

An entry under `accounts` is an account the repository defines: its name, the agent it is for and how Bento gets its key on your Mac. The key is never in the file. [`account`](#account) names the account the space’s agents use.

| Field          | What it takes                                                                                                                                                                                                                                                                                                                                      |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `for`          | `claude`, `codex` or your agent’s command. Left out, it is `claude`.                                                                                                                                                                                                                                                                               |
| `kind`         | `plan`, `api-key` or `gateway`. Left out, it is `plan`.                                                                                                                                                                                                                                                                                            |
| `key`          | One way to the key. Plain text is a script on your Mac that prints it. A map names one of `script`, `env` (a variable of your Mac, by name), `file` (a path on your Mac that starts with `/` or `~/`) or `terminal: true` (the sign-in the agent’s own program has on your Mac). A Claude plan needs no `key`: Claude Code signs in where it runs. |
| `key.as`       | `variable` makes Bento set the key as a variable when the agent starts. Left out, the agent asks Bento for the key when it needs one, so a new key needs no restart.                                                                                                                                                                               |
| `key.variable` | The name of that variable. Left out, it is `ANTHROPIC_API_KEY` for a Claude Code API key, `ANTHROPIC_AUTH_TOKEN` for a Claude Code gateway and `OPENAI_API_KEY` for a Codex API key.                                                                                                                                                               |
| `key.keep`     | The minutes an agent keeps a key before it asks again, or `until-quit`. Left out, it is 60.                                                                                                                                                                                                                                                        |
| `gateway`      | `url`, the address of the gateway. `fable`, `opus`, `sonnet` and `haiku` are the names Claude Code sends when an agent asks for that model, `model` is a Codex gateway’s default model, and `models` lists more models the account offers.                                                                                                         |
| `gets`         | More variables the agent gets with this account, as `NAME: value`.                                                                                                                                                                                                                                                                                 |

.bento/space.yml

```yaml
account: team-gateway
accounts:
  team-gateway:
    for: claude
    kind: gateway
    key:
      script: op read op://Engineering/llm-gateway/token
      keep: 30
    gateway:
      url: https://llm.example.com
      opus: claude-opus
      sonnet: claude-sonnet
```

### `mcp.through` {#mcp.through}

* one of 2, default `bento`
* Space Settings › Agent › **Who signs in**

Whether bento or the agent holds MCP server credentials.

* `bento`
* `agent` (looser). In the app: The agent

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  through: bento
```

### `mac.agent-tools` {#mac.agent-tools}

* one of 2, default `true`
* Space Settings › Agent › **Agents' bento tools**

Lets agents send notifications and propose worktrees.

* `false`. In the app: Off
* `true`. In the app: On

- Set in: This Mac
- Reaches: From each agent's next call: no restart

## Sandbox {#sandbox}

### `sandbox.runs-in` {#sandbox.runs-in}

* one of 4, default `none`
* Space Settings › Sandbox › **Runs in**

Where agents run. Values: none (your Mac), mac (Mac sandbox), docker, or vm (Private VM).

* `vm`. In the app: Private VM
* `docker`
* `mac`. In the app: Mac sandbox
* `none`. In the app: No sandbox

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
sandbox:
  runs-in: none
```

### `sandbox.network` {#sandbox.network}

* one of 5, default not set
* Space Settings › Sandbox › **Network**

Network access allowed for agents: one of the words, or another combination of its parts as {internet: every-port|https|listed-addresses, mac-ports: true, local-network: true}, a box only where it is ticked. At listed-addresses agents reach only what sandbox.except lists (exact names, no \*.), their model and bento; no name server. On a Claude plan Anthropic's API takes any account's sign-in.

* `{internet: listed-addresses}`. In the app: HTTPS to listed addresses
* `listed`. In the app: HTTPS and listed ports
* `no-local`. In the app: Internet
* `open`. In the app: Internet and your Mac's ports
* `host`

- Takes: `open | no-local | host | listed | {internet: listed-addresses | https | every-port, mac-ports: true, local-network: true}` (required once runs-in is set; the parts: another network)
- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Mac sandbox, Docker and Private VM
- Not in No sandbox: everything is reachable

.bento/space.yml

```yaml
sandbox:
  network: no-local
```

### `sandbox.except` {#sandbox.except}

* a list, default not set
* Space Settings › Sandbox › **Addresses let through**

Host or network addresses allowed through the sandbox firewall.

* Takes: `[addresses no-local lets through]`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Docker and Private VM
* Not in No sandbox: all addresses are already reachable without a sandbox
* Not in Mac sandbox: the Mac sandbox can't filter by address

.bento/space.yml

```yaml
sandbox:
  except:
    - {address: db.local, note: the db}
```

### `sandbox.ports` {#sandbox.ports}

* a list, default not set
* Space Settings › Sandbox › **Listed ports**

Sandbox ports forwarded to localhost when they start listening.

* Takes: `[3000, {port: 4321, name: web, keep: true}]`
* Set in: `space.yml` or `space.local.yml`
* Reaches: Forwarded when the port listens: no restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: servers listen on your Mac directly

.bento/space.yml

```yaml
sandbox:
  ports:
    - {port: 4321, name: web, keep: true}
```

### `sandbox.docker` {#sandbox.docker}

* one of 2, default `none`
* Space Settings › Sandbox › **Docker inside**

Whether agents can reach a Docker engine.

* `none`
* `socket` (looser). In the app: Your Docker's socket

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Docker and Private VM
- Not in No sandbox: the agent uses your Docker, as you
- Not in Mac sandbox: the socket is your whole Mac; Docker through bento comes later

.bento/space.yml

```yaml
sandbox:
  docker: none
```

### `sandbox.allow-sudo` {#sandbox.allow-sudo}

* one of 2, default `false`
* Space Settings › Sandbox › **Root (sudo)**

Allows sudo inside the container (never on your Mac).

* `false`. In the app: Off
* `true` (looser). In the app: On

- Takes: `true` (sudo works in a Docker container (root inside it only))
- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Docker and Private VM
- Not in No sandbox: agents run as you on your Mac
- Not in Mac sandbox: agents run as you on your Mac; the Mac sandbox has no root to give

.bento/space.yml

```yaml
sandbox:
  allow-sudo: false
```

### `sandbox.git` {#sandbox.git}

* one of 3, default `read-only`
* Space Settings › Sandbox › **Git**

In the main checkout and worktrees.

Git access in the main checkout and worktrees: hidden, read-only, or commit.

* `hidden`
* `read-only`
* `commit` (looser). In the app: Read and write

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Mac sandbox, Docker and Private VM
- Not in No sandbox: git is fully writable
- Needs: a git repository

.bento/space.yml

```yaml
sandbox:
  git: read-only
```

### `sandbox.worktrees` {#sandbox.worktrees}

* one of 3, default `hidden`
* Space Settings › Sandbox › **Other worktrees**

Access to the space's other worktrees: hidden, read, or write.

* `hidden`
* `read` (looser). In the app: Read-only
* `write` (looser). In the app: Read and write

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Mac sandbox, Docker and Private VM
- Not in No sandbox: the agent sees your whole disk
- Needs: a git repository

.bento/space.yml

```yaml
sandbox:
  worktrees: hidden
```

### `sandbox.home` {#sandbox.home}

* one of 3, default `live`
* Space Settings › Sandbox › **Home config**

How \~/.claude (or \~/.codex) is shared with agents.

Values: live (read-only), shared (one-time copy), or none.

* `none`. In the app: Nothing
* `shared`. In the app: Copy of \~/.claude
* `live`. In the app: \~/.claude, live

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Mac sandbox, Docker and Private VM
- Not in No sandbox: the agent uses your real \~/.claude, writable

.bento/space.yml

```yaml
sandbox:
  home: live
```

### `sandbox.skills` {#sandbox.skills}

* one of 3, default `read`
* Space Settings › Sandbox › **Skills from your home folder**

Access to skills in your home folder: off, read, or write. Claude Code reads \~/.claude/skills (following symlinks); Codex reads \~/.agents/skills and \~/.codex/skills.

* `off`
* `read`. In the app: Read-only
* `write` (looser). In the app: Read and write

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Mac sandbox, Docker and Private VM
- Not in No sandbox: the agent uses your skills as they are, writable

.bento/space.yml

```yaml
sandbox:
  skills: read
```

### `sandbox.tools` {#sandbox.tools}

* one of 3, default `space`
* Space Settings › Sandbox › **Agents use bento's MCP**

Lets agents propose git/worktree cards and read the Agents list.

* `off`
* `space`. In the app: On
* `all` (looser). In the app: On, and every other space known and seen

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
sandbox:
  tools: space
```

### `sandbox.other-spaces.*` {#sandbox.other-spaces.*}

* one per name, default not set
* Space Settings › Sandbox › **Your other spaces**

What agents can see of your other spaces (existence, progress, or files).

Key suffix is "every" or a space folder path.

* Takes: `{every | ~/a/space's/folder: [know, see, read]}` (what agents reach of your other spaces; space.local.yml only)
* Set in: `space.local.yml`
* Reaches: From each agent's next call: no restart
* Applies in: Docker and Private VM
* Not in No sandbox: without a sandbox, bento can't hide other spaces from agents
* Not in Mac sandbox: the Mac sandbox can't hide spaces from agents; other spaces' files stay unreadable

.bento/space.local.yml

```yaml
sandbox:
  other-spaces:
    every: [know]
```

### `sandbox.agent` {#sandbox.agent}

* text, default not set
* Space Settings › Sandbox › **Command inside (older)**

Legacy override for Command inside the sandbox (can only be removed).

* Takes: `the agent's command line inside, over agent.command (older)`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Mac sandbox, Docker and Private VM
* Not in No sandbox: set in the Agent tab

.bento/space.yml

```yaml
sandbox:
  agent: claude
```

### `sandbox.env.*` {#sandbox.env.*}

* one per name, default not set
* Space Settings › Sandbox › **Variable**

Environment variable passed to agents.

Set a literal value or {from-mac: true} to forward your Mac's variable.

* Takes: `{NAME: value | {from-mac: true}}`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Mac sandbox, Docker and Private VM
* Not in No sandbox: nothing to set up

.bento/space.yml

```yaml
sandbox:
  env:
    A: {from-mac: true}
```

### `sandbox.caches.*` {#sandbox.caches.*}

* one per name, default not set
* Space Settings › Sandbox › **Cache**

Package manager cache for Go, npm, pnpm, Yarn, uv, Poetry, pip, Maven, Gradle, NuGet, Composer, and SwiftPM.

Values: fresh, shared, copy, mac-read (or gomac), mac, off, or {start, path, volume}.

* Takes: `{name: fresh | gomac | mac-read | copy | shared | mac | off | {path, volume, start, env}}`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Mac sandbox, Docker and Private VM
* Not in No sandbox: tools use your Mac's own caches

The name under `sandbox.caches` is one of Bento’s own caches (`go-mod`, `go-build`, `npm`, `pnpm`, `yarn`, `uv`, `poetry`, `pip`, `maven`, `gradle`, `nuget`, `composer`, `swiftpm`) or a word of your own. Bento turns on the caches a repository’s files call for (`go.mod`, `package.json`), so you name a cache in `space.yml` only to change how it starts, to turn it off or to add one of your own.

| Value                        | How the cache starts                                                                                                                                                                                        |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `fresh`                      | A volume of its own for this space.                                                                                                                                                                         |
| `gomac`                      | A volume for this space, and your Mac’s Go downloads beside it, read-only.                                                                                                                                  |
| `mac-read`                   | A volume for this space, and your Mac’s own folder of the same tool beside it, read-only.                                                                                                                   |
| `copy`                       | A volume for this space, copied from your Mac once.                                                                                                                                                         |
| `shared`                     | One volume for every space.                                                                                                                                                                                 |
| `mac`                        | Your Mac’s own folder, writable, after you confirm it.                                                                                                                                                      |
| `off`                        | No cache, where Bento would turn one on.                                                                                                                                                                    |
| `{path, volume, start, env}` | A cache of your own or a changed one: `path` is where it is inside the sandbox, `volume` reuses a volume by name, `start` is one of the words above, and `env` holds the variables that point a tool at it. |

.bento/space.yml

```yaml
sandbox:
  runs-in: docker
  network: no-local
  caches:
    go-mod: gomac
    npm: shared
    pip: off
    bazel:
      path: /home/agent/.cache/bazel
      start: fresh
      env:
        BAZEL_DISK_CACHE: /home/agent/.cache/bazel
```

### `sandbox.built-inside` {#sandbox.built-inside}

* a list, default not set
* Space Settings › Sandbox › **Folders built inside**

Worktree folders kept inside the sandbox instead of shared with your Mac.

* Takes: `[folders of the worktree kept in the sandbox]`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` applies without your Allow
* Applies in: No sandbox, Docker and Private VM
* Not in Mac sandbox: the Mac sandbox builds with your Mac's tools, so build output stays in the worktree

.bento/space.yml

```yaml
sandbox:
  built-inside: [node_modules]
```

### `sandbox.folders.*` {#sandbox.folders.*}

* one per name, default not set
* Space Settings › Sandbox › **Extra folder**

Folder of your Mac mounted for agents (read-only or writable).

* Takes: `{~/on/the/mac: /inside | ~/inside | {at: /inside, read-only: true}}` (\~: each side's home)
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Mac sandbox, Docker and Private VM
* Not in No sandbox: the agent sees your whole disk

.bento/space.yml

```yaml
sandbox:
  folders:
    ~/data: {at: /data, read-only: true}
```

### `sandbox.limits.memory-mb` {#sandbox.limits.memory-mb}

* a number, default not set
* Space Settings › Sandbox › **Memory**

Maximum container memory in MB.

* `sandbox.limits` takes: `memory-mb, cpus, memory-percent, cpus-percent`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` applies without your Allow
* Applies in: Docker and Private VM
* Not in No sandbox: no boundary to apply them to
* Not in Mac sandbox: macOS has no per-process limits

.bento/space.yml

```yaml
sandbox:
  limits:
    memory-mb: 8192
```

### `sandbox.limits.cpus` {#sandbox.limits.cpus}

* a number, default not set
* Space Settings › Sandbox › **CPUs**

Maximum container CPUs.

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` applies without your Allow
* Applies in: Docker and Private VM
* Not in No sandbox: no boundary to apply them to
* Not in Mac sandbox: macOS has no per-process limits

.bento/space.yml

```yaml
sandbox:
  limits:
    cpus: 2
```

### `sandbox.limits.memory-percent` {#sandbox.limits.memory-percent}

* a number, default not set
* Space Settings › Sandbox › **Memory, in percent**

Percentage of Docker's memory limit.

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` applies without your Allow
* Applies in: Docker and Private VM
* Not in No sandbox: no boundary to apply them to
* Not in Mac sandbox: macOS has no per-process limits

.bento/space.yml

```yaml
sandbox:
  limits:
    memory-percent: 50
```

### `sandbox.limits.cpus-percent` {#sandbox.limits.cpus-percent}

* a number, default not set
* Space Settings › Sandbox › **CPUs, in percent**

Percentage of Docker's CPU limit.

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` applies without your Allow
* Applies in: Docker and Private VM
* Not in No sandbox: no boundary to apply them to
* Not in Mac sandbox: macOS has no per-process limits

.bento/space.yml

```yaml
sandbox:
  limits:
    cpus-percent: 25
```

### `sandbox.vm.cpus` {#sandbox.vm.cpus}

* a number, default not set
* Space Settings › Sandbox › **VM CPUs**

- `sandbox.vm` takes: `cpus (a number or max), memory-gb, disk-gb, stop-after-min`
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` applies without your Allow
- Applies in: Private VM
- Not in No sandbox, Mac sandbox and Docker: Private VM only

.bento/space.yml

```yaml
sandbox:
  vm:
    cpus: 4
```

### `sandbox.vm.memory-gb` {#sandbox.vm.memory-gb}

* a number, default not set
* Space Settings › Sandbox › **VM memory**

- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` applies without your Allow
- Applies in: Private VM
- Not in No sandbox, Mac sandbox and Docker: Private VM only

.bento/space.yml

```yaml
sandbox:
  vm:
    memory-gb: 8
```

### `sandbox.vm.disk-gb` {#sandbox.vm.disk-gb}

* a number, default not set
* Space Settings › Sandbox › **VM disk**

Private VM disk size in GB (grows on next start; never shrinks).

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` applies without your Allow
* Applies in: Private VM
* Not in No sandbox, Mac sandbox and Docker: Private VM only

.bento/space.yml

```yaml
sandbox:
  vm:
    disk-gb: 60
```

### `sandbox.vm.stop-after-min` {#sandbox.vm.stop-after-min}

* a number, default not set
* Space Settings › Sandbox › **VM stops after**

Minutes of idle time (no running agents) before the Private VM stops.

* Set in: `space.yml` or `space.local.yml`
* Reaches: From each agent's next call: no restart
* A change in `space.yml` applies without your Allow
* Applies in: Private VM
* Not in No sandbox, Mac sandbox and Docker: Private VM only

.bento/space.yml

```yaml
sandbox:
  vm:
    stop-after-min: 30
```

### `sandbox.extras` {#sandbox.extras}

* a list, default not set
* Space Settings › Sandbox › **GPU and extras**

The GPU, and the Mac sandbox's extras (WebKit, terminals).

* Takes: `[gpu, webkit, terminals]` (gpu: Metal on the Mac, the engine host's in Docker; the rest Mac sandbox only)
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
sandbox:
  extras: [gpu]
```

### `mac.always-forward` {#mac.always-forward}

* a value, default not set
* Space Settings › Sandbox › **Always forward**

Sandbox ports forwarded to localhost on this Mac when they start listening.

* Set in: This Mac
* Reaches: Forwarded when the port listens: no restart
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: servers listen on your Mac directly

### `mac.repository-trust` {#mac.repository-trust}

* one of 2, default `restricted`
* Space Settings › Sandbox › **Repository**

Whether space.yml waits for your Allow (Restricted) or applies without asking (Trusted).

Values: restricted or trusted. Only the user sets it: a change goes on your card, amber, and Approve is theirs.

* `restricted`
* `trusted` (looser)

- Set in: This Mac
- Reaches: New agents get it; running ones keep theirs until a restart

## MCP and permissions {#mcp-and-permissions}

### `mcp.hold-writes` {#mcp.hold-writes}

* one of 2, default not set
* Space Settings › MCP and permissions › **Writes wait (older)**

Legacy setting for whether write/delete tools ask first.

* `yes`
* `no`

- Takes: `yes | no` (old word: no is runs for not-marked and destructive)
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  hold-writes: yes
```

### `mcp.read-only` {#mcp.read-only}

* one of 3, default not set
* Space Settings › MCP and permissions › **Reads**

Default policy for read-only MCP tools.

* `off`
* `asks`
* `runs`

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  read-only: runs
```

### `mcp.not-marked` {#mcp.not-marked}

* one of 3, default not set
* Space Settings › MCP and permissions › **Changes**

Default policy for MCP tools that modify state.

* `off`
* `asks`
* `runs`

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  not-marked: asks
```

### `mcp.destructive` {#mcp.destructive}

* one of 3, default not set
* Space Settings › MCP and permissions › **Deletes**

Default policy for destructive MCP tools.

* `off`
* `asks`
* `runs`

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  destructive: off
```

### `mcp.servers.*.through` {#mcp.servers.*.through}

* one of 2, default not set
* Space Settings › MCP and permissions › **Who signs in to this server**

Whether bento or the agent holds this server's sign-in.

* `bento`
* `agent`. In the app: The agent

- `mcp.servers` takes: `{name: bento | agent | {through, hold-writes, read-only, not-marked, destructive, tools: {tool: off | asks | runs}}}` (a project's runs on one of your own servers counts as asks)
- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  servers:
    github:
      through: agent
```

### `mcp.servers.*.hold-writes` {#mcp.servers.*.hold-writes}

* one of 2, default not set
* Space Settings › MCP and permissions › **This server's writes wait (older)**

Legacy setting for whether this server's write tools ask first.

* `yes`
* `no`

- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  servers:
    github:
      hold-writes: yes
```

### `mcp.servers.*.read-only` {#mcp.servers.*.read-only}

* one of 3, default not set
* Space Settings › MCP and permissions › **This server's reads**

Policy for this server's read-only tools: off, asks, or runs.

* `off`
* `asks`
* `runs`

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  servers:
    github:
      read-only: runs
```

### `mcp.servers.*.not-marked` {#mcp.servers.*.not-marked}

* one of 3, default not set
* Space Settings › MCP and permissions › **This server's changes**

Policy for this server's tools that modify state: off, asks, or runs.

* `off`
* `asks`
* `runs`

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  servers:
    github:
      not-marked: asks
```

### `mcp.servers.*.destructive` {#mcp.servers.*.destructive}

* one of 3, default not set
* Space Settings › MCP and permissions › **This server's deletes**

Policy for this server's destructive tools: off, asks, or runs.

* `off`
* `asks`
* `runs`

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  servers:
    github:
      destructive: off
```

### `mcp.servers.*.tools.*` {#mcp.servers.*.tools.*}

* one of 3, default not set
* Space Settings › MCP and permissions › **Tool**

Policy for a specific MCP tool: off, asks, or runs.

* `off`
* `asks`
* `runs`

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: From each agent's next call: no restart
- A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
mcp:
  servers:
    github:
      tools:
        create_issue: asks
```

### `mac.github-reads` {#mac.github-reads}

* a value, default not set
* Space Settings › MCP and permissions › **GitHub reads**

Repositories agents can read via bento's GitHub integration.

* Set in: This Mac
* Reaches: From each agent's next call: no restart

### `mac.github-writes` {#mac.github-writes}

* a value, default not set
* Space Settings › MCP and permissions › **GitHub writes**

What agents change on GitHub through bento without asking, per repository and area.

Rows \[{repo: "owner/name", code: yes, pull_requests: ask, issues: no, actions: ask, merges: ask}]: yes runs at once, ask goes on the card, no refuses; yes only on the space's own repositories. Your own space's change always goes on your card.

* Set in: This Mac
* Reaches: From each agent's next call: no restart

### `mac.changes` {#mac.changes}

* a value, default not set
* Space Settings › MCP and permissions › **Changes in bento**

What agents change in bento itself without asking: worktrees, agents, tabs.

A map {in-bento: yes, close_tab: no}: in-bento answers for worktrees, agents and tabs, a tool's kind sets it apart; yes runs at once, ask goes on the card, no refuses. Your own space's change always goes on your card.

* Set in: This Mac
* Reaches: From each agent's next call: no restart

### `mac.server-reviews` {#mac.server-reviews}

* a value, default not set
* Space Settings › MCP and permissions › **Servers you allowed**

MCP servers allowed for this space, a task, or never.

* Set in: This Mac
* Reaches: New agents get it; running ones keep theirs until a restart

## Worktrees {#worktrees}

### `worktree.path` {#worktree.path}

* text, default `.worktrees/{{ branch }}`
* Space Settings › Worktrees › **Where a worktree goes**

Path for new worktrees, relative to the main checkout.

* Takes: `.worktrees/{{ branch }}` (relative to the main checkout; {{ repo }} too)
* Set in: `space.yml` or `space.local.yml`
* Reaches: New worktrees only
* Any change in `space.yml` waits for your Allow
* Needs: a git repository

.bento/space.yml

```yaml
worktree:
  path: .worktrees/{{ branch }}
```

### `worktree.on-create` {#worktree.on-create}

* text, default not set
* Space Settings › Worktrees › **When a worktree is made**

Script run on your Mac in the new checkout before its first agent.

* Takes: `script or .bento/file, on the Mac, in the new checkout, before its first agent`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New worktrees only
* A change in `space.yml` waits for your Allow unless it is tighter
* Needs: a git repository

.bento/space.yml

```yaml
worktree:
  on-create: make setup
```

### `worktree.on-remove` {#worktree.on-remove}

* text, default not set
* Space Settings › Worktrees › **When a worktree is removed**

Script run on your Mac in the checkout before removal.

* Takes: `script or .bento/file, on the Mac, in the checkout, before it is removed`
* Set in: `space.yml` or `space.local.yml`
* Reaches: From each agent's next call: no restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Needs: a git repository

.bento/space.yml

```yaml
worktree:
  on-remove: make clean
```

## Review {#review}

### `review.disabled` {#review.disabled}

* a list, default not set
* Space Settings › Review › **Patterns switched off**

Built-in or .gitattributes patterns disabled for this space.

* Takes: `["/testdata/"]` (built-in or .gitattributes globs switched off here)
* Set in: `space.yml` or `space.local.yml`
* Reaches: From each agent's next call: no restart
* A change in `space.yml` applies without your Allow

.bento/space.yml

```yaml
review:
  disabled: ["**/testdata/**"]
```

### `review.patterns` {#review.patterns}

* a list, default not set
* Space Settings › Review › **Patterns**

Custom globs marking generated, vendored, lock, or fixture files.

* Takes: `[{glob: "**/gen-*.go", is: generated | vendored | lock | fixture | always-review, command: make gen}]` (command: what made a generated pattern's files, run from the worktree's root; optional)
* Set in: `space.yml` or `space.local.yml`
* Reaches: From each agent's next call: no restart
* A change in `space.yml` waits for your Allow unless it is tighter

.bento/space.yml

```yaml
review:
  patterns:
    - {glob: "**/gen-*.go", is: generated, command: make gen}
```

### `review.rules.*` {#review.rules.*}

* one per name, default not set
* Space Settings › Review › **Review rule**

How a review rule treats matching files here: fold, lower, or off.

* Takes: `{rule: fold | lower | off | {effect: lower, points: -3}}`
* Set in: `space.yml` or `space.local.yml`
* Reaches: From each agent's next call: no restart
* A change in `space.yml` applies without your Allow

.bento/space.yml

```yaml
review:
  rules:
    symlinks: off
```

## Image and tools {#image-and-tools}

### `sandbox.image.dockerfile` {#sandbox.image.dockerfile}

* a value, default not set
* Space Settings › Image and tools › **Dockerfile**

Custom Dockerfile used instead of bento's default.

* `sandbox.image` takes: `dockerfile, context, tag, user, own-claude, args: {NAME: value | {run: command on the Mac, every: 6h}}`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

The keys under `sandbox.image` describe one image. Without `dockerfile`, agents run in Bento’s own image.

| Field        | What it takes                                                                                                                                                                                                                                    |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `dockerfile` | A file inside the repository, written from its top.                                                                                                                                                                                              |
| `context`    | The build folder, inside the repository. Left out, it is the Dockerfile’s folder.                                                                                                                                                                |
| `tag`        | The name of the built image. Left out, Bento makes one from the space. Bento refuses a name under `bento/`: those are its own images.                                                                                                            |
| `user`       | The user the agent runs as. Left out, it is the image’s `USER`.                                                                                                                                                                                  |
| `own-claude` | `true` runs the Claude Code installed in the image. Left out, Bento provides Claude Code in the version your Mac has.                                                                                                                            |
| `args`       | Build arguments, as `NAME: value`. With `{run, every}`, Bento runs the command on your Mac, passes its output as the argument and builds the image again when the output changes. `every` is how often Bento runs it. Left out, it is six hours. |

.bento/space.yml

```yaml
sandbox:
  runs-in: docker
  network: no-local
  image:
    dockerfile: .bento/Dockerfile
    context: .
    args:
      GO_VERSION: "1.25"
      BUILT_ON: {run: date +%F, every: 24h}
```

### `sandbox.image.context` {#sandbox.image.context}

* text, default not set
* Space Settings › Image and tools › **Build folder**

Build context folder for the Dockerfile.

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* Any change in `space.yml` waits for your Allow
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
sandbox:
  image:
    context: .
```

### `sandbox.image.tag` {#sandbox.image.tag}

* text, default not set
* Space Settings › Image and tools › **Image tag**

Tag name for the built sandbox image.

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* Any change in `space.yml` waits for your Allow
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
sandbox:
  image:
    tag: x
```

### `sandbox.image.user` {#sandbox.image.user}

* text, default not set
* Space Settings › Image and tools › **Image user**

User account the agent runs as inside the container.

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* Any change in `space.yml` waits for your Allow
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
sandbox:
  image:
    user: dev
```

### `sandbox.image.own-claude` {#sandbox.image.own-claude}

* one of 2, default `false`
* Space Settings › Image and tools › **The image's own Claude Code**

Use the Claude Code installed in the image instead of bento's.

* `false`. In the app: Off
* `true` (looser). In the app: On

- Values listed: tightest first
- Set in: `space.yml` or `space.local.yml`
- Reaches: New agents get it; running ones keep theirs until a restart
- A change in `space.yml` waits for your Allow unless it is tighter
- Applies in: Docker and Private VM
- Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
sandbox:
  image:
    own-claude: false
```

### `sandbox.image.args.*` {#sandbox.image.args.*}

* one per name, default not set
* Space Settings › Image and tools › **Build argument**

Docker build arg value, or a command on your Mac whose output supplies it.

* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
sandbox:
  image:
    args:
      V: {run: date, every: 6h}
```

### `tools.*` {#tools.*}

* one per name, default not set
* Space Settings › Image and tools › **Tool**

Pinned tool version from bento's catalogue across all sandboxes.

* Takes: `{node: 24, python: "3.14", go: latest}` (bento's catalogue: latest, lts, 24, 24.11 or 24.11.1) (bento's image (Docker, the VM) has no languages: name every one the project runs) (npm:\<package> is a package from npm, with node beside it) (any other tool is from mise's registry and needs its files frozen: propose_tools, or Image and tools' search)
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
tools:
  node: "24"
```

### `tool-updates.*` {#tool-updates.*}

* one per name, default not set
* Space Settings › Image and tools › **Tool's updates**

When a tool updates: asks (ask first), after-3-days (three days after release), or at-once.

* Takes: `{npm:@openai/codex: after-3-days}` (a tool that takes newer releases by itself: after-3-days or at-once; left out, bento asks before each)
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
tool-updates:
  node: after-3-days
```

### `packages` {#packages}

* a list, default not set
* Space Settings › Image and tools › **Packages**

apt packages installed as root in the Linux sandbox image.

* Takes: `[postgresql-client]` (apt names, a layer on bento's image; Docker and the VM only)
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Docker and Private VM
* Not in No sandbox and Mac sandbox: runs your Mac's own tools

.bento/space.yml

```yaml
packages: [postgresql-client]
```

## Runs on your Mac {#runs-on-your-mac}

### `sandbox.secrets.*` {#sandbox.secrets.*}

* one per name, default not set
* Space Settings › Runs on your Mac › **Secret**

Secret passed to agents via a command on your Mac.

* Takes: `{NAME: command on the Mac | {run, env, keychain, from-file: /or/~/path on the Mac (tried in this order as written), file: /inside/path, for: agent | all | services, required, signin, then}}`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Mac sandbox, Docker and Private VM
* Not in No sandbox: it has your whole environment and Keychain

The name under `sandbox.secrets` is the variable that receives the secret. Plain text is a command on your Mac that prints it. A map names the places Bento looks, in the order you write them. Bento never stores the value, and it asks before a command runs for the first time, for its exact text.

| Field       | What it takes                                                                                                                                                                                                         |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `run`       | A command on your Mac whose output is the secret.                                                                                                                                                                     |
| `env`       | A variable of your Mac, by name.                                                                                                                                                                                      |
| `keychain`  | The name of a Keychain item.                                                                                                                                                                                          |
| `from-file` | A path on your Mac that starts with `/` or `~/`.                                                                                                                                                                      |
| `file`      | A path inside the sandbox. Bento writes the secret there and puts the path in the variable.                                                                                                                           |
| `for`       | Who gets it. `agent`, the default, is the agent and what it runs. `all` is everything in the sandbox, shells you open there too. `services` is only the space’s services on your Mac: nothing in the sandbox gets it. |
| `required`  | `true` stops the start when no place has the secret. Left out, the agent starts without it and Bento marks it with a badge.                                                                                           |
| `then`      | A command Bento runs inside the sandbox once the secret is in place.                                                                                                                                                  |

.bento/space.yml

```yaml
sandbox:
  runs-in: docker
  network: no-local
  secrets:
    NPM_TOKEN: op read op://Engineering/npm/token
    GOOGLE_APPLICATION_CREDENTIALS:
      keychain: watermill-ci-service-account
      from-file: ~/keys/watermill-ci.json
      file: /run/gcloud.json
      required: true
      then: gcloud auth login --cred-file /run/gcloud.json
```

### `sandbox.setup` {#sandbox.setup}

* text, default not set
* Space Settings › Runs on your Mac › **Setup**

Script run before each agent starts, inside its environment.

* Takes: `script run where the agent runs, before it, at every start; a failing line stops the start`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Mac sandbox, Docker and Private VM
* Not in No sandbox: nothing to set up

.bento/space.yml

```yaml
sandbox:
  setup: make setup
```

### `sandbox.services.*` {#sandbox.services.*}

* one per name, default not set
* Space Settings › Runs on your Mac › **Service**

Service command on your Mac started on demand when agents try to reach it.

* Takes: `{name: {run: command on the Mac, health: url, secrets: [NAME]}}`
* Set in: `space.yml` or `space.local.yml`
* Reaches: New agents get it; running ones keep theirs until a restart
* A change in `space.yml` waits for your Allow unless it is tighter
* Applies in: Mac sandbox, Docker and Private VM
* Not in No sandbox: nothing to set up

.bento/space.yml

```yaml
sandbox:
  services:
    db: {run: pg, health: http://localhost:5432, secrets: [TOKEN]}
```

### `mac.script-consent` {#mac.script-consent}

* on or off, default `false`
* Space Settings › Runs on your Mac › **Scripts on your Mac**

Repository scripts you allowed on your Mac, keyed by exact text.

* Set in: This Mac
* Reaches: From each agent's next call: no restart

### `mac.scripts.*` {#mac.scripts.*}

* one of 3, default `asks`
* Space Settings › Runs on your Mac › **Script on your Mac**

Whether this repository script can run on your Mac without asking.

Values: asks (asks first), allowed (for exact text), or never.

* `never`. In the app: Doesn't run
* `asks`. In the app: Asks first
* `allowed` (looser)

- Set in: This Mac
- Reaches: From each agent's next call: no restart

### `mac.scripts.*.*` {#mac.scripts.*.*}

* one of 3, default `asks`
* Space Settings › Runs on your Mac › **Script on your Mac**

Whether this repository script can run on your Mac without asking.

Values: asks (asks first), allowed (for exact text), or never.

* `never`. In the app: Doesn't run
* `asks`. In the app: Asks first
* `allowed` (looser)

- Set in: This Mac
- Reaches: From each agent's next call: no restart

## Keys outside Space Settings {#keys-outside-space-settings}

These keys of `space.yml` have no row in Space Settings.

* `frozen.*`: Frozen files of. From the team: always asks (any change in `space.yml` waits for your Allow). In the file: `{tool: {for, version, backend, files: {linux-arm64: {url, checksum}}}}` (written by bento: each tool's files, checked at every start; an npm tool has graph: {digest, manifest, lock} in place of files, a Go tool go-mod: {module, sum, mod-sum, go-sum, go})
* `frozen-packages`: Frozen packages. From the team: always asks (any change in `space.yml` waits for your Allow)
* `actions`: Actions. From the team: always asks (any change in `space.yml` waits for your Allow)

## Complete example {#complete-example}

This file holds every key `space.yml` can hold, once, with placeholder values. One of Bento’s tests keeps it equal to what Bento reads.

.bento/space.yml

```yaml
agent:
  command: claude
  dir: .
  effort: high
run: make run
run-name: Build and run
icon: database
colour: indigo
account: team
accounts:
  team:
    for: claude
    kind: gateway
    key:
      script: op read op://x/key
      as: variable
      variable: ANTHROPIC_API_KEY
      keep: 30
    gateway:
      url: https://gw.example
      fable: {model: f, context: 1000000}
      opus: o
      sonnet: s
      haiku: h
      model: m
      models: [m1, {model: m2, context: 200000}]
    gets:
      FOO: bar
  env-key:
    for: codex
    kind: api-key
    key: {env: OPENAI_API_KEY}
  file-key:
    kind: api-key
    key: {file: ~/.keys/anthropic}
  terminal-key:
    kind: api-key
    key: {terminal: true}
sandbox:
  runs-in: docker
  network: no-local
  except:
    - {address: db.local, note: the db}
  ports:
    - {port: 4321, name: web, keep: true}
  docker: socket
  allow-sudo: true
  git: commit
  worktrees: read
  home: live
  skills: write
  tools: space
  other-spaces:
    every: [know]
    ~/src/watermill: [know, see, read]
  image:
    dockerfile: Dockerfile
    context: .
    tag: x
    user: dev
    own-claude: true
    args:
      V: {run: date, every: 6h}
  agent: claude
  env:
    A: {from-mac: true}
  caches:
    go: {path: /go, volume: v, start: fresh, off: false, env: {GOPATH: /go}}
  built-inside: [node_modules]
  folders:
    ~/data: {at: /data, read-only: true}
  secrets:
    TOKEN: {run: x, env: X, keychain: k, from-file: /f, file: /in, for: all, required: true, signin: false, then: y}
  setup: make setup
  services:
    db: {run: pg, health: http://localhost:5432, secrets: [TOKEN]}
  limits:
    memory-mb: 8192
    cpus: 2
    memory-percent: 50
    cpus-percent: 25
  vm:
    cpus: 4
    memory-gb: 8
    disk-gb: 60
    stop-after-min: 30
  extras: [gpu]
mcp:
  through: bento
  hold-writes: yes
  read-only: runs
  not-marked: asks
  destructive: off
  servers:
    github:
      through: agent
      hold-writes: yes
      read-only: runs
      not-marked: asks
      destructive: off
      tools:
        create_issue: asks
worktree:
  path: .worktrees/{{ branch }}
  on-create: make setup
  on-remove: make clean
review:
  disabled: ["**/testdata/**"]
  patterns:
    - {glob: "**/gen-*.go", is: generated, command: make gen}
  rules:
    symlinks: off
    fixtures: {effect: lower, points: -3}
tools:
  node: "24"
  go: latest
tool-updates:
  node: after-3-days
packages: [postgresql-client]
frozen:
  acme:
    for: "1.0"
    version: "1.0.0"
    backend: own
    own:
      source: https://dl.acme.io/{{version}}/acme
      bin: acme
      bin-path: bin
      strip: 1
      sign-in: github
      header: "Authorization: Bearer"
      version-list-url: https://dl.acme.io/versions
      version-regex: "v([0-9.]+)"
      also-at: /usr/local/bin/acme
    files:
      linux-arm64: {url: https://dl.acme.io/acme.tgz, checksum: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
  cli:
    version: "3.0.0"
    own:
      source: github:acme/cli
      version-list-url: https://api.acme.io/releases
      version-json-path: .tag
  lint:
    version: "2.0.0"
    backend: npm:lint
    graph:
      digest: "sha256:e047c8a2ba5953393e6a2cc47d33088c89aba0a6ba6279a95cb7e430f6153eaf"
      manifest: "{}"
      lock: "packages:\n  lint@2.0.0:\n    resolution: {integrity: sha512-AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8gISIjJCUmJygpKissLS4vMDEyMzQ1Njc4OTo7PD0+Pw==}\n"
      script: postinstall
      needs:
        - {command: node, range: ">=20", for: lint}
  gopls:
    version: "0.1.0"
    go-mod: {module: golang.org/x/tools/gopls, sum: "h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", mod-sum: "h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", go-sum: "x", go: "1.24"}
frozen-packages:
  snapshot: 20261104T000000Z
  jq:
    version: "1.7"
    sha256: {arm64: 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef}
actions: [build]
```

## Check a file {#check-a-file}

`bento config check` reads the two files of a repository as Bento does. Give it the main checkout, or run it there with no argument:

```shell-session
$ bento config check ~/src/watermill
ok: runs in Docker, network Internet; a worktree of feat/login goes to /Users/you/src/watermill/.worktrees/feat-login
runs on the Mac, once the repository is trusted there:
  on-create: .bento/provision.sh
  op read op://Engineering/npm/token
```

The first line says where agents run and where a new worktree goes. The lines after it are every command the files would run on your Mac. On a mistake, `bento config check` prints the file and the line (`.bento/space.yml line 3`) and exits with 1.

`bento config keys` prints every key with the values it takes, on one screen.
