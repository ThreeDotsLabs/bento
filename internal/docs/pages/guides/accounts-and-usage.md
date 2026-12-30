# Accounts, usage and budgets: who pays for each agent, and how much

> Add and test an account when an agent isn't signed in or a plan is running low, track usage, move agents between accounts, and set per-agent budgets.

Page: https://bento.threedots.tech/docs/guides/accounts-and-usage/

An account pays for an agent’s work. New agents use the sign-in that `claude` or `codex` already has in your terminal until you choose another account.

![Settings › Accounts: the group New agents, and under it the list of accounts scrolled to its end, with the buttons Add Account… and Test All. This Mac's sign-in is open beside the list, signed in and with its usage meters.](/assets/docs/shots/guides/accounts-and-usage/accounts.webp)

Click **Add Account…** below the accounts list in Settings › Accounts.

When a program isn’t signed in, the window a task starts in has **Sign In…** ([Install Bento](/docs/start/install/#sign-in-your-agent)). An agent started any other way opens its tab and waits there. It starts once you sign in, and gets its task then.

## Pick an account {#pick-an-account}

| Account                               | Best when                                                                                         |
| ------------------------------------- | ------------------------------------------------------------------------------------------------- |
| **This Mac’s sign-in**                | `claude` or `codex` is already signed in in your terminal (**This Computer’s sign-in** on Linux). |
| **A Claude plan**, **A ChatGPT plan** | You have a separate subscription.                                                                 |
| **An API key**                        | You pay per use directly to Anthropic or OpenAI.                                                  |
| **A gateway**                         | You use OpenRouter, LiteLLM, or your own gateway.                                                 |

OpenCode requires an API key or a gateway; subscription plans don’t work with it.

## Add an account {#add-an-account}

![The sheet Add Account: the Agent row at Claude Code, the rows For and Name, and under What you have A Claude plan, An API key (picked) and A gateway. The buttons are Cancel and Continue.](/assets/docs/shots/guides/accounts-and-usage/add-account.webp)

**Add Account** starts by asking for the agent program and account type.

1. Press `Cmd+,` (Ctrl+, on Linux), open **Accounts**, and click **Add Account…**.
2. Choose the program under **Agent**, then select **An API key** or **A gateway** under **What you have**.
3. Name the account and click **Continue**.
4. For a key, choose how to provide it (pasted, environment variable, script, or file), click **Continue**, and enter it.
5. Click **Test**, then **Add Account**.

Environment variables set only in `~/.zshrc` are not loaded.

Subscription plans don’t use a key: select the plan in step 2, name it if it’s a ChatGPT plan, click **Sign In…**, and complete sign-in in your browser.

## Test an account {#test-an-account}

![The sheet What the agent gets · OpenRouter: beside the Test button, the line The script didn't give a key, and under it what the 1Password script printed.](/assets/docs/shots/guides/accounts-and-usage/test-output.webp)

A failed **Test** on the OpenRouter account shows what the 1Password script printed.

Clicking **Test** on an account’s page sends a one-word request the same way an agent would. If the test fails, Bento explains what went wrong and why, and **Open Output in a Tab** shows the full program output.

If an account fails later while agents are running, a notification lists the affected agents and offers **Sign In Again…** for a plan or **Test Again** for a key.

## Sign in a Claude plan {#sign-in-a-claude-plan}

![The sheet Sign in to Personal for sandboxes on this Mac, with claude auth login waiting for a code.](/assets/docs/shots/how-it-works/keys-and-sign-ins/sign-in-sheet-sandboxes.webp)

The sandbox sign-in sheet runs Claude's own login once for all sandboxes on this machine.

A Claude plan requires one sign-in per environment: this Mac, sandboxes on this Mac, and each remote environment. The first agent started in a new environment waits for you to sign in, timing out after 10 minutes.

The account’s page has **Sign In…** and **Sign Out** buttons for each environment. See [Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/) for what a sandboxed agent can read.

## Usage meters {#usage-meters}

![The Usage tab on This week: a tile for each of three accounts, the open account's week as a chart that is likely full Wednesday afternoon, and Who used it as a tree of spaces, worktrees and agents.](/assets/docs/shots/guides/accounts-and-usage/usage-tab.webp)

The Usage tab shows weekly usage for each account and which agents used it.

The status bar shows the rate-limit windows for the active agent’s account. A meter turns amber at 70% and red at 90% (configurable under **Warn at** and **Alert at** in Settings › Usage).

Click a meter to see every account’s windows and a forecast. Click **Open Usage** to open the Usage tab, which breaks down **Who used it** by space, worktree, and agent.

## Move agents to another account {#move-agents-to-another-account}

![The Claude Code usage popup with the accounts Team, This Mac's sign-in, Personal and OpenRouter and their meters. The Team row asks After This Turn or Now.](/assets/docs/shots/how-it-works/keys-and-sign-ins/move-when-turn-ends.webp)

The **Team** row asks whether to move an active agent now or after its current turn ends.

* **One agent:** click the status bar meter (or **Move to Account…** in the agent’s menu) and choose an account.
* **Several agents:** select them in the Agents list (⌘-click, Ctrl-click on Linux) and choose **Move to Account** from the menu.
* **New agents:** change **New agents** in Settings › Accounts.

To move all of them at once, ask the [Concierge](/docs/guides/concierge/) and approve one card:

Prompt · the ConciergeCopy

```
Move every agent on {FROM} to {TO}.
```

* *{FROM}*

  the name of the account that is running out

* *{TO}*

  the name of the account they go to

See [Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/#switch-an-agents-account) for which account switches restart the agent.

## Budgets and pace rules {#budgets-and-pace-rules}

![An agent's tab with the bar Held at its budget. Under it the agent's ask shows what it used and the answers Allow 5% More, Raise to 20% a Week, Remove Its Budget, Set Its Budget… and Keep Holding.](/assets/docs/shots/guides/accounts-and-usage/held-at-budget.webp)

When an agent hits its budget, Bento pauses it and asks how to proceed.

A budget caps the share of a plan’s weekly limit that one agent can use. When an agent hits its budget, Bento pauses it before its next request and asks you what to do.

| Budget scope          | Where to set it                                 |
| --------------------- | ----------------------------------------------- |
| One agent             | **Budget** in the agent’s menu.                 |
| A worktree or a space | **Budget for Each Agent** in its menu.          |
| Every agent           | **Each agent, everywhere** in Settings › Usage. |

The most specific budget takes precedence. A paused request waits 10 minutes; if you don’t respond, the turn ends and the conversation is preserved.

**Rules on pace** in Settings › Usage watch how quickly a single agent burns through a weekly limit:

| Rule            | Default                                     |
| --------------- | ------------------------------------------- |
| **First rule**  | 10% of a week within 1 hour: **Tell Me**.   |
| **Second rule** | 50% of a week within 12 hours: **Hold It**. |

**Budget for a While…** in the usage popup caps all agents combined until a time you choose.

All settings are listed in the [settings reference](/docs/reference/settings/).
