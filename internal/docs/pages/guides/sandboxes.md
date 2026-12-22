# Sandboxes and tools: choose where agents run and add what they lack

> An agent's sandbox refused an address, or its image lacks a command. Pick where a space's agents run, add the one thing a sandbox lacks, and verify what it holds.

Page: https://bento.threedots.tech/docs/guides/sandboxes/

Each space picks one place for its agents: no sandbox, the Mac sandbox (macOS only), Docker or a Private VM (Beta). When a sandbox refuses something an agent needs, you add that one thing.

## Pick where agents run {#pick-where-agents-run}

![New Space for \~/src/watermill. Under How agents run here: No sandbox, Mac sandbox (picked, with what it blocks), Docker, and Private VM with a Beta mark.](/assets/docs/shots/start/first-agent/new-space.webp)

**New Space…** lists the places under **How agents run here**, and the picked one says what it blocks.

**New Space…** asks under **How agents run here**. To change it later:

1. Press `Cmd+;` (Ctrl+Alt+Shift+S on Linux) and open the **Sandbox** page of Space Settings.
2. Pick one of the places at the top of the page.
3. Restart each agent that should move, with `Cmd+R` (Ctrl+F5 on Linux).

* A place your computer can’t run is greyed and says why. On Linux the Mac sandbox isn’t listed.
* **New spaces run in**, in Settings › Sandboxing, sets what **New Space…** starts with.
* [What each place stops and leaves open](/docs/how-it-works/sandbox/#where-agents-can-run) is on the sandbox page.

## Fix what the sandbox refused {#fix-what-the-sandbox-refused}

![The notice claude ran column: the command isn't in watermill's Docker image. Its rows are Ran, Comes in (the Debian package bsdextrautils) and Add puts, and its buttons Not Now and Add bsdextrautils to watermill.](/assets/docs/shots/guides/sandboxes/missing-command.webp)

The notice names the command the image lacks and the package it comes in, and its button adds that package.

Bento puts a notice in the agent’s tab, with a button that fixes what the sandbox refused.

| The agent ran into                                          | The notice’s button                                         |
| ----------------------------------------------------------- | ----------------------------------------------------------- |
| An address the space’s network keeps out                    | **Allow 192.168.1.50:8123 for This Space**                  |
| `localhost:5432`, which inside a container is the container | **Allow Port 5432 for watermill**                           |
| A command the image lacks, such as `column`                 | **Add bsdextrautils to watermill**, the package it comes in |
| The memory limit, here 8 GB                                 | **Give 16 GB for watermill**                                |

Each button changes the space, and a balloon offers **Undo** for 10 seconds. An agent that needs a restart to get the change is offered **Restart**, or **Restart When Its Turn Ends** while it works.

Bento also tells the agent what was refused. The agent can propose the fix on its card as the row **Addresses let through**, **Tool**, **Packages** or **Folder**, which [waits for your approval](/docs/guides/cards-and-approvals/).

## Add a tool or a package {#add-a-tool-or-a-package}

![The Tools section with task typed in Add a tool. The results are task from mise's registry, checked against the vendor's own SHA-256 file in each release, and taskwarrior from Debian 13 packages, signed by Debian, each with an Add button.](/assets/docs/shots/guides/sandboxes/tools-search.webp)

A search for `task` finds it in mise's registry and in Debian 13 packages, and each result says who confirms its file.

1. Open Space Settings › Image and tools.
2. Type a name or a command in **Add a tool**.
3. Press **Add** on a result.

Bento freezes the tool’s version and the hash of each file. By default the version changes only when you take an update Bento offers.

* **Suggested from watermill’s files**, on the same page, lists what the project’s scripts run and the space lacks.
* Debian packages are greyed in the Mac sandbox and with your own Dockerfile.

## Let an address through {#let-an-address-through}

![The Network row of Space Settings › Sandbox at HTTPS to listed addresses, with the row Let through under it: registry.npmjs.org and a Change… button.](/assets/docs/shots/guides/sandboxes/let-through.webp)

Under **Network**, the row **Let through** shows that this space lets `registry.npmjs.org` through.

1. In Space Settings › Sandbox, find **Let through** under **Network**.
2. Press **Add…**, or **Change…** when the list has entries.
3. Type the address and press **Allow**.

* From Docker and the Private VM, a port of your Mac is `host.docker.internal:5432`, and code in the sandbox must use that name.
* At **HTTPS to listed addresses**, list each exact name: a `*.` entry lets nothing out.
* [The levels and boxes of **Network**](/docs/how-it-works/sandbox/#how-far-the-network-reaches) are on the sandbox page.

## Mount another folder {#mount-another-folder}

![The row Setup, services and folders unfolded, with \~/data /data ro typed under Extra folders. At its foot: Not allowed yet: folder \~/data, and the link Allow on This Mac….](/assets/docs/shots/guides/sandboxes/extra-folder.webp)

A folder that you add waits at the foot of the list until you allow it on this Mac.

1. In Space Settings › Sandbox, press **Change…** on **Setup, services and folders**.
2. Add a line to **Extra folders**, such as `~/data /data ro`, press **Allow on This Mac…** and confirm.

The line holds the path on your Mac, a path inside (Docker and the Private VM only) and `ro` for read-only.

## Forward a port to your computer {#forward-a-port-to-your-computer}

![The Ports panel of claude's sandbox. node on port 3000 is forwarded to localhost:3000, with Copy Address and Stop Forwarding, and postgres on port 5432 is not forwarded and has a Forward button.](/assets/docs/shots/guides/sandboxes/ports.webp)

**Ports** lists what listens in the agent's sandbox and where each forwarded port is on your computer.

1. Click **Ports**, at the right end of the row above the agent’s terminal.
2. Press **Forward** on the port’s row, then `Return`.

Opening the panel forwards nothing. At localhost, only programs on your computer reach a forwarded port.

* **Always Forward in watermill**, under the arrow beside **Forward**, forwards the port for every agent of the space.
* When an agent asks for a port, you answer **Forward Until You Close This Tab** or **Always Forward 3000 in watermill**.
* In the Mac sandbox a server already listens on your Mac, so **Ports** has nothing to forward.

## Verify a space’s sandbox {#verify-a-spaces-sandbox}

![The Sandboxes tab after Verify on the space payments: The sandbox held, 19 attempts blocked and 1 allowed by the space's settings, with every check listed under This Mac's files, Git, Network and Other programs.](/assets/docs/shots/how-it-works/sandbox/verify-listed-addresses.webp)

After **Verify**, the space's row lists every try with its result, and the one port this space lets through reads `allowed`.

1. Press `Opt+Cmd+S` (Ctrl+Alt+S on Linux) to open the **Sandboxes** tab.
2. Press **Verify** on the space’s row.

Bento tries 24 ways out of the space’s sandbox, in about a minute. A try in red that reads `got through` means the sandbox didn’t hold.

* [What Verify tries](/docs/how-it-works/sandbox/#verify-that-the-sandbox-holds) is on the sandbox page.
* A remote environment’s page has its own run, **Verify Sandbox Isolation…**.

## See what an agent got {#see-what-an-agent-got}

![Get Info on the agent claude in fix-1375-typo with Runs in open: Docker, 3 settings wider. Network, Docker and Image carry an amber dot, and the legend reads looser than Balanced.](/assets/docs/shots/how-it-works/sandbox/get-info-runs-in.webp)

**Runs in** lists what this agent's sandbox got, and an amber dot marks each row looser than its preset.

Press `Cmd+I` in an agent tab (Ctrl+Shift+I on Linux) to open **Get Info**, then **Runs in**. When the space changed after the agent started, the panel says what a new agent would get and offers **Restart**.

Every key is in the [space.yml reference](/docs/reference/space-yml/#sandbox.runs-in).
