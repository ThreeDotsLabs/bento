# Cards and approvals: what runs, and how long a yes lasts

> How approval cards work: where they appear, how to edit or skip steps before approving, how long permissions last, and how to revoke a grant.

Page: https://bento.threedots.tech/docs/guides/cards-and-approvals/

When an agent wants to push code, create a worktree, or change a setting, it puts the actions on a list and waits for you. That list is a card: nothing on it runs until you approve it.

![An agent's tab with a card under its terminal's lines: claude wants to post a comment on GitHub and remove a worktree, with a row for each and the buttons Discard and Reply and Remove Worktree.](/assets/docs/shots/guides/concierge/agent-card.webp)

An agent's card appears above its terminal and waits for you to approve it.

* Cards appear above the agent’s terminal and in the Overview. Concierge cards also appear in the Concierge window.
* **Needs you** in the status bar counts agents that are waiting, finished, or interrupted.

## Approve a card {#approve-a-card}

![The Concierge's card for three worktrees: the row retry-jitter open with its Branch and Base fields, the row router-close-timeout unticked, and the buttons Discard and Create 3 Worktrees.](/assets/docs/shots/guides/concierge/concierge-card-edit.webp)

You can expand a row to edit its fields, or uncheck a row to skip it.

1. Read the title (which says who wants to do what) and the list of rows.
2. When there are multiple rows, uncheck any row you want to skip, or click a row to edit its fields.
3. Press `Cmd+Return` (Ctrl+Alt+Enter on Linux).

* The primary button describes what it will run (**Reply and Remove Worktree**) or counts the rows (**Approve 6 Changes**).
* Bento runs the checked rows from top to bottom and stops if one fails. The failed row shows **Retry From Here**, and earlier steps stay completed.
* **Discard** cancels the card without running anything. An **Undo** option stays available for 10 seconds unless the agent has already moved on.
* A card with commits, a push, and a pull request uses **Review** as its primary button: see [Review and ship an agent’s change](/docs/use-cases/review-and-ship/).

## Notes and withdrawn cards {#notes-and-withdrawn-cards}

![A card from claude that wants to remove a worktree and post a comment on GitHub. Under its two rows is the note Keep try-otel-tracing, I still need it. The buttons are Discard and Send 1 Note to claude, whose arrow is open on Approve As It Is.](/assets/docs/shots/guides/cards-and-approvals/card-with-note.webp)

When you add a note to a card, the primary button sends the note back to the agent.

To ask for changes to a proposal, choose **Revise…** from the card’s **⋯** menu and write a note. The primary button changes to **Send 1 Note to claude**; click it and the agent will revise its proposal.

* **Approve As It Is**, in the dropdown beside the primary button, approves the card without sending the note.
* An agent can also cancel its own card. It then shows **Withdrawn** along with the agent’s reason, and nothing on it runs.

## Answers that outlast the card {#answers-that-outlast-the-card}

![A card from claude that wants to push and open a pull request. The arrow beside Push and Open PR is open on two answers, each with its line: Approve, and Allow Until You Close This Tab, and with an amber struck-out shield Approve, and Always Allow in watermill.](/assets/docs/shots/guides/cards-and-approvals/card-answers.webp)

Each option in the dropdown states how long it lasts in its label and who it applies to underneath.

The primary button approves only the current card. The dropdown arrow beside the action button (next to **Review** on a ship card) lets you allow the same kind of action to run without asking next time. Cards where every row always requires approval don’t have this arrow.

| Option                                          | Who can skip approval                                                         | Until                                                        |
| ----------------------------------------------- | ----------------------------------------------------------------------------- | ------------------------------------------------------------ |
| **Approve, and Allow Until You Close This Tab** | This agent.                                                                   | You close its tab.                                           |
| **Approve, and Always Allow in watermill**      | Every agent in `watermill`, now and later.                                    | You change it in Settings › watermill › MCP and permissions. |
| **Approve, and Allow Until You Quit bento**     | [The Concierge](/docs/guides/concierge/#what-waits-for-you), on its own card. | You quit Bento.                                              |

* Actions that always require approval are excluded, and the option notes this explicitly (for example, “Force Push still asks”).
* Any permission wider than a single agent’s tab shows an amber struck-out shield on the card and wherever the grant is listed later.
* MCP server tools and GitHub reads prompt separately, with choices from **Allow Once** to **Always Allow Everywhere**.

## What a space allows {#what-a-space-allows}

![The page bento in a space's MCP and permissions: the row In bento: worktrees, agents, tabs with its control at Ask, the rows create_worktrees, open_tabs and send_prompts at Ask too, and the group Always asks.](/assets/docs/shots/guides/cards-and-approvals/space-changes.webp)

The **bento** page controls whether agents in `watermill` need approval to manage worktrees, agents, and tabs.

Each space controls which actions require a card in Settings › watermill › MCP and permissions. The **bento** page covers worktrees, agents, and tabs; **github** covers pushes, pull requests, comments, and merges per repository.

| Level             | Behavior                                                              |
| ----------------- | --------------------------------------------------------------------- |
| **Off**           | Blocked, and agents are told not to propose it.                       |
| **Ask** (default) | Added to the agent’s approval card.                                   |
| **Allow**         | Runs without asking for every agent in the space until you change it. |

* These always ask regardless of the setting: force pushes, pushes to the base branch, removing a worktree or agent, acting in another space, changing permissions, loosening a setting, or running a command on your Mac.
* Commits follow the **Git** setting in Space Settings › Sandbox ([`sandbox.git`](/docs/reference/space-yml/#sandbox.git)).

## Revoke a grant {#revoke-a-grant}

![The section Allowed of Get Info with one answer: Pushes its branch to ThreeDotsLabs/watermill as you without asking, until you close its tab. Revoke stands beside it.](/assets/docs/shots/guides/cards-and-approvals/grant-revoke.webp)

**Allowed** in an agent's **Get Info** lists every active grant for that tab, with a **Revoke** button.

An approval that lasts beyond a single card is called a grant. Every grant is listed in one place until you end it.

| Scope         | Where to find it                                             | How to end it                       |
| ------------- | ------------------------------------------------------------ | ----------------------------------- |
| One tab       | **Allowed** in the agent’s **Get Info**.                     | Click **Revoke**, or close the tab. |
| One space     | Its row in Settings › watermill › MCP and permissions.       | Change the row back to **Ask**.     |
| Every space   | **Reads on GitHub** in Settings › Permissions.               | Click **Revoke**.                   |
| The Concierge | **The Concierge, without asking** in Settings › Permissions. | Click **Revoke**, or quit Bento.    |

Open **Get Info** from the agent’s menu or with `Cmd+I` (Ctrl+Shift+I on Linux).

## History of changes {#history-of-changes}

![Settings › History: five changes, each with its time, the row that changed, the old and new value, who made it and why, and an Undo This button.](/assets/docs/shots/how-it-works/threat-model/history.webp)

Each entry in **History** records who made the change and why, with an **Undo This** button.

Settings › History keeps a 90-day log of every change to a setting, space, or permission, including grants. Clicking **Undo This** reverts an entry as a new change.
