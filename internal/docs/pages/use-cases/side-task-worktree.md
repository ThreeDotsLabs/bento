# Start a side task in its own worktree

> When a second task comes up mid-work, describe it in one line or ask your current agent to hand it off so another agent starts on it in its own worktree.

Page: https://bento.threedots.tech/docs/use-cases/side-task-worktree/

When a second task comes up while an agent is working on the first, you can start another agent on its own branch without leaving your current tab.

## Start with one sentence {#start-with-one-sentence}

![The new worktree sheet over an agent's tab in watermill: the task add jitter to the retry backoff, and under it the branch retry-jitter from origin/master.](/assets/docs/shots/use-cases/side-task-worktree/new-worktree-sheet.webp)

Pressing ⌘N from an agent tab starts a second agent on a new branch without leaving your current tab.

Press `Cmd+N` (Ctrl+7 on Linux) from anywhere, type the task, and press `Return`.

Prompt · the ⌘N fieldCopy

```
add jitter to the retry backoff
```

Bento generates the branch name from your prompt. Press `Cmd+Return` (Ctrl+Enter) instead to start the agent and switch directly to its tab.

## Let an agent hand it over {#let-an-agent-hand-it-over}

![The sheet claude wants to start Claude Code in a new worktree from Fix the retry backoff regressions in watermill, with the branch retry-jitter and the button Start in Background.](/assets/docs/shots/use-cases/side-task-worktree/proposal.webp)

An agent's side-task proposal opens in the same ⌘N sheet so you can edit the prompt or branch before starting it.

If the side task comes up inside an agent’s conversation, ask that agent to spin it off. It already has the context and will write the new agent’s initial prompt.

Prompt · an agent's tabCopy

```
This is broken too: start a separate worktree with an agent to fix it. Give it all the context, but let it find the solution.
```

The proposal opens in the same sheet, pre-filled. Edit the prompt or branch name if needed, then press `Return`.

## What to watch for {#what-to-watch-for}

* The new worktree branches off origin’s default branch. Choose a different base branch under **from**, or include any needed context in the prompt.
* Agents tend to write long initial prompts; trim the prompt in the sheet if you want something tighter.
