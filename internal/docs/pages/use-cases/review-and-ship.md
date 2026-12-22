# Review and ship an agent's change

> Read an agent's finished work as a list of steps, send notes back or approve, and Bento commits, pushes and opens the pull request.

Page: https://bento.threedots.tech/docs/use-cases/review-and-ship/

The agent proposes its commits, the push, the pull request and the merge as one list. You read it, then approve it with one key.

![The Ship tab's Steps view: three commits, a push, a pull request and a merge as six numbered steps, with the second commit's diff open beside them.](/assets/docs/shots/use-cases/review-and-ship/ship-steps.webp)

**Steps** lists the commits, the push, the pull request and the merge in the order they run.

## Ask the agent to ship {#ask-the-agent-to-ship}

When the agent says it is done, pick **Ask claude to Ship…** in the worktree’s menu. The Ship tab opens with the request written out: change it if you want, then press **Send to claude**.

![A card over the agent's terminal: claude wants to commit, push, open a pull request and merge, with a row for each step and the buttons Discard, Run 5 Steps and Review.](/assets/docs/shots/use-cases/review-and-ship/ship-bar.webp)

The proposal waits on a card over the agent's terminal.

## Review and approve {#review-and-approve}

![The Ship tab titled #612 is open. Its lines say what ran: three commits, the push and Opened #612. The foot reads Stays here until #612 merges or closes.](/assets/docs/shots/use-cases/review-and-ship/ship-open.webp)

After you approve, the same tab shows each step that ran and follows the pull request until it merges.

1. Press **Review** on the card.
2. Read the files. `Shift+Cmd+R` (Ctrl+Shift+R on Linux) marks one reviewed and goes to the next.
3. To have something changed, press `Shift+Cmd+M` (Ctrl+Shift+M) on a line, write a note and send it. The agent proposes again.
4. Press `Cmd+Return` (Ctrl+Enter) to approve. The button names what runs, or counts the steps: **Run 5 Steps**.

Bento pushes with your own git and opens the pull request with your sign-in to GitHub or GitLab. The tab’s title then follows the pull request, from **#612 is open** to **Merged into master**.

## When Approve waits {#when-approve-waits}

![The commit step reads Looks like a GitHub token: .env.test:3, with the buttons Untick This File and Not a Secret.](/assets/docs/shots/use-cases/review-and-ship/ship-secret.webp)

A possible secret in a file of the commit waits for one of the two buttons on its row.

A line that looks like a key holds Approve until you pick **Untick This File** or **Not a Secret**.

Files the agent changed after its proposal don’t hold it: the card names them, and **Take Newer** takes them as they are now.

To ship changes you made yourself, press `Shift Shift` then type ship: Bento drafts the same steps.
