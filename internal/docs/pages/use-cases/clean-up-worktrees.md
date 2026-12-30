# Clean up finished worktrees

> Clean up merged worktrees in the Spaces list one at a time or all at once, while Bento prompts before removing any uncommitted work.

Page: https://bento.threedots.tech/docs/use-cases/clean-up-worktrees/

Bento dims a worktree once its branch is merged. You can remove a single worktree with one shortcut or clean up all merged worktrees at once, and Bento always asks before removing uncommitted work.

## Find finished worktrees {#find-finished-worktrees}

![The Spaces list with bump-deps-052026 (#598) and fix/gochannel-block-publish-deadlock (#601) dim, and a ± on the row try-otel-tracing. The card of bump-deps-052026 reads Merged via #598 and offers Remove Worktree.](/assets/docs/shots/use-cases/clean-up-worktrees/spaces-merged.webp)

Bento dims merged worktrees in Spaces, and hovering shows the pull request that merged them.

A worktree is ready to remove when its row in Spaces shows:

* a dimmed name with the merged icon (the default for **Merged worktrees** in Settings › Worktrees)
* no **±** indicator at the end (no uncommitted changes)
* an empty dot (no agent currently running)

## Remove one worktree {#remove-one-worktree}

![The question Remove try-otel-tracing on This Mac? says the worktree waits 7 days in Removed Worktrees and lists its 12 uncommitted files. The tick Delete the branch try-otel-tracing too is off, and the buttons are Details, Cancel and Remove try-otel-tracing.](/assets/docs/shots/use-cases/clean-up-worktrees/removal-question.webp)

If a worktree has uncommitted files, Bento lists them and shows how long they're kept in trash before removing it.

In Spaces (`Cmd+1`, Ctrl+1 on Linux), select the worktree and press `Delete` (Delete on Linux). If nothing would be lost, Bento removes the worktree immediately and keeps its git branch.

An **Undo** notification stays available for 10 seconds to restore the worktree. After that, you can still restore it for 7 days from Settings › Worktrees › Removed.

| Condition                                                | What Bento does                                                                  |
| -------------------------------------------------------- | -------------------------------------------------------------------------------- |
| Uncommitted files                                        | Asks first, lists the files, and shows how long they’re kept in trash.           |
| Commits not in the default branch                        | Asks first; the commits remain on the branch.                                    |
| An ignored file unique to this worktree (such as `.env`) | Asks first.                                                                      |
| A running agent                                          | Closes its tab, even mid-turn. **Undo** restores it along with its conversation. |
| The main checkout                                        | Never removes it.                                                                |

## Remove every merged worktree {#remove-every-merged-worktree}

![The dialog Remove 3 merged worktrees? is a table of three ticked worktrees with their agents, uncommitted files and merge state. trainer-calendar-export has 2 files in red. The button reads Remove 3 Worktrees.](/assets/docs/shots/use-cases/clean-up-worktrees/remove-merged.webp)

One dialog lists merged worktrees across all spaces, with uncommitted files in red.

1. Press `Shift Shift` then type delete merged worktrees.
2. Press `Return` on the first result, **Remove 3 Merged Worktrees** (if there is only one, Return removes it directly).
3. Uncheck any worktrees you want to keep, then click **Remove 3 Worktrees**. The button counts the checked ones.

Bento asks again about each checked worktree that has uncommitted files.

This searches across every space. It won’t find anything if **Merged worktrees** is set to **Leave as they are**.

## Ask the Concierge {#ask-the-concierge}

![A card titled The Concierge wants to remove 3 worktrees, with a ticked row for each. Two rows say no agent runs there, and the row for fix/gochannel-block-publish-deadlock says its tab closes and claude stops. The buttons are Discard and Remove 3 Worktrees.](/assets/docs/shots/use-cases/clean-up-worktrees/concierge-removes.webp)

The Concierge lists each worktree on one card and notes whether an agent tab will be closed.

The Concierge (`Opt+Cmd+C`, Ctrl+Alt+C on Linux) can also check each agent’s last message to make sure no work was left unfinished:

Prompt · the ConciergeCopy

```
Audit the worktrees in every space: which are merged, have nothing uncommitted, and whose agent says it's done? Read each agent's last message. Give me a short list, then put the removals on one card; keep the branches.
```

All proposed removals appear on a single card. Uncheck any rows you want to keep, then click **Remove 3 Worktrees**.
