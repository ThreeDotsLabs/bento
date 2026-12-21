# Use cases

> Real tasks, each from the problem on your screen to the card you approve. Every page has the prompt to paste, the tools the agent calls and what to do without an agent.

Page: https://bento.threedots.tech/docs/use-cases/

## Housekeeping

When the window fills up faster than you clean it.

* [**Clean up finished worktrees in every repo**Dozens of merged worktrees across three spaces, removed on one card.*→*](/docs/use-cases/clean-up-worktrees/)
* **Clean up after a busy dayDocumentation planned**Idle agents, exited terminals and finished tabs, closed in one go.
* **Move half-finished changes to their own branchDocumentation planned**Some files belong to another task. Move them to a new worktree, with an agent.

## Shipping

From a link or a failing check to a merged pull request.

* **From a GitHub issue to a merged PRDocumentation planned**Paste the link, approve the plan, review, and merge when checks pass, without touching a terminal.
* **Send a failing CI run to the agentDocumentation planned**One check failed. The agent reads the job's log and pushes a fix on its card.
* **Paste screenshots into a prompt and into the PRDocumentation planned**Several iPhone screenshots at once, HEIC turned to JPEG, attached to the PR when you approve.

## Review

Reading what an agent changed, at any size.

* **Review a 300-file dependency bumpDocumentation planned**Lock files and generated code folded away. Read the files that matter, comment, send the batch back.

## Many agents

Running several at once, and letting them start each other.

* **Fan out a task listDocumentation planned**Five issues pasted into the Concierge become five worktrees with an agent each.
* **Hands-free agent chainsDocumentation planned**An agent finishes, starts the next task in another repository and removes its own worktree after the merge.
* **Use two Claude plans, or a plan and an API keyDocumentation planned**Move a working agent to the other account when its turn ends. Set a weekly budget.
* **Move an agent to a remote Linux machineDocumentation planned**The conversation and uncommitted files go with it. Your keys and .env stay behind.

## Safety and setup

Sandboxes, tools and settings the whole team shares.

* **Run agents in DockerDocumentation planned**Internet without your Mac and local network, secrets from the Keychain, one address allowed when the agent asks for it.
* **Allow an MCP server for a sandboxed repoDocumentation planned**The repo adds a server. Review it, keep its sign-in on the Mac, decide which tools run without asking.
* **Share team settings in the repositoryDocumentation planned**Commit .bento/space.yml. A teammate's change that loosens the sandbox waits for your approval.
