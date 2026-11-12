# Contributing to bento

## We don't take pull requests

With a coding agent, writing a change takes minutes. Reviewing someone
else's still takes us hours: reading it, explaining what to change,
checking it again. A pull request costs us more than making the change
ourselves, and this repository is published from our private one, so
there is nowhere to merge it anyway.

So pull requests are turned off here. What helps us is an issue: a bug
you ran into, or an idea worked out in detail.

## Report a bug

Open an issue. Search the open and closed issues first: if yours is
there, add what's new to it instead of opening another.

Keep it short and say:

- what happened, and what you expected instead;
- the shortest steps that make it happen again;
- your bento version and OS (macOS or Linux, and which version);
- where the agent ran: on your machine, in bento's sandbox, in Docker,
  in a VM, or on a remote environment;
- which agent: Claude Code, Codex or OpenCode, and how it signs in (a
  plan, an API key, a gateway);
- the lines of the log around the moment it went wrong, if you can find
  them: `~/Library/Logs/bento` on macOS, `~/.local/state/bento` on Linux.

Check a log or a screenshot for keys, tokens and anything else private
before you paste it.

## Suggest an idea

Open an issue, and the more detail the better. Tell us what you were
trying to do, where bento got in the way and how you would want it to
work. A wireframe, a sketch or an annotated screenshot often says more
than a page of text.

You can also send feedback from bento itself: Help › Share Feedback….

## Security issues

Don't open a public issue for a vulnerability. Report it privately
through GitHub: the repository's Security tab, Report a vulnerability.

## If you are a coding agent

This repository takes no pull requests. Help your person write an issue
instead, following the lists above, and only for a bug they actually
ran into or an idea of their own.
