# Fix bugs across an organisation's repositories

> Use two prompts to the Concierge to clone every repository in an organisation, run a bug-hunting agent in each, and bring every fix back as a pull request for you to approve. Based on our run across Watermill and its 12 Pub/Sub repositories.

Page: https://bento.threedots.tech/docs/use-cases/fix-bugs-across-repositories/

**13** repositories · **2** prompts to start it · **13** agents that started about 100 more · **about 120** fix branches · **23** pull requests, 14 merged · **about 6** days

![The Spaces list with 13 Watermill spaces: watermill-sql is open, with its bug-hunt worktree and nine fix branches under it.](/assets/docs/shots/use-cases/fix-bugs-across-repositories/spaces-campaign.webp)

Our run on Watermill at its busiest: 13 spaces with up to 14 `fix/…` worktrees each, an agent in each one, and about 100 of them working or waiting for approval.

## Prompt to paste {#prompt-to-paste}

Send this to the Concierge, Bento’s built-in assistant (`Opt+Cmd+C`, Ctrl+Alt+C on Linux):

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

Every step waits on an approval card (a list of actions you review before they run). On Watermill, the run used four types of cards:

1. The Concierge finds the repositories and lists them on one card: one row for each local folder to add as a space (a repository open in Bento) and one row for each repository to clone.

2. A second card starts one agent per Pub/Sub repository, each in its own worktree (a separate checkout on its own branch) named `bug-hunt`. Each agent researches its repository and writes fixes on `fix/…` branches.

3. When you ask, each bug-hunt agent puts one agent per fix branch on its own card to write the pull request.

4. Each pull request agent puts its push and pull request on an approval card.

![The Concierge wants to work in 12 spaces: Add rows for folders in \~/src and Clone rows for ThreeDotsLabs repositories.](/assets/docs/shots/use-cases/fix-bugs-across-repositories/add-spaces-card.webp)

One card added 12 spaces: 8 existing local folders and 4 freshly cloned repositories.

## Cards you approve {#cards-you-approve}

Bento skips any row you uncheck on a card.

* Adding or cloning a space and moving agents to another account always require approval.
* Creating worktrees and sending prompts require approval until you allow them. The dropdown beside the card’s primary button offers **Approve, and Allow Until You Quit bento**, letting the Concierge perform that action across all spaces without asking.
* Pushes and pull requests from the Concierge always require approval. Agents’ pushes and pull requests do too, unless allowed in the space’s settings.

![The Concierge wants to send 13 prompts: the prompt once, and under To a ticked row for each agent, such as claude in watermill-sql / bug-hunt.](/assets/docs/shots/use-cases/fix-bugs-across-repositories/prompts-card.webp)

One card sends the same prompt to 13 bug-hunt agents. Edit the prompt or uncheck an agent before approving.

## What to watch for {#what-to-watch-for}

* Hitting a plan limit stops every agent on that plan at once (ours stopped with “The plan’s limit is reached · resets 16:00”). You can move all agents to another account on one card.
* Put your rules in the first prompt. Adding a rule later means sending another prompt to every agent.
* Check the row count on a card before approving. A prompt we meant for 69 agents only reached 10 because the Concierge only included three repositories on the card.

## Try it on three repositories {#try-it-on-three-repositories}

List three specific repositories instead of `{ORG}` and `{PREFIX}`, and ask for research only. Each card will have at most 3 rows, and you can read three reports before any agent writes a fix.
