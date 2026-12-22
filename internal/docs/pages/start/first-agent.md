# Run your first agent in its own worktree

> Add a repository, give an agent one task in a worktree and a sandbox of its own, and answer it when it needs you. Three steps, a few minutes.

Page: https://bento.threedots.tech/docs/start/first-agent/

One sentence in Bento becomes a branch, a checkout of its own and an agent working there in a sandbox. Your own checkout stays as you left it.

![Bento's window: the Spaces and Agents lists on the left, an agent's terminal beside them, the agent's row marked as working.](/assets/docs/shots/start/first-agent/main-working.webp)

Where the three steps end: an agent at work in its own worktree.

## What you need {#what-you-need}

* Bento, open, with your agent signed in: [Install Bento](/docs/start/install/).
* A git repository on your machine, or a link to clone one.
* On Linux, Docker or Podman running. A Mac needs nothing else.

## Add your repository {#add-your-repository}

![The New Space sheet with a folder typed and Mac sandbox picked under How agents run here.](/assets/docs/shots/start/first-agent/new-space.webp)

In **New Space…** you type the folder and pick where its agents run.

1. Press **New Space…** on the start screen.
2. In **Folder**, type the repository’s path or paste a git link.
3. Under **How agents run here**, pick **Mac sandbox** macOS only, or **Docker** on Linux.
4. Press `Return`.

You should see

A balloon says **Added watermill**, with your repository’s name, and `Its agents run in the Mac sandbox.`

What each sandbox stops is on [The sandbox](/docs/how-it-works/sandbox/).

## Start an agent on a task {#start-an-agent-on-a-task}

![The sheet Claude Code in a new worktree with a task typed, the branch readme from origin/master under it, and the space, the sandbox and the agent at its foot.](/assets/docs/shots/start/first-agent/new-worktree-task.webp)

⌘N with the task typed, the branch Bento named for it and the button that starts the agent.

1. Press `Cmd+N` (Ctrl+7 on Linux).

2. Type a small task:

   PromptCopy

   ```
   Read the README and fix one thing in it that is out of date.
   ```

3. Press `Cmd+Return` (Ctrl+Enter on Linux).

You should see

A new tab shows the agent’s own screen with your task typed in. The new branch is under your space in the Spaces list.

With a Claude plan, the first start in a sandbox stops at **Sign in to Claude Code for sandboxes on this Mac** (**…on this computer** on Linux). Press **Sign In…** once: every sandbox on this Mac then uses that sign-in.

## Answer when it needs you {#answer-when-it-needs-you}

![Bento's window with one agent's row red in the Agents list and the pill Needs you in the status bar.](/assets/docs/shots/start/first-agent/main-blocked.webp)

An agent that waits for you is red in the Agents list and counted in **Needs you**.

The dot on the agent’s row in the Agents list (`Cmd+2`, Ctrl+2 on Linux) says what it is doing.

| Dot   | The agent                                                                               |
| ----- | --------------------------------------------------------------------------------------- |
| Amber | Works.                                                                                  |
| Red   | Waits for you: a permission, a question or changes to approve.                          |
| Green | Finished its turn. The dot is filled until you look at the agent, and an outline after. |

1. Click the red row, or the pill **Needs you** in the status bar.
2. Answer in the agent’s terminal: press a choice’s digit, or type and press `Return`.

You should see

The dot is amber again, and green when the turn ends.

## Where to go next {#where-to-go-next}

* [Review and ship an agent’s change](/docs/use-cases/review-and-ship/)
* [Work in Bento without the mouse](/docs/start/keyboard/)
* [Bring your setup from another editor or tmux](/docs/use-cases/bring-your-setup/)
* [The sandbox: what agents can and can’t reach](/docs/how-it-works/sandbox/)
