# Run your first agent in its own worktree

> Add your project, give an agent one task on a branch of its own, and approve the pull request it leads to. Four steps, nothing to set up first.

Page: https://bento.threedots.tech/docs/start/first-agent/

Give Bento a short task description and it creates a branch, sets up a separate checkout, and starts an agent there. Your main checkout stays untouched.

![Bento's window: the Spaces and Agents lists on the left, an agent's terminal beside them, the agent's row marked as working.](/assets/docs/shots/start/first-agent/main-working.webp)

An agent at work in its own worktree, with its row in the Agents list.

## What you need {#what-you-need}

* Bento open with your agent signed in: [Install Bento](/docs/start/install/).
* A git repository on your machine, or a URL to clone one.
* For the pull request, a sign-in to GitHub or GitLab. Bento uses the one `gh` or `glab` has.

## Add your repository {#add-your-repository}

![The screen Which project? with the folders watermill, wild-workouts and three-dots-site, watermill picked, its path in the Folder field over them and the button Create watermill.](/assets/docs/shots/start/first-agent/project-screen.webp)

**Which project?** lists the folders where Claude Code, Codex or OpenCode already ran.

1. On Bento’s first window, press **Start in My Project**.
2. Under **Which project?**, pick your repository. If it isn’t listed, press **Choose…** (`Cmd+O`, Ctrl+O on Linux), type its path or paste a git link. The line under the field says what the folder is.
3. Press `Return` for **Create**, which also names the folder. For a path that isn’t there yet the button says **Make Folder and Create**, and no agent starts in the new, empty folder.

You should see

Your repository is in the Spaces list, as a space, and the Concierge says it is ready for its first task. **New Worktree…** there opens the window **Claude Code in a new worktree**, and so does `Cmd+N` (Ctrl+7 on Linux). With another agent it carries that agent’s name. In a folder with no git the button is **New Task…**. There, and in a repository with no commits yet, the first task works in the folder itself.

The agent runs on your computer as it does in your terminal, and asks before it edits a file or runs a command. You can [put it in a sandbox](/docs/guides/sandboxes/) later.

From a terminal, `bento .` adds the folder you are in. If your shell doesn’t find `bento` on a Mac, pick **Install the bento Command…** in the bento menu. On a Mac, a folder dropped from Finder on Bento’s window is added the same way; dropped on a worktree’s files, it is copied there.

## Start an agent on a task {#start-an-agent-on-a-task}

![The window Claude Code in a new worktree over the space watermill: a bar that says the agent works in a new worktree on its own branch and that nothing is pushed until you approve it, an empty field, and under it Fix a small bug, Add a missing test and Explain this project.](/assets/docs/shots/start/first-agent/first-task.webp)

Under the empty field are three first tasks. A click puts one in the field, where you can change it.

1. Type a small task, or click one of the three under the field:

   PromptCopy

   ```
   Read the README and fix one thing in it that is out of date.
   ```

2. Press `Return` (Enter on Linux) for **Start claude**. The button has your agent’s name.

You should see

A new tab opens with the agent running your task. The new branch appears under your space in the Spaces list.

For the next task, `Cmd+N` (Ctrl+7 on Linux) opens this window from anywhere.

## Answer when it needs you {#answer-when-it-needs-you}

![Bento's window with one agent's row red in the Agents list and the pill Needs you in the status bar.](/assets/docs/shots/start/first-agent/main-blocked.webp)

An agent waiting for you is highlighted in red in the Agents list and counted in **Needs you**.

The colored dot next to each agent in the Agents list (`Cmd+2`, Ctrl+2 on Linux) shows its status.

| Dot   | Status                                                                                                         |
| ----- | -------------------------------------------------------------------------------------------------------------- |
| Amber | Working.                                                                                                       |
| Red   | Waiting for you (a permission prompt, a question, or changes to approve), or stopped before it took your task. |
| Green | Finished its turn. The dot stays solid until you view the agent, then turns into an outline.                   |

1. Click the red row, or the **Needs you** pill in the status bar.
2. Respond in the agent’s terminal: press a number key to pick an option, or type a reply and press `Return`.

You should see

The dot turns amber while the agent works, then green when it finishes.

## Open the pull request {#open-the-pull-request}

![A bar over the agent's terminal: claude changed 1 file in readme, with the buttons Show Changes and Ask claude for a Pull Request, and under it a line with the message the button sends.](/assets/docs/shots/start/first-agent/turn-bar.webp)

When the turn ends with changes, a bar over the terminal says how many files changed.

1. Press **Show Changes** on the bar and read the diff.
2. Press **Ask claude for a Pull Request**. The agent writes the commit and the pull request.
3. Press **Review** on the list of steps it proposes, called a card.
4. Press `Cmd+Return` (Ctrl+Enter on Linux) to approve.

You should see

Bento commits, pushes and opens the pull request. The tab’s title then names it, such as **#612 is open**.

Nothing leaves your computer before you approve. Without a sign-in, the pull request’s row says `needs a GitHub sign-in`, and **Sign In to GitHub…** is under the card. **Ship…** on the bar drafts the same card without the agent.

## Where to go next {#where-to-go-next}

* [Review and ship an agent’s change](/docs/use-cases/review-and-ship/)
* [Work in Bento without the mouse](/docs/start/keyboard/)
* [Sandboxes and tools](/docs/guides/sandboxes/)
* [Bring your setup from another editor or tmux](/docs/use-cases/bring-your-setup/)
