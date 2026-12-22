# Clean up finished worktrees

> Merged worktrees pile up in the Spaces list. Remove one with a key or every merged one with a sentence, and Bento asks before work is lost.

Page: https://bento.threedots.tech/docs/use-cases/clean-up-worktrees/

Bento dims a worktree once its branch is merged. Remove one with a key or all of them with one sentence. Bento asks before work is lost.

## Find finished worktrees {#find-finished-worktrees}

![The Spaces list with bump-deps-052026 (#598) and fix/gochannel-block-publish-deadlock (#601) dim, and a ± on the row try-otel-tracing. The card of bump-deps-052026 reads Merged via #598 and offers Remove Worktree.](/assets/docs/shots/use-cases/clean-up-worktrees/spaces-merged.webp)

Bento dims the two merged worktrees in Spaces, and the card of one names the pull request that merged it.

A worktree is finished when its row in Spaces has:

* a dim name with the merged icon, the default of **Merged worktrees** in Settings › Worktrees
* no **±** at its end, so nothing is uncommitted
* an empty dot, so no agent runs there

## Remove one worktree {#remove-one-worktree}

![The question Remove try-otel-tracing on This Mac? lists the worktree's folder and its uncommitted files, with the line 12 uncommitted files · kept 7 days in bento's trash. The branch's tick is off, and the buttons are Cancel and Remove try-otel-tracing on This Mac.](/assets/docs/shots/use-cases/clean-up-worktrees/removal-question.webp)

Before a removal that would take uncommitted files, Bento lists them and says how long it keeps them.

In Spaces (`Cmd+1`, Ctrl+1 on Linux), move to the worktree’s row and press `Delete` (Delete on Linux). When nothing would be lost, Bento removes the worktree at once and keeps its branch.

**Undo** on the balloon brings the worktree back for 10 seconds. After that, Settings › Worktrees › Removed restores it for 7 days.

| In the worktree                                        | What Bento does                                                               |
| ------------------------------------------------------ | ----------------------------------------------------------------------------- |
| Uncommitted files                                      | Asks first, lists them and says how long it keeps them.                       |
| Commits not in the default branch                      | Asks first. They stay on the branch.                                          |
| An ignored file only this worktree has, such as `.env` | Asks first.                                                                   |
| An agent                                               | Closes its tab, even mid-turn. **Undo** brings it back with its conversation. |
| The main checkout                                      | Never removes it.                                                             |

## Remove every merged worktree {#remove-every-merged-worktree}

![The dialog Remove 3 Merged Worktrees: two watermill worktrees ticked, each no tabs · merged, and one in wild-workouts unticked with a red name and 2 uncommitted files. The button reads Remove 2 Worktrees.](/assets/docs/shots/use-cases/clean-up-worktrees/remove-merged.webp)

One dialog lists the merged worktrees of every space, and the one with uncommitted files starts unticked.

1. Press `Shift Shift` then type delete merged worktrees.
2. Press `Return` on the first row, **Remove 3 Merged Worktrees**. With only one, Return removes it.
3. Untick the rows to keep, then press **Remove 2 Worktrees**.

The sentence covers every space. It finds nothing when **Merged worktrees** is set to **Leave as they are**.

## Ask the Concierge {#ask-the-concierge}

![A card titled The Concierge wants to remove 3 worktrees, with a ticked row for each. Two rows say no agent runs there, and the row for fix/gochannel-block-publish-deadlock says its tab closes and claude stops. The buttons are Discard and Remove 3 Worktrees.](/assets/docs/shots/use-cases/clean-up-worktrees/concierge-removes.webp)

The Concierge's card has a row for each worktree, and each row says what goes with it.

The Concierge (`Opt+Cmd+C`, Ctrl+Alt+C on Linux) can also read each agent’s last message for work left open.

Prompt · the ConciergeCopy

```
Audit the worktrees in every space: which are merged, have nothing uncommitted, and whose agent says it's done? Read each agent's last message. Give me a short list, then put the removals on one card; keep the branches.
```

Every removal comes on one card. Untick the rows to keep, then press **Remove 3 Worktrees**.
