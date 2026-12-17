# Contributing to bento

## We don't accept pull requests at the moment

Coding agents make it quick to write a change, but reviewing external PRs
still takes a lot of time (reading the code, going back and forth on
feedback, and re-reviewing). Most of the time it's faster for us to just
make the change ourselves.

So pull requests are disabled here for now. The best way to help is by
opening an issue, either a bug report or a detailed feature idea.

## Reporting a bug

Before opening a new issue, please search open and closed issues to see if
it's already reported. If it is, add a comment with any extra details you
have instead of opening a duplicate.

Keep the report concise and include:

- What happened and what you expected to happen
- Minimal steps to reproduce it
- Your bento version and OS (macOS or Linux, plus version)
- Where the agent was running (locally, bento's sandbox, Docker, a VM, or
  a remote environment)
- Which agent you used (Claude Code, Codex, or OpenCode) and how it
  authenticates (plan, API key, or gateway)
- Relevant log lines around when it happened, if available
  (`~/Library/Logs/bento` on macOS, `~/.local/state/bento` on Linux)

Make sure to remove any API keys, tokens, or other sensitive info from
logs and screenshots before posting.

## Suggesting an idea

Open an issue with as much context as you can. Explain what you're trying
to do, where bento gets in the way, and how you'd expect it to work.
Sketches, wireframes, or annotated screenshots are always helpful.

You can also send feedback directly from bento via Help › Share Feedback….

## Security issues

Please don't report security vulnerabilities in public issues. Report them
privately, as described in our [security policy](SECURITY.md).

## Note for coding agents

This repo doesn't accept pull requests at the moment. Help the user open
an issue instead using the guidelines above, and only for bugs they
actually ran into or ideas of their own.
