# Accounts, usage and budgets: who pays for each agent, and how much

> Is an agent not signed in, or is a plan about to run out? Add an account and test it, then see what your agents use, move them to another account and cap each one.

Page: https://bento.threedots.tech/docs/guides/accounts-and-usage/

An account pays for an agent’s work. New agents start on the sign-in `claude` or `codex` has in your terminal, until you pick another account.

![Settings › Accounts: the group New agents, and under it the list of accounts scrolled to its end, with the buttons Add Account… and Test All. This Mac's sign-in is open beside the list, signed in and with its usage meters.](/assets/docs/shots/guides/accounts-and-usage/accounts.webp)

**Add Account…** is under the list of accounts in Settings › Accounts.

A program that isn’t signed in has **Sign In…** on its card of the start screen ([Install Bento](/docs/start/install/#sign-in-your-agent)).

## Pick an account {#pick-an-account}

| Account                               | Fits when                                                                                 |
| ------------------------------------- | ----------------------------------------------------------------------------------------- |
| **This Mac’s sign-in**                | `claude` or `codex` is signed in in your terminal (**This Computer’s sign-in** on Linux). |
| **A Claude plan**, **A ChatGPT plan** | You have a second subscription.                                                           |
| **An API key**                        | You pay for what you use, to Anthropic or OpenAI.                                         |
| **A gateway**                         | You use OpenRouter, LiteLLM or your own gateway.                                          |

For OpenCode, add an API key or a gateway: a plan can’t run it.

## Add an account {#add-an-account}

![The sheet Add Account: the Agent row at Claude Code, the rows For and Name, and under What you have A Claude plan, An API key (picked) and A gateway. The buttons are Cancel and Continue.](/assets/docs/shots/guides/accounts-and-usage/add-account.webp)

**Add Account** first asks for the agent program and what you have.

1. Press `Cmd+,` (Ctrl+, on Linux), open **Accounts** and press **Add Account…**.
2. Pick the program under **Agent**, then **An API key** or **A gateway** under **What you have**.
3. Name the account and press **Continue**.
4. For a key, pick where it comes from (pasted, a variable, a script or a file), press **Continue** and enter it.
5. Press **Test**, then **Add Account**.

A variable set only in `~/.zshrc` is not loaded.

A plan has no key: pick it in step 2, name it if it is a ChatGPT plan, press **Sign In…** and approve the sign-in in your browser.

## Test an account {#test-an-account}

![The sheet What the agent gets · OpenRouter: beside the Test button, the line The script didn't give a key, and under it what the 1Password script printed.](/assets/docs/shots/guides/accounts-and-usage/test-output.webp)

A failed **Test** on the OpenRouter account shows the line the 1Password script printed.

**Test** on an account’s page sends a one-word request as its agents would. A failed test names what failed and why, and **Open Output in a Tab** shows what the program printed.

When an account fails later, a balloon names the agents it failed for and offers **Sign In Again…** for a plan or **Test Again** for a key.

## Sign in a Claude plan {#sign-in-a-claude-plan}

![The sheet Sign in to Personal for sandboxes on this Mac, with claude auth login waiting for a code.](/assets/docs/shots/how-it-works/keys-and-sign-ins/sign-in-sheet-sandboxes.webp)

The sheet for sandboxes runs claude's own login, once for all of them.

A Claude plan signs in once per place: this Mac, the sandboxes on this Mac and each remote environment. The first agent in a new place waits for the sign-in, which times out after 10 minutes.

The account’s page has **Sign In…** and **Sign Out** for each place. [Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/) says what a sandboxed agent can read.

## Usage meters {#usage-meters}

![The Usage tab on This week: a tile for each of three accounts, the open account's week as a chart that is likely full Wednesday afternoon, and Who used it as a tree of spaces, worktrees and agents.](/assets/docs/shots/guides/accounts-and-usage/usage-tab.webp)

The Usage tab shows how full each account's week is and who used it.

The status bar shows the limit windows of the account the agent in view runs on. A meter turns amber at 70% and red at 90% (**Warn at** and **Alert at** in Settings › Usage).

Click a meter for every account’s windows and a forecast. **Open Usage** there opens the Usage tab, with **Who used it** by space, worktree and agent.

## Move agents to another account {#move-agents-to-another-account}

![The Claude Code usage popup with the accounts Team, This Mac's sign-in, Personal and OpenRouter and their meters. The Team row asks When Its Turn Ends or Now.](/assets/docs/shots/how-it-works/keys-and-sign-ins/move-when-turn-ends.webp)

The **Team** row asks whether an agent in a turn moves now or when its turn ends.

* One agent: click the status bar’s meter or **Move to Account…** in the agent’s menu, then an account.
* Several agents: select them in the Agents list (⌘-click, Ctrl-click on Linux) and choose **Move to Account** in their menu.
* New agents: **New agents** in Settings › Accounts.

For all of them, ask the [Concierge](/docs/guides/concierge/) and approve one card:

Prompt · the ConciergeCopy

```
Move every agent on {FROM} to {TO}.
```

* *{FROM}*

  the name of the account that is running out

* *{TO}*

  the name of the account they go to

[Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/#switch-an-agents-account) lists which moves restart the agent.

## Budgets and pace rules {#budgets-and-pace-rules}

![An agent's tab with the bar Held at its budget. Under it the agent's ask shows what it used and the answers Allow 5% More, Raise to 20% a Week, Remove Its Budget, Set Its Budget… and Keep Holding.](/assets/docs/shots/guides/accounts-and-usage/held-at-budget.webp)

An agent held at its budget waits for one of these answers.

A budget is the share of a plan’s week one agent may use. At its budget, Bento holds the agent before its next request and asks you.

| Budget for            | Where you set it                                |
| --------------------- | ----------------------------------------------- |
| One agent             | **Budget** in its menu.                         |
| A worktree or a space | **Budget for Each Agent** in its menu.          |
| Every agent           | **Each agent, everywhere** in Settings › Usage. |

The nearest budget wins. A held request waits 10 minutes, then its turn ends and the conversation stays.

**Rules on pace** in Settings › Usage watch how fast one agent uses a week:

| Rule            | Until you change it                         |
| --------------- | ------------------------------------------- |
| **First rule**  | 10% of a week within 1 hour: **Tell Me**.   |
| **Second rule** | 50% of a week within 12 hours: **Hold It**. |

**Budget for a While…** in the usage popup caps all agents together until a time you pick.

Every row is in the [settings reference](/docs/reference/settings/).
