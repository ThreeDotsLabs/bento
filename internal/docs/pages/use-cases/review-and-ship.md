# Review and ship an agent's change

> Review an agent's finished work as a list of steps, send revision notes back or approve, and let Bento commit, push, and open the pull request.

Page: https://bento.threedots.tech/docs/use-cases/review-and-ship/

The agent proposes its commits, push, pull request, and merge as one list of steps. You review them and approve with a single shortcut.

![The Ship tab's Steps view: three commits, a push, a pull request and a merge as six numbered steps, with the second commit's diff open beside them.](/assets/docs/shots/use-cases/review-and-ship/ship-steps.webp)

**Steps** lists the commits, push, pull request, and merge in the order they will run.

## Ask the agent to ship {#ask-the-agent-to-ship}

When an agent’s turn ends with changes, a bar over its terminal says how many files it changed. Press **Ask claude for a Pull Request** there or in the worktree’s menu. Bento sends claude one sentence, which the line under the bar shows, and you stay in the agent’s tab. With no remote the button is **Ask claude to Commit**, and if claude has committed by itself, the bar says what it committed and has **Show Commit**. A turn that ended in an error has no bar. You can also ask in the chat, or have every agent ship on its own with a line in `CLAUDE.md` (`AGENTS.md` for Codex and OpenCode).

![A card over the agent's terminal: claude wants to commit, push, open a pull request and merge, with a row for each step and the buttons Discard, Run 5 Steps and Review.](/assets/docs/shots/use-cases/review-and-ship/ship-bar.webp)

The proposal appears on a card above the agent's terminal.

## Review and approve {#review-and-approve}

![The Ship tab titled #612 is open. Its lines say what ran: three commits, the push and Opened #612. The foot reads Stays here until #612 merges or closes.](/assets/docs/shots/use-cases/review-and-ship/ship-open.webp)

After approval, the same tab shows each completed step and tracks the pull request until it merges.

1. Click **Review** on the card.
2. Review the changed files. Press `Shift+Cmd+R` (Ctrl+Shift+R on Linux) to mark a file reviewed and move to the next one.
3. To request changes, press `Shift+Cmd+M` (Ctrl+Shift+M) on a line, write a note, and send it. The agent will update its proposal.
4. Press `Cmd+Return` (Ctrl+Enter) to approve. The button names the action or counts the steps (such as **Run 5 Steps**).

Bento pushes using your own git configuration and opens the pull request with your GitHub or GitLab sign-in. The tab title updates as the pull request progresses, from **#612 is open** to **Merged into master**.

## Ship from main {#ship-from-main}

When the work sits on the branch pull requests go into, such as `main` in the main checkout, the first step is **New Branch**. The commit, the push and the pull request use that branch, and `main` stays where it is. Bento suggests a name; click the step to change it. If you untick **New Branch**, the push goes to `main` and no pull request opens.

## Ship a new repository {#ship-a-new-repository}

In a repository with no commits yet, **Commit** makes the first one. Its files are everything that `.gitignore` doesn’t leave out, and the step names what is left out. If the remote is empty, **Push** makes its first branch. A pull request needs a branch to go into, so **Open PR** waits for your next ship.

## When a step can’t run {#when-a-step-cant-run}

A greyed step says why, and the steps above it still run. When two steps wait for the same thing, the first says it in full:

* **Push** and **Open PR** on a repository you can only read.
* **Push** and **Open PR** in a repository with no remote.
* **Open PR** on a host other than GitHub and GitLab. The push still goes there.
* **Push** and **Open PR** while your computer can’t reach the host. Commit now, or press **Retry** once the network is back. Retry keeps your commit message.

## When Approve waits {#when-approve-waits}

![The commit step reads .env.test, line 3, looks like a GitHub token, with the buttons Untick This File and Not a Secret.](/assets/docs/shots/use-cases/review-and-ship/ship-secret.webp)

A suspected secret in a commit disables approval until you exclude the file or mark it as not a secret.

If a line looks like a secret, **Approve** stays disabled until you click **Untick This File** or **Not a Secret**.

Files the agent changed after its proposal don’t block approval. The card lists them, and **Take Newer** includes them.

A missing sign-in holds Approve too. The pull request’s row says `needs a GitHub sign-in`: press **Sign In to GitHub…** under the card (**Sign In to GitLab…** for a GitLab repository), or untick the row to commit and push now.

If the sign-in ends while the steps run, the step that stopped has the same button. Once you are signed in, Bento carries on from that step.

If git has no name and email to commit as, fill in the two fields on the commit step and press **Save for Every Repository**.

To ship without asking the agent, press **Ship…** on the bar or `Shift Shift` then type ship: Bento drafts the same steps, also for changes you made yourself.
