# Clean up finished worktrees in every repo

> After a busy week, the Spaces list can fill up with dozens of worktrees whose pull requests merged days ago. One prompt finds them across every space and puts their removal on a single card.

Page: https://bento.threedots.tech/docs/use-cases/clean-up-worktrees/

* Who does it

  The Concierge, or any agent tab set to Read and ask

* What you approve

  One card with a row per worktree

* Undo

  10 seconds per removal, then Restore

## The problem {#the-problem}

Each task you start gets its own worktree, and nothing removes it when the work is done. Bento dims a worktree whose branch is merged, but across three repositories it is still a long list to read row by row.

Nineteen worktrees in three spaces. The dimmed rows are merged, but some may still have uncommitted changes. An illustration: the published page shows a screenshot of the app.

## The prompt {#the-prompt}

Open the Concierge (`⌥⌘COption Command C`), or use any agent tab whose access is Read and ask, and paste this:

Prompt · the Concierge, or an agent tab set to Read and askCopy

```
Audit the worktrees in every space. Find the ones whose work is finished: the pull request is merged or closed, nothing is uncommitted, and no agent is working in them. Put the removal of those on one card. List the ones you're unsure about, with the reason.
```

## What the agent does {#what-the-agent-does}

Everything up to the last step is read-only and runs immediately. You can follow the calls in the agent’s terminal.

1. `list_spaces`

   Finds the three spaces open in Bento.

2. `list_worktrees`

   Lists each space's worktrees with their branch, how far they are behind main and whether the branch is merged.

3. `list_pull_requests`

   Matches each branch to its pull request and reads whether it is merged, closed or open.

4. `get_changes`

   Checks each candidate for uncommitted files. `try-otel-tracing` has 12 and stays.

5. `list_agents`

   Skips the worktrees where an agent is still working.

6. `remove_worktrees`

   Proposes the removals on an approval card. Removing a worktree always requires approval, regardless of the agent's access level.

The card lists every worktree it would remove. Uncheck a row to keep it. An illustration, drawn from the card's description.

## What keeps it safe {#what-keeps-it-safe}

* A worktree with uncommitted files or unmerged commits is never removed silently. Bento asks again and lists what would be lost.
* Each removal can be undone for 10 seconds. The checkout is kept in `bento-trash`, and after that, **Restore** recreates the worktree from its branch.
* Branches stay unless you ask for them to be deleted too.

## Without an agent {#without-an-agent}

Press `⇧⇧Shift twice` then type delete merged worktrees. The action appears once you finish typing, and Bento asks before removing anything. It only checks merged branches, so it won’t find worktrees whose pull requests were closed without merging.

## Keep it from piling up {#keep-it-from-piling-up}

Ask the agent that does the work to remove its own worktree once its pull request merges. It proposes `remove_worktrees` to run after the merge, on the same card, so cleanup doesn’t need a second prompt.
