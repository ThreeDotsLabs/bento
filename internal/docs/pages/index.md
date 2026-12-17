# How Bento works, and how to work with it

> Set up Bento, run your agents in it, and see what it does at each step: how an agent starts, what it can reach, and where your keys go.

Page: https://bento.threedots.tech/docs/

## Start

Install, sign in with the plan you already pay for, and run your first agent in its own worktree.

* [Install and first run](/docs/start/install/)
* Your first agent, Documentation planned
* Hands-free, a full tutorial, Documentation planned

## Use cases

Real tasks, from the problem on your screen to the card you approve.

* [Clean up finished worktrees in every repo](/docs/use-cases/clean-up-worktrees/)
* Review a 300-file dependency bump, Documentation planned
* [All use cases](/docs/use-cases/)

## How it works

The sandbox, credentials, git, MCP, and the protocol: why we built them this way and where their limits are.

* [The sandbox, and why it is Bento's own](/docs/how-it-works/sandbox/)
* Credentials and tokenized secrets, Documentation planned
* How an agent is started, Documentation planned

## Reference

Every setting, MCP tool and shortcut, generated from Bento's source, so it matches the version you run.

* [Settings](/docs/reference/settings/)
* Bento MCP tools, Documentation planned
* Keyboard shortcuts, Documentation planned

## What engineers check first

The questions we would ask before running agents in a new tool.

* **Where do my API keys and tokens go?**&#x4D;odel keys and MCP sign-ins stay on the Mac: the agent gets a placeholder, and Bento's proxy adds the real key on the way out. Secrets you list for a space are passed in directly.*Credentials · documentation planned*
* [**What can an agent delete?**&#x57;ithout a sandbox, anything you could. In a Docker sandbox, only what Bento mounts: its worktree is writable, git is read-only, and `.git/config` and hooks are never writable.*Sandbox*](/docs/how-it-works/sandbox/)
* **What exactly is my agent started with?**&#x47;et Info (⌘I) lists every flag, variable and MCP server Bento adds, with the reason for each and secrets masked.*Agent start · documentation planned*
* **Is using my Claude or ChatGPT plan here within their terms?**&#x48;ow each harness signs in, where the sign-in is kept, and why.*Model sign-in · documentation planned*
* [**Does Bento send anything about me?**&#x4E;umbers only, listed in Settings › Analytics. One switch, or `DO_NOT_TRACK`, turns it off.*Analytics*](/docs/reference/analytics/)

## Hand these docs to your agent

Every page is also available as plain Markdown, and one file lists them all. Give your agent the URL so it can read the docs without the page layout around them.

* `/llms.txt`an index of every page
* `/llms-full.txt`every page in one file
* `/docs/<page>.md`any page as Markdown
