# The Concierge: ask Bento to do it for you

> Tell the Concierge what you want done in plain English and approve one card. What you can ask it to do, what runs automatically, and what always asks first.

Page: https://bento.threedots.tech/docs/guides/concierge/

The Concierge is Bento’s built-in assistant. Tell it what you want done, and it puts all proposed changes on a single card for you to approve.

![The Concierge's window: a card with four new worktrees above the chat, and the card's main button.](/assets/docs/shots/guides/concierge/concierge-card.webp)

A pasted list of four tasks turned into one card that creates a worktree and starts an agent for each.

## Ask and approve {#ask-and-approve}

1. Press `Opt+Cmd+C` (Ctrl+Alt+C on Linux).
2. Type what you want done and press `Return`. You can also paste an issue link, a list of tasks, or a screenshot.
3. Review the card. Uncheck a row to skip it, or click a row to edit its fields.
4. Press `Cmd+Return` (Ctrl+Enter) to approve.

![The card with the row router-close-timeout unticked, and the button Create 3 Worktrees.](/assets/docs/shots/guides/concierge/concierge-card-edit.webp)

Before approving, you can expand a row to edit it or uncheck a row to skip it.

Nothing on the card runs until you approve it. Bento runs the rows from top to bottom and stops if one fails.

## What to ask {#what-to-ask}

Here are real examples of prompts and what the Concierge produced:

| Request                                                                                                                | Result                                                                   |
| ---------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| Setup: `Set up Bento with me.`                                                                                         | The project on one card, with no sandbox.                                |
| Sandbox: `Set up a sandbox for watermill.`                                                                             | One card with the sandbox and the tools and addresses the project needs. |
| One agent per issue: `create agent per each issue, reproduce them and prepare fix`, with three links and a fourth task | One card with four worktrees, each starting its own agent.               |
| One message to many agents                                                                                             | 13 prompts on one card, one row per agent.                               |
| Move agents to another account                                                                                         | 87 agents on one card, approved 2 minutes after asking.                  |
| Clean up finished worktrees                                                                                            | 244 of 259 worktrees proposed for removal, 15 kept.                      |
| A setting or a question: `Make the terminal font 14`                                                                   | A card for the setting change, or an answer from these docs.             |

See [Fix bugs across an organisation’s repositories](/docs/use-cases/fix-bugs-across-repositories/) for a full walkthrough from one prompt to 23 pull requests.

## What waits for you {#what-waits-for-you}

| Behavior                | Actions                                                                                                                                                                                     |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Runs immediately        | Reading Bento state or an agent’s terminal, showing you something, putting agents to sleep.                                                                                                 |
| Asks until you allow it | Creating worktrees and agents, sending prompts, renaming, closing tabs.                                                                                                                     |
| Always asks             | Committing, pushing, opening or merging pull requests, commenting, removing worktrees, stopping or moving agents, running a command on your Mac, loosening a setting, changing permissions. |

To stop being asked for one category of action:

* **Until you quit Bento:** open the dropdown beside the card’s primary button and choose **Approve, and Allow Until You Quit bento**.
* **Permanently:** set that row to **Allow** under **Without a card** in Settings › Concierge.

![Settings › Concierge, the group Without a card: a row for each kind of change with its level.](/assets/docs/shots/guides/concierge/settings-concierge.webp)

Under **Without a card** in Settings › Concierge, you can choose the approval level for each action.

## What only you change {#what-only-you-change}

![A card titled The Concierge wants to run a command on your Mac, with the reason, the command brew install gh and where it runs. The buttons are Discard and Run.](/assets/docs/shots/guides/concierge/run-command.webp)

Any command the Concierge proposes only runs on your Mac when you click **Run**.

The Concierge has no tools to change any of these:

* Settings › Concierge, except its **Suggestions** switch, or any rules in Settings › Permissions beyond read access for a server, so it can’t expand its own permissions.
* Sign-ins to accounts, GitHub or GitLab, or MCP servers.
* Secret values (you paste them directly on the card).

Because it runs outside every sandbox, the Concierge has no shell of its own and can’t edit code. Any command it proposes runs on your Mac only when you click **Run** on its card. Your coding agents do the actual code changes.

## What the Concierge suggests {#what-the-concierge-suggests}

![A balloon beside the Concierge's button: Agents in watermill can run in a sandbox. Its buttons are Set Up by Hand… and Set Up with the Concierge….](/assets/docs/shots/guides/concierge/suggestion.webp)

A suggestion stands beside the Concierge's button until you close it, and **⋯** turns them all off.

When you pause, the Concierge may suggest something beside its button. It suggests one thing at a time, never repeats a suggestion and leaves out what you already do. When you add a project, it says at once that the project is ready for its first task, with a button that opens the window for it. The first time you start a task in the background, it says at once where the agent went, with a button that opens it. The first time you open the Overview, it shows how an agent that needs you comes to the front.

| What happened                                                                   | It suggests              |
| ------------------------------------------------------------------------------- | ------------------------ |
| Your first task started in the background, and you never went to an agent’s tab | Opening the agent        |
| An agent waited 2 minutes for you while Bento wasn’t in front macOS only        | Turning on notifications |
| A second agent started in a space with no sandbox                               | Setting up a sandbox     |
| Four agents work at once                                                        | Opening the Overview     |

* To stop them, pick **Turn Off Suggestions** in the balloon’s **⋯** menu, or turn off **Suggestions** in Settings › Concierge. Key tips, the keys intro, the star ask and pull request suggestions stop too. You can turn key tips, the star ask or pull request suggestions on again alone, in Settings › Keymap, Settings › GitHub and Settings › Pull Requests.
* The ones you closed are under **Suggestions** in the Concierge’s window, and their buttons still work.

## Agents ask the same way {#agents-ask-the-same-way}

![An agent's tab with a card above its terminal: a reply on a pull request and the removal of a merged worktree.](/assets/docs/shots/guides/concierge/agent-card.webp)

An agent's approval card appears above its terminal.

Agents in your tabs use the same tools, and their approval cards appear above their terminals. **Agent tabs can** in Settings › Concierge controls what they can do:

| Agent tabs can             | What agents get                                                            |
| -------------------------- | -------------------------------------------------------------------------- |
| **Nothing**                | No Bento tools.                                                            |
| **Read**                   | Read Bento state and propose their own commits, pushes, and pull requests. |
| **Read and ask** (default) | Also propose any change you could make yourself.                           |

All settings are listed in the [settings reference](/docs/reference/settings/).
