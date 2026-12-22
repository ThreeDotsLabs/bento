# Cards and approvals: what runs, and how long a yes lasts

> What is a card, and what do you allow when you approve one? Where cards come up, how to change a row first, what each answer allows and until when, and how to revoke a grant.

Page: https://bento.threedots.tech/docs/guides/cards-and-approvals/

An agent that wants a push, a new worktree or a changed setting puts it on a list and waits for you. That list is a card: nothing on it runs until you approve it.

![An agent's tab with a card under its terminal's lines: claude wants to post a comment on GitHub and remove a worktree, with a row for each and the buttons Discard and Reply and Remove Worktree.](/assets/docs/shots/guides/concierge/agent-card.webp)

An agent's card comes up over its terminal and waits for its main button.

* A card comes up over the agent’s terminal and in the Overview. The Concierge’s also shows in its own window.
* **Needs you** in the status bar counts agents that wait, finished or were interrupted.

## Approve a card {#approve-a-card}

![The Concierge's card for three worktrees: the row retry-jitter open with its Branch and Base fields, the row router-close-timeout unticked, and the buttons Discard and Create 3 Worktrees.](/assets/docs/shots/guides/concierge/concierge-card-edit.webp)

A row opens to its fields, and an unticked row stays out of what the button runs.

1. Read the title, which says who wants to do what, and then the rows.
2. With several rows, untick one to leave it out. A row with fields opens to change them.
3. Press `Cmd+Return` (Ctrl+Alt+Enter on Linux).

* The main button names what it runs (**Reply and Remove Worktree**) or counts the rows (**Approve 6 Changes**).
* Bento runs the ticked rows from the top and stops at the first that fails. The failed row offers **Retry From Here**, and what ran stays done.
* **Discard** runs nothing, and **Undo** stays for 10 seconds unless the agent acted on it already.
* A card of commits, a push and a pull request has **Review** as its main button: [Review and ship an agent’s change](/docs/use-cases/review-and-ship/).

## Notes and withdrawn cards {#notes-and-withdrawn-cards}

![A card from claude that wants to post a comment on GitHub and remove a worktree. Under its two rows is the note Keep try-otel-tracing, I still need it. The buttons are Discard and Send 1 Note to claude, whose arrow is open on Approve As It Is.](/assets/docs/shots/guides/cards-and-approvals/card-with-note.webp)

With a note on the card, the main button sends the note to the agent.

For a change to the proposal, pick **Revise…** in the card’s **⋯** menu and write a note. The main button then reads **Send 1 Note to claude**: press it, and the agent proposes again.

* **Approve As It Is**, under the arrow beside the main button, approves the card as proposed.
* An agent can take its card back: the card then reads **Withdrawn** with the agent’s reason, and nothing on it ran.

## Answers that outlast the card {#answers-that-outlast-the-card}

![A card from claude that wants to push and open a pull request. The arrow beside Push and Open PR is open on two answers, each with its line: Approve, and Allow Until You Close This Tab, and with an amber mark Approve, and Always Allow in watermill.](/assets/docs/shots/guides/cards-and-approvals/card-answers.webp)

Each answer under the arrow says how long it lasts in its name and who gets it on the line under it.

The main button approves this card only. The arrow beside the button that names the changes (next to **Review** on a ship card) holds the answers that let the same kind of change run without a card next time. A card whose every row always asks has no arrow.

| Answer                                          | Who skips the card                                                            | Until                                                        |
| ----------------------------------------------- | ----------------------------------------------------------------------------- | ------------------------------------------------------------ |
| **Approve, and Allow Until You Close This Tab** | This agent.                                                                   | You close its tab.                                           |
| **Approve, and Always Allow in watermill**      | Every agent in `watermill`, now and later.                                    | You change it in Settings › watermill › MCP and permissions. |
| **Approve, and Allow Until You Quit bento**     | [The Concierge](/docs/guides/concierge/#what-waits-for-you), on its own card. | You quit Bento.                                              |

* A row that always asks stays out of every answer, and the answer’s line says so: “Force Push still asks”.
* An answer wider than one agent’s tab carries an amber mark on the card and wherever the grant stands afterwards.
* An MCP server’s tool or a read of GitHub asks on a prompt, from **Allow Once** to **Always Allow Everywhere**.

## What a space allows {#what-a-space-allows}

![The page bento in a space's MCP and permissions: the row In bento · worktrees, agents, tabs with its control at Ask, the rows create_worktrees, open_tabs and send_prompts at Ask too, and the group Always asks.](/assets/docs/shots/guides/cards-and-approvals/space-changes.webp)

The page **bento** sets whether agents in `watermill` need a card to change worktrees, agents and tabs.

Each space sets which changes need a card, in Settings › watermill › MCP and permissions. Its page **bento** covers worktrees, agents and tabs, and **github** covers pushes, pull requests, comments and merges per repository.

| Level                | A change of that kind                                                       |
| -------------------- | --------------------------------------------------------------------------- |
| **Off**              | Is refused, and agents are told not to propose it.                          |
| **Ask**, the default | Goes on the agent’s card.                                                   |
| **Allow**            | Runs without asking for every agent in the space, until you change the row. |

* These ask at every level: a force push, a push to the base branch, removing a worktree or an agent, anything in another space, a permission, a loosened setting, a command on your Mac.
* Commits follow the **Git** row in Space Settings › Sandbox ([`sandbox.git`](/docs/reference/space-yml/#sandbox.git)).

## Revoke a grant {#revoke-a-grant}

![The section Allowed of Get Info with one answer: Pushes its branch to ThreeDotsLabs/watermill as you without asking, until you close its tab. Revoke stands beside it.](/assets/docs/shots/guides/cards-and-approvals/grant-revoke.webp)

**Allowed** in an agent's **Get Info** lists what you allowed for its tab, each with **Revoke**.

A yes that outlasts its card is a grant, and it stands in one place until you end it.

| You allowed it    | Where it stands                                                    | What ends it                     |
| ----------------- | ------------------------------------------------------------------ | -------------------------------- |
| For one tab       | **Allowed** in the agent’s **Get Info**.                           | **Revoke**, or closing the tab.  |
| For a space       | Its row in Settings › watermill › MCP and permissions.             | Setting the row back to **Ask**. |
| For every space   | **Allowed in every space now** in Settings › Permissions.          | **Revoke**.                      |
| For the Concierge | **The Concierge, until you quit bento** in Settings › Permissions. | **Revoke**, or quitting Bento.   |

**Get Info** is in the agent’s menu and on `Cmd+I` (Ctrl+Shift+I on Linux).

## History of changes {#history-of-changes}

![Settings › History: five changes, each with its time, the row that changed, the old and new value, who made it and why, and an Undo This button.](/assets/docs/shots/how-it-works/threat-model/history.webp)

Each change in **History** names who made it and why, and **Undo This** changes it back.

Settings › History keeps every change of a setting, a space or a permission for 90 days, grants included. **Undo This** changes one back as a new change.
