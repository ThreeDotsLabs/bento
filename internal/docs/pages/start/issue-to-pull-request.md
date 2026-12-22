# Take an issue to a merged pull request

> An issue waits in your repository. Paste its link, let an agent fix it, and approve the commits, the push, the pull request and the merge as one list of steps.

Page: https://bento.threedots.tech/docs/start/issue-to-pull-request/

Paste an issue’s link, and an agent fixes the issue in its own worktree. You approve its commits, the push, the pull request and the merge as one list of steps, called a card.

![The Ship tab titled Merged into master. Six lines under it say what ran: three commits, the push, Opened #612 and Merged into master. The foot has Dismiss and Remove Worktree….](/assets/docs/shots/start/issue-to-pull-request/ship-merged.webp)

After the last stage, the tab that followed the pull request says it is merged.

## What you need {#what-you-need}

* Your repository open in Bento as a space: [Run your first agent](/docs/start/first-agent/).
* An open issue in that repository, on GitHub or GitLab.
* A sign-in to GitHub or GitLab. Bento uses the sign-in of `gh` or `glab` when there is one.

## Start work from the link {#start-work-from-the-link}

![The sheet Start work on ThreeDotsLabs/watermill#611? with the rows Work in, Branch, Agent, First message, Pushes, Reads and Scripts. The first message is Fix this issue. Add the merge to your card: auto-merge when it's ready. The buttons are Cancel and Start claude on #611.](/assets/docs/shots/start/issue-to-pull-request/start-work.webp)

The sheet says where the agent works, on which branch and what it reads first.

1. Copy the issue’s link in your browser.

2. Press `Shift Shift` and paste the link.

3. Press `Return` on the first row, **Start Work on** with your repository and the issue’s number.

4. Click the **First message** row and type:

   PromptCopy

   ```
   Fix this issue. Add the merge to your card: auto-merge when it's ready.
   ```

5. Press `Cmd+Return` (Ctrl+Enter on Linux) for **Start claude on #611**, with your issue’s number.

You should see

A new branch, `fix-611-…` with your issue’s number, is under your space in the Spaces list, and an agent works in it.

Without a sign-in, the sheet’s **Issue** row starts with `unknown`: press **Sign In to GitHub…** under it, or **Use a Token…** for GitLab.

## Open the agent’s card {#open-the-agents-card}

![A card over the agent's terminal: claude wants to commit, push, open a pull request and merge. Its rows are Commit, Push, Open PR and Merge, the last one reading Auto-merge when it's ready. The foot has a line about a possible GitHub token in .env.test and the buttons Discard, Run 5 Steps and Review.](/assets/docs/shots/use-cases/review-and-ship/ship-bar.webp)

When the agent is done, its steps wait on a card over its terminal.

1. Answer the agent whenever its row turns red in the Agents list: [Answer when it needs you](/docs/start/first-agent/#answer-when-it-needs-you).
2. Press **Review** on the card over the agent’s terminal.

You should see

A tab titled `claude wants to ship` and your branch opens on **Steps**: the commits, the push, the pull request and the merge, numbered in the order they run.

An agent that says it is done and shows no card needs one more request: [Ask the agent to ship](/docs/use-cases/review-and-ship/#ask-the-agent-to-ship).

## Approve the steps {#approve-the-steps}

![The Steps view under the title claude wants to ship fix/retry-backoff-regressions: three commits, a push, Open PR into master and Auto-merge when it's ready as six numbered steps, with the second commit's message and its diff of retry.go open beside the list.](/assets/docs/shots/use-cases/review-and-ship/ship-steps.webp)

A step you click opens beside the list, as the second commit does here with its message and diff.

1. Click each step and read what it carries.
2. Press `Cmd+Return` (Ctrl+Enter on Linux) to approve.

You should see

Bento runs the steps one after another. The tab’s title then follows the pull request, for example **Auto-merge on: #612 merges once 2 checks pass**, and ends at **Merged into master**. If nothing holds the merge, it merges right away.

Where the repository doesn’t allow auto-merge, or the pull request is a draft, the merge step leaves it open. Once the checks pass, press **Merge Pull Request** (**Merge** on GitLab) in the tab’s **Merge** view, read the commit text, and confirm with the button under it, such as **Confirm Squash and Merge**.

## Where to go next {#where-to-go-next}

* [Review and ship an agent’s change](/docs/use-cases/review-and-ship/)
* [Fix bugs across an organisation’s repositories](/docs/use-cases/fix-bugs-across-repositories/)
* [Work in Bento without the mouse](/docs/start/keyboard/)
