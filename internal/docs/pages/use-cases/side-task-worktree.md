# Start a side task in its own worktree

> A second task turns up mid-work. Type it in one sentence, or tell the agent to hand it over, and another agent starts on it in a worktree of its own.

Page: https://bento.threedots.tech/docs/use-cases/side-task-worktree/

A second task turns up while an agent works on the first. One sentence starts another agent on it, on its own branch, and you stay where you are.

## Start with one sentence {#start-with-one-sentence}

![The new worktree sheet over an agent's tab in watermill: the task add jitter to the retry backoff, and under it the branch retry-jitter from origin/master.](/assets/docs/shots/use-cases/side-task-worktree/new-worktree-sheet.webp)

⌘N over an agent's tab starts a second agent from one sentence, on a branch Bento names from it, while you stay in your tab.

Press `Cmd+N` (Ctrl+7 on Linux) from anywhere, type the task and press `Return`.

Prompt · the ⌘N fieldCopy

```
add jitter to the retry backoff
```

Bento names the branch from your words. `Cmd+Return` (Ctrl+Enter) starts the agent and takes you to its tab.

## Let an agent hand it over {#let-an-agent-hand-it-over}

![The sheet claude wants to start Claude Code in a new worktree from Fix the retry backoff regressions in watermill, with the branch retry-jitter and the button Start in Background.](/assets/docs/shots/use-cases/side-task-worktree/proposal.webp)

An agent's side task opens as the ⌘N sheet, with its prompt and branch for you to change before you start it.

When the task comes up inside an agent’s conversation, tell that agent. It knows the context and writes the new agent’s first prompt.

Prompt · an agent's tabCopy

```
This is broken too: start a separate worktree with an agent to fix it. Give it all the context, but let it find the solution.
```

The proposal opens as the same sheet, filled in. Change the prompt or the branch, then press `Return`.

## What to watch for {#what-to-watch-for}

* The new worktree starts from origin’s default branch. Pick your own branch under **from**, or put what the task needs in the prompt.
* Agents write long first prompts. Cut the prompt on the sheet.
