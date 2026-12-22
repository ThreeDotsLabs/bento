# Fix bugs across an organisation's repositories

> Two prompts to the Concierge clone every repository of an organisation, start an agent in each to find and fix bugs, and bring every fix back as a pull request you approve. We ran it on Watermill, our Go library for messaging, and its 12 Pub/Sub repositories.

Page: https://bento.threedots.tech/docs/use-cases/fix-bugs-across-repositories/

**13** repositories · **2** prompts to start it · **13** agents that started about 100 more · **about 120** fix branches · **23** pull requests, 14 merged · **about 6** days

![The Spaces list with 13 Watermill spaces: watermill-sql is open, with its bug-hunt worktree and nine fix branches under it.](/assets/docs/shots/use-cases/fix-bugs-across-repositories/spaces-campaign.webp)

Our run on Watermill at its busiest: 13 spaces with up to 14 `fix/…` worktrees each, an agent in each one, and about 100 of them working or waiting for approval.

## Prompt to paste {#prompt-to-paste}

Type it to the Concierge, the assistant in Bento that works the app for you (`Opt+Cmd+C`, Ctrl+Alt+C on Linux).

Prompt · the ConciergeCopy

```
Find every repository in {ORG} whose name starts with {PREFIX}, add each as a space (clone the ones I don't have), and start one agent per repository on a bug-hunt branch. Each agent researches its whole repository for security and logic bugs with subagents, then fixes the high-priority ones on separate branches grouped by topic, one commit per branch, with a test that fails without the fix. Rules for every commit, comment and pull request: {RULES}. No pushes: when a branch is ready, start an agent in it that writes the pull request from the repository's template and puts push and open PR on my card. Put everything you start on one card.
```

* *{ORG}*

  The organisation or owner on GitHub, such as ThreeDotsLabs

* *{PREFIX}*

  What the repositories' names share, such as watermill

* *{RULES}*

  What you would otherwise tell every agent later: commit trailers, how comments are written, where a diagram helps

## What happens {#what-happens}

Every step waits on a card, a list of changes you approve. On Watermill the whole run took four kinds of card.

1. The Concierge finds the repositories and lists them on one card: a row for each folder to add as a space (a repository open in Bento) and a row for each repository to clone.

2. A second card starts one agent per Pub/Sub repository, each in a worktree (a checkout on its own branch) named `bug-hunt`. The agent researches its repository, then fixes on `fix/…` branches.

3. Each of those agents, when you ask it, puts one agent per fix branch on its own card. That agent writes the pull request.

4. Each pull request agent puts a push and a pull request on its card.

![The Concierge wants to work in 12 spaces: Add rows for folders in \~/src and Clone rows for ThreeDotsLabs repositories.](/assets/docs/shots/use-cases/fix-bugs-across-repositories/add-spaces-card.webp)

One card added 12 spaces: 8 folders already on the Mac and 4 cloned first.

## Cards you approve {#cards-you-approve}

Bento skips any row you untick on a card.

* Adding or cloning a space and moving agents to another account always wait on a card.
* New worktrees and prompts to agents wait on a card until you allow them. The arrow beside the card’s main button offers **Approve, and Allow Until You Quit bento**: the Concierge then makes that kind of change in every space without asking.
* Pushes and pull requests from the Concierge always wait for you. An agent’s wait too, unless its space’s settings allow them.

![The Concierge wants to send 13 prompts: each row goes to claude in bug-hunt with the same text.](/assets/docs/shots/use-cases/fix-bugs-across-repositories/prompts-card.webp)

One card with 13 rows, a prompt for each bug-hunt agent, which you can edit before you approve.

## What to watch for {#what-to-watch-for}

* A plan’s limit stops every agent at once. Ours all stopped at “The plan’s limit is reached · resets 16:00”. One card can move every agent to another account.
* Put your rules in the first prompt. A rule you add later is one more prompt to every agent.
* Count a card’s rows before you approve. A prompt we meant for 69 agents reached 10: the Concierge put only three repositories’ rows up for approval.

## Try it on three repositories {#try-it-on-three-repositories}

Name three repositories in place of `{ORG}` and `{PREFIX}`, and ask for research only. Each card then holds 3 rows at most, and you read three reports before any agent writes a fix.
