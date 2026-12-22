# The Concierge: ask Bento to do it for you

> Ask the Concierge in a sentence and approve one card. What to ask it, what it does without asking and what always waits for you.

Page: https://bento.threedots.tech/docs/guides/concierge/

The Concierge is Bento’s own assistant. You say what you want done, and it puts every change on one list for you to approve.

![The Concierge's window: a card with four new worktrees above the chat, and the card's main button.](/assets/docs/shots/guides/concierge/concierge-card.webp)

A pasted list of four tasks became one card, and its button starts a worktree and an agent for each.

## Ask and approve {#ask-and-approve}

1. Press `Opt+Cmd+C` (Ctrl+Alt+C on Linux).
2. Type what you want done and press `Return`. An issue’s link, a list of tasks or a screenshot works too.
3. Read the card. Untick a row to leave it out, or open one to edit it.
4. Press `Cmd+Return` (Ctrl+Enter) to approve.

![The card with the row router-close-timeout unticked, and the button Create 3 Worktrees.](/assets/docs/shots/guides/concierge/concierge-card-edit.webp)

Before you approve, you can open a row to edit it or untick one to leave it out.

Nothing on the card runs before you approve it. Bento runs the rows from the top and stops at the first that fails.

## What to ask {#what-to-ask}

Most are prompts we typed.

| Ask for                                                                                                               | What we got                                                            |
| --------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| A set-up: `Set up Bento with me.`                                                                                     | Questions one at a time, then one card with the space and its sandbox. |
| An agent per issue: `create agent per each issue, reproduce them and prepare fix`, with three links and a fourth task | One card of four worktrees, each with an agent.                        |
| One message to many agents                                                                                            | 13 prompts on one card, a row per agent.                               |
| Agents moved to another account                                                                                       | 87 agents on one card, approved 2 minutes after asking.                |
| A clean-up of finished worktrees                                                                                      | 244 of 259 worktrees proposed for removal, 15 kept.                    |
| A setting or a question: `Make the terminal font 14`                                                                  | The setting on a card, or an answer from these docs.                   |

[Fix bugs across an organisation’s repositories](/docs/use-cases/fix-bugs-across-repositories/) follows one request from the prompt to 23 pull requests.

## What waits for you {#what-waits-for-you}

| The Concierge                   | When it wants to                                                                                                                                              |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Does it at once                 | Read Bento or an agent’s terminal, show you something, put agents to sleep.                                                                                   |
| Asks, until you allow that kind | Start worktrees and agents, send prompts, rename, close tabs.                                                                                                 |
| Always asks                     | Commit, push, open or merge a pull request, comment, remove worktrees, stop or move agents, run a command on your Mac, loosen a setting, change a permission. |

To stop the asking for one kind of change:

* **Until you quit Bento:** the arrow beside the card’s main button offers **Approve, and Allow Until You Quit bento**.
* **Until you change it back:** set the kind’s row to **Allow** under **Without a card** in Settings › Concierge.

![Settings › Concierge, the group Without a card: a row for each kind of change with its level.](/assets/docs/shots/guides/concierge/settings-concierge.webp)

Under **Without a card** in Settings › Concierge you set a level for each kind of change.

## What only you change {#what-only-you-change}

![A card titled The Concierge wants to run a command on your Mac, with the reason, the command brew install gh and where it runs. The buttons are Discard and Run.](/assets/docs/shots/guides/concierge/run-command.webp)

A command that the Concierge writes runs only when you press **Run** on its card.

The Concierge has no tool for these:

* Settings › Concierge, and the rules in Settings › Permissions beyond a server’s reads, so it can’t widen its own reach.
* Sign-ins to an account, to GitHub or GitLab, or to an MCP server.
* A secret’s value: you paste it on the card.

It runs outside every sandbox, so it has no shell of its own and edits no code. A command it writes runs on your Mac only from its card, when you press **Run**. Agents do the work on code.

## Agents ask the same way {#agents-ask-the-same-way}

![An agent's tab with a card above its terminal: a reply on a pull request and the removal of a merged worktree.](/assets/docs/shots/guides/concierge/agent-card.webp)

An agent's card over its terminal, where the reply and the removal wait for its button.

Agents in your tabs call the same tools, and their cards come up above their terminals. **Agent tabs can** in Settings › Concierge sets how much they get:

| Agent tabs can             | Agents                                                             |
| -------------------------- | ------------------------------------------------------------------ |
| **Nothing**                | Get none of Bento’s tools.                                         |
| **Read**                   | Read Bento and propose their own commits, pushes and pull request. |
| **Read and ask** (default) | Also propose any change you can make by hand.                      |

Every row of the page is in the [settings reference](/docs/reference/settings/).
