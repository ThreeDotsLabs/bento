# Security policy

> How to report a vulnerability in Bento, how disclosure works, and what is not a vulnerability.

Page: https://bento.threedots.tech/docs/reference/security-policy/

## Reporting a vulnerability {#reporting-a-vulnerability}

Please report security issues privately instead of opening a public issue: on this repository’s **Security** tab, click **Report a vulnerability**. If you’d rather not use GitHub, email <contact@threedotslabs.com>; we track those reports in GitHub too.

Please include:

* your Bento version, or the git commit if you built it from source;
* where the agent was running (no sandbox, Mac sandbox, Docker, Private VM, or a remote environment) and your OS (macOS or Linux);
* which agent you used (Claude Code, Codex, or OpenCode) and the account type, if relevant;
* steps to reproduce the issue, and what you expected to happen instead.

We will confirm we received your report within 3 working days and send an initial assessment within 10 working days. We will keep you updated until the issue is fixed.

From 0.2.0 on, releases are built and signed only by this repository’s release workflow, never on someone’s machine. A Bento download from anywhere other than this repository’s releases or our Homebrew tap, or one whose signature doesn’t check out, isn’t ours: please report it like a vulnerability. [VERIFYING.md](/docs/reference/verifying-a-release/) says how to check a download.

## Disclosure {#disclosure}

Please keep the details private until a fix is released, or for 90 days from your report, whichever comes first. If we need more time, we will let you know why and agree on a new date with you. Once the fix is out, we are happy to credit you in the release notes if you want to be named.

## Supported versions {#supported-versions}

Fixes go into the latest release. If you build from source, that means the `main` branch.

## What is not a vulnerability {#what-is-not-a-vulnerability}

[THREAT-MODEL.md](/docs/how-it-works/threat-model/) explains what Bento protects against and what it doesn’t. The following are expected behavior, not vulnerabilities we can fix:

* anything an agent without a sandbox does, since it runs as your user;
* anything a repository you marked as Trusted does through its `space.yml`;
* anything another program running as your user can do, or anything root can do on a remote host;
* escapes from the macOS sandbox, Docker, or the hypervisor itself. Please report those directly to their maintainers.

## Safe harbour {#safe-harbour}

We won’t take legal action against security research done in good faith under this policy. That means testing only on your own machines and accounts, not touching other people’s data, and reporting issues to us before publishing them.
