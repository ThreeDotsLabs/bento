# Take an issue to a merged pull request

> Paste an issue link, let an agent fix it in its own worktree, and approve the commits, push, pull request, and merge as one list of steps.

Page: https://bento.threedots.tech/docs/start/issue-to-pull-request/

Paste an issue link, and an agent fixes the issue in its own worktree. You approve its commits, push, pull request, and merge as one list of steps, called a card.

![The Ship tab titled Merged into master. Six lines under it say what ran: three commits, the push, Opened #612 and Merged into master. The foot has Dismiss and Remove Worktree….](/assets/docs/shots/start/issue-to-pull-request/ship-merged.webp)

Once the pull request merges, the Ship tab updates to show every completed step.

## What you need {#what-you-need}

* Your repository open in Bento as a space: [Run your first agent](/docs/start/first-agent/).
* An open issue in that repository, on GitHub or GitLab.
* A sign-in to GitHub or GitLab. If you are already signed in with `gh` or `glab`, Bento uses that account.

## Start work from the link {#start-work-from-the-link}

![The sheet Start work on ThreeDotsLabs/watermill#611? with the rows Work in, Branch, Agent, First message, Pushes, Reads and Scripts. The first message is Fix this issue. Add the merge to your card: auto-merge when it's ready. The buttons are Cancel and Start claude on #611.](/assets/docs/shots/start/issue-to-pull-request/start-work.webp)

The sheet shows where the agent will work, which branch it will use, and its first message.

1. Copy the issue’s link in your browser.

2. Press `Shift Shift` and paste the link.

3. Press `Return` on the first result, **Start Work on** followed by your repository and issue number.

4. Click the **First message** row and type:

   PromptCopy

   ```
   Fix this issue. Add the merge to your card: auto-merge when it's ready.
   ```

5. Press `Cmd+Return` (Ctrl+Enter on Linux) to click **Start claude on #611** (using your issue number).

You should see

A new branch (such as `fix-611-…`) appears under your space in the Spaces list, with an agent working in it.

If you aren’t signed in yet, the **Issue** row starts with `unknown`. Click **Sign In to GitHub…** (or **Use a Token…** for GitLab) below it.

## Open the agent’s card {#open-the-agents-card}

![A card over the agent's terminal: claude wants to commit, push, open a pull request and merge. Its rows are Commit, Push, Open PR and Merge, the last one reading Auto-merge when it's ready. The foot has a line about a possible GitHub token in .env.test and the buttons Discard, Run 5 Steps and Review.](/assets/docs/shots/use-cases/review-and-ship/ship-bar.webp)

When the agent finishes, its proposed steps appear on a card above its terminal.

1. Answer the agent whenever its row turns red in the Agents list: [Answer when it needs you](/docs/start/first-agent/#answer-when-it-needs-you).
2. Click **Review** on the card above the agent’s terminal.

You should see

A tab titled `claude wants to ship` and your branch name opens on **Steps**: the commits, push, pull request, and merge, numbered in the order they will run.

If the agent says it’s done without showing a card, ask it to ship: see [Ask the agent to ship](/docs/use-cases/review-and-ship/#ask-the-agent-to-ship).

## Approve the steps {#approve-the-steps}

![The Steps view under the title claude wants to ship fix/retry-backoff-regressions: three commits, a push, Open PR into master and Auto-merge when it's ready as six numbered steps, with the second commit's message and its diff of retry.go open beside the list.](/assets/docs/shots/use-cases/review-and-ship/ship-steps.webp)

Clicking a step opens its details beside the list, such as a commit's message and diff.

1. Click each step to review its contents.
2. Press `Cmd+Return` (Ctrl+Enter on Linux) to approve.

You should see

Bento runs the steps in order. The tab title updates as the pull request progresses (for example, **Auto-merge on: #612 merges once 2 checks pass**) and finishes at **Merged into master**. If nothing blocks the merge, it merges right away.

If the repository doesn’t allow auto-merge, or the pull request is a draft, the merge step leaves the pull request open. Once the checks pass, click **Merge Pull Request** (**Merge** on GitLab) in the tab’s **Merge** view, review the commit message, and confirm with the button below it (such as **Confirm Squash and Merge**).

## Where to go next {#where-to-go-next}

* [Review and ship an agent’s change](/docs/use-cases/review-and-ship/)
* [Fix bugs across an organisation’s repositories](/docs/use-cases/fix-bugs-across-repositories/)
* [Work in Bento without the mouse](/docs/start/keyboard/)
