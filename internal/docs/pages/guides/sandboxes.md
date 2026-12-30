# Sandboxes and tools: choose where agents run and add what they lack

> Choose where a space's agents run, allow blocked addresses or install missing tools when a sandbox blocks them, forward ports, and verify sandbox isolation.

Page: https://bento.threedots.tech/docs/guides/sandboxes/

Each space runs its agents in one environment: no sandbox, the Mac sandbox (macOS only), Docker, or a Private VM (Beta). When a sandbox blocks something an agent needs, you can allow just that item.

## Pick where agents run {#pick-where-agents-run}

![The Sandbox page of watermill with Docker picked. Under it the line reads watermill's sandbox works. claude started in Docker and is signed in.](/assets/docs/shots/guides/sandboxes/sandbox-try.webp)

After a change of place, Bento starts the agent there once and says whether it works.

Bento adds a project with no sandbox: its agents run as they do in your terminal and ask before each edit and command. To put a space in a sandbox:

1. Press `Cmd+;` (Ctrl+Alt+Shift+S on Linux) and open the **Sandbox** page in Space Settings.
2. Select an environment at the top of the page.
3. Wait for the line that says the sandbox works. Bento starts the space’s agent there once, with no tab.
4. Restart any agent you want to move with `Cmd+R` (Ctrl+F5 on Linux).

If the start needs your sign-in, its step waits with **Sign In…**. If it fails, the step says why, with **Try Again** and **Go Back to No Sandbox**. **Try** under the places runs the same check at any time.

The Concierge does all of it on one card: ask it `Set up a sandbox for watermill.`

* Environments your machine can’t run are greyed out with an explanation. On Linux, the Mac sandbox isn’t listed.
* To pick a place before you add a project, press **More Options** in **New Space…**. It starts with the place set in **New spaces run in**, in Settings › Sandboxing.
* See [The sandbox](/docs/how-it-works/sandbox/#where-agents-can-run) for what each environment blocks and allows.

## Let agents edit and run without asking {#let-agents-edit-and-run-without-asking}

![The row Edits and commands at Ask, with Allow beside it and an amber struck-out shield on Allow. The line under it says that Allow lets every agent in watermill, now and later, work in its Docker sandbox without asking.](/assets/docs/shots/guides/sandboxes/edits-and-commands.webp)

**Edits and commands** is on the space's Sandbox page once the space has a sandbox.

In a sandbox, agents ask before each edit and command until you set **Edits and commands** to **Allow** in Space Settings › Sandbox. Then every agent in the space, now and later, works in its sandbox without asking, until you set the row back to **Ask**. Another kind of sandbox sets it back to **Ask**: Allow was given for the one the space had. It counts for no other, even when `.bento/space.local.yml` still says `allow`: the row says so, and you choose **Allow** again to give it.

* The sandbox still keeps agents away from your computer’s keys and `sudo`.
* While agents have your Docker’s socket, they ask even at **Allow**: through it they can reach any folder on your computer.
* The row is yours alone ([`sandbox.edits-and-commands`](/docs/reference/space-yml/#sandbox.edits-and-commands)): a team’s file can’t set it for you.
* Running agents change when they restart. An agent type of your own asks as its own settings say.

## Fix what the sandbox refused {#fix-what-the-sandbox-refused}

![The notice claude ran column: the command isn't in watermill's Docker image. Its rows are Ran, Comes in (the Debian package bsdextrautils) and Add puts, and its buttons Not Now and Add bsdextrautils to watermill.](/assets/docs/shots/guides/sandboxes/missing-command.webp)

The notice names the missing command and its package, with a button to add it.

When a sandbox blocks something, Bento shows a notice in the agent’s tab with a button to fix it.

| What the agent hit                                                           | Button on the notice                                              |
| ---------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| An address blocked by the space’s network settings                           | **Allow 192.168.1.50:8123 for This Space**                        |
| `localhost:5432`, which points inside the container rather than your machine | **Allow Port 5432 for watermill**                                 |
| A command missing from the image, such as `column`                           | **Add bsdextrautils to watermill** (the package that provides it) |
| The memory limit, such as 8 GB                                               | **Give 16 GB for watermill**                                      |

Each button updates the space and shows a notification with **Undo** for 10 seconds. If an agent needs a restart to pick up the change, Bento offers **Restart** (or **Restart After This Turn** if it is busy).

Bento also tells the agent what was blocked. The agent can propose the fix on its approval card as **Addresses let through**, **Tool**, **Packages**, or **Folder**, which [waits for your approval](/docs/guides/cards-and-approvals/).

## Add a tool or a package {#add-a-tool-or-a-package}

![The Tools section with task typed in Add a tool. The results are task from mise's registry, checked against the vendor's own SHA-256 file in each release, and taskwarrior from Debian 13 packages, signed by Debian, each with an Add button.](/assets/docs/shots/guides/sandboxes/tools-search.webp)

Searching for `task` finds matches in mise's registry and Debian 13 packages, showing how each package is verified.

1. Open Space Settings › Image and tools.
2. Type a tool or command name in **Add a tool**.
3. Click **Add** on a result.

Bento pins the tool’s version and file hashes. By default, the version only changes when you accept an update from Bento.

* **Suggested from watermill’s files**, on the same page, lists tools that your project’s scripts invoke but the space doesn’t have yet.
* Debian packages are disabled in the Mac sandbox and when using your own Dockerfile.

## Let an address through {#let-an-address-through}

![The Network row of Space Settings › Sandbox at HTTPS to listed addresses, with the row Let through under it: registry.npmjs.org and a Change… button.](/assets/docs/shots/guides/sandboxes/let-through.webp)

Under **Network**, **Let through** shows that this space allows `registry.npmjs.org`.

1. In Space Settings › Sandbox, find **Let through** under **Network**.
2. Click **Add…** (or **Change…** if entries already exist).
3. Enter the address and click **Allow**.

* From Docker and the Private VM, a port on your Mac is reached at `host.docker.internal:5432`, and code inside the sandbox must use that hostname.
* With **HTTPS to listed addresses**, list each exact hostname; wildcard entries like `*.` aren’t allowed.
* See [How far the network reaches](/docs/how-it-works/sandbox/#how-far-the-network-reaches) for all **Network** levels and options.

## Mount another folder {#mount-another-folder}

![The row Setup, services and folders unfolded, with \~/data under Folders, /data inside and Read only beside it. At its foot: Not allowed yet: folder \~/data, and the button Allow on This Mac….](/assets/docs/shots/guides/sandboxes/extra-folder.webp)

Added folders wait at the bottom of the list until you allow them on this Mac.

1. In Space Settings › Sandbox, press **Change…** on **Setup, services and folders**.
2. Press **Add a Folder…** and type its path, such as `~/data`. A path inside (Docker and the Private VM only) is optional: empty, the folder has the same path there.
3. Leave **Read only**, or pick **Read and write**, press **Allow on This Mac…** and confirm.

**Edit as Text** shows the folders one a line, such as `~/data /data ro`.

## Forward a port to your computer {#forward-a-port-to-your-computer}

![The Ports panel of claude's sandbox. node on port 3000 is forwarded to localhost:3000, with Copy Address and Stop Forwarding, and postgres on port 5432 has a Forward button.](/assets/docs/shots/guides/sandboxes/ports.webp)

**Ports** lists services listening inside the sandbox and their local addresses once forwarded.

1. Click **Ports** at the right end of the bar above the agent’s terminal.
2. Click **Forward** on the port’s row, then press `Return`.

Opening the panel doesn’t forward anything on its own. Forwarded ports bind to localhost, so only programs on your computer can reach them.

* **Always Forward in watermill**, in the dropdown beside **Forward**, forwards that port for every agent in the space.
* When an agent requests a port, you can choose **Forward Until You Close This Tab** or **Always Forward 3000 in watermill**.
* In the Mac sandbox, servers already listen directly on your Mac, so **Ports** has nothing to forward.

## Verify a space’s sandbox {#verify-a-spaces-sandbox}

![The Sandboxes tab after Verify on the space payments: Held, with 19 held, 1 allowed and 4 not tried, and every check listed under This Mac's files, Git, Network and Other programs.](/assets/docs/shots/how-it-works/sandbox/verify-listed-addresses.webp)

After running **Verify**, the space lists every check and its result, marking the allowed port as `allowed`.

1. Press `Opt+Cmd+S` (Ctrl+Alt+S on Linux) to open the **Sandboxes** tab.
2. Click **Verify** on the space’s row.

Bento tests 24 ways out of the space’s sandbox in about a minute. Any check in red marked `failed` means the sandbox didn’t block it.

* See [Verify that the sandbox holds](/docs/how-it-works/sandbox/#verify-that-the-sandbox-holds) for what Verify tests.
* Remote environment pages have their own button, **Verify Sandbox Isolation…**.

## See what an agent got {#see-what-an-agent-got}

![Get Info on an agent with Runs in open: Docker, 3 settings wider. Network, Docker and Image carry an amber struck-out shield.](/assets/docs/shots/how-it-works/sandbox/get-info-runs-in.webp)

**Runs in** shows this agent's active sandbox settings, with an amber shield on each row looser than the preset.

Press `Cmd+I` in an agent tab (Ctrl+Shift+I on Linux) to open **Get Info**, then expand **Runs in**. If the space settings changed after the agent started, **Needs you** at the panel’s top shows what a new agent would get, with **Restart**.

Every key is documented in the [space.yml reference](/docs/reference/space-yml/#sandbox.runs-in).
