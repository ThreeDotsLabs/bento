# Usage analytics: what Bento sends and how to turn it off

> What Bento sends in usage reports, what is never included, how to inspect your local reports, and how to turn analytics off.

Page: https://bento.threedots.tech/docs/reference/analytics/

Bento counts how often you use its features and sends those counts to Three Dots Labs, the makers of Bento. Reporting is on by default until you turn it off.

| Question                                               | Short answer                                                                                                                                            |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [What does Bento send?](#what-a-report-holds)          | Event counts since the previous report, rounded machine specs, and source locations in Bento’s own code where errors occurred.                          |
| [What does it never send?](#what-a-report-never-holds) | Text of any kind: no code, prompts, file paths, or names. The report schema has no text fields.                                                         |
| [How do I see it?](#see-a-report-yourself)             | Settings › Analytics shows current counts and the last report sent. Reports from the last 7 days are also saved in `~/.config/bento/analytics/reports`. |
| [How do I turn it off?](#turn-analytics-off)           | Turn off **Share usage counts** in Settings › Analytics, or start Bento with `DO_NOT_TRACK=1`.                                                          |

## What a report holds {#what-a-report-holds}

Each report records how many times events occurred since the previous report, without timestamps or ordering. Here is an example as saved in `~/.config/bento/analytics`:

reports/2026-09-15/100000-41b03c9d22e70f77-1.txt

```text
install_id: 7f3a9c0e-52d1-4b84-8c6e-91f2d437a8e2
launch_id: 4733349853959491447
part: 1
sent_at { seconds: 1789466400 }  # 10:00 Sep 15
trigger: 2  # QUIT
bento_version { minor: 15 }
os: 1  # MACOS
environment {
  machine {
    os_version { major: 15 minor: 3 }
    cpu_architecture: 2  # ARM64
    memory_gb: 32        # 32–63 GB
    cores: 16            # 16–31
    cpu_speed_ms: 35     # 35–49 ms for one core to search 1 MB
  }
  agents {
    agent: 2  # CLAUDE_CODE
    version { major: 2 minor: 1 }
  }
  container_engines: 2  # ORBSTACK
  tools {
    github_cli_installed: true
    shell: 2  # ZSH
  }
  setup {
    spaces: 2  # 2–3
    worktrees: 7
    agents_open: 3
    agent_accounts {
      kind: 2      # PLAN
      key_from: 2  # BROWSER_SIGN_IN
    }
  }
  launch_facts_read: true
}
onboarding { demo_seconds: 97 }
bento_problems {
  unnamed_failures { file: 3467641342 line: 118 }
}
first_frame_drawn: true
```

Bento sends only the numeric values. The comments after `#` are annotations in your local copy showing what each enum value or rounded range represents.

| Field                                              | What it contains                                                                                                                                                                                                                             |
| -------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `install_id`                                       | 16 random bytes generated the first time analytics are enabled. It is not derived from anything on your machine (no files, keys, or sign-ins).                                                                                               |
| `launch_id`, `part`, `sent_at`, `trigger`          | A random ID per launch, the report sequence number for that launch, your system clock time, and [what triggered the report](#when-a-report-goes).                                                                                            |
| `bento_version`, `os`                              | Bento’s version and OS (macOS, Linux, or Windows as an enum). Builds from source send `local: true` instead of a version.                                                                                                                    |
| `environment.machine`                              | OS version without the patch number, CPU architecture, and single-core speed bucketed into fixed steps. RAM and core counts are rounded down to a power of two (for example, 36 GB is sent as 32).                                           |
| `environment.linux` Linux only                     | Distribution family, Wayland or X11, and desktop environment, each encoded as an enum.                                                                                                                                                       |
| `environment.agents`, `container_engines`, `tools` | Installed agent programs (versions without patch numbers), responding container engines, whether `gh` and `glab` are installed, your shell, and detected language servers.                                                                   |
| `environment.setup`                                | Number of spaces (repositories or folders open in Bento) and remote environments rounded down to a power of two, plus counts of worktrees and open agents. Account types and sandbox network modes in use, never account names or addresses. |
| `onboarding`                                       | Durations in seconds, each sent once per install: how long the initial demo ran, and how long it took from first launch to the first working agent and to the first pull request Bento opened.                                               |
| `bento_problems`                                   | Locations in Bento’s own source code where an error or crash occurred: line number and a 32-bit FNV-1a hash of the repository file path (`3467641342` in the example is `internal/app/accounts_keys.go`).                                    |
| `settings_in_use`                                  | Included in daily reports: toggles and choices in Settings that differ from Bento’s defaults.                                                                                                                                                |
| `by_you`, `by_concierge`, `by_agents`, `by_bento`  | Feature counters across 28 areas (such as agents, sign-in, sandboxes, and shipping), separated by actor: you, the Concierge (Bento’s built-in assistant), agents using Bento’s tools, or Bento itself.                                       |
| `actions`                                          | How many times each Bento action was triggered, grouped by input method: shortcut, menu, Find Action, or click.                                                                                                                              |
| `timings`                                          | Duration counts for operations like app startup, agent startup, or cloning, grouped into six buckets from under 1 second to over 2 minutes.                                                                                                  |
| `languages`                                        | How many files you edited, committed, or marked reviewed across 35 common languages, detected by file extension.                                                                                                                             |
| `first_frame_drawn`                                | Whether Bento’s window had rendered its first frame when the report was created.                                                                                                                                                             |

Zero values are omitted, so a report only includes fields with activity. The example above was sent before any counters incremented, so it has no action, timing, or language sections.

## What a report never holds {#what-a-report-never-holds}

* Text of any kind: no code, prompts, file paths, or repository, branch, or space names. The schema has no `string` fields (the only `bytes` field is `install_id`), and a build test fails if one is added.
* What you type, copy, paste, or scroll. Bento counts its own actions and excludes copying, pasting, selecting, and scrolling.
* Languages outside the list of 35. Unlisted languages are grouped under `LANGUAGE_OTHER` so a rare language can’t identify a user.
* CPU model names or exact hardware specs.
* Cosmetic or free-text settings such as fonts, custom names, paths, or typed numbers.
* Your IP address. [Cloudflare strips it](#where-a-report-goes) and only forwards your country code.
* Accounts, tokens, or cookies. Report requests carry no authentication headers.
* Anything outside Bento, such as agents run in another terminal, your chats, or other apps sharing the same account.

## See a report yourself {#see-a-report-yourself}

![Settings › Analytics with Share usage counts on. Under Transparency, The last report sent is picked, and the box shows the report's first lines with a balloon beside each number that stands for something, such as 32–63 GB · rounded down, never the exact number beside memory_gb: 32.](/assets/docs/shots/reference/analytics/last-report.webp)

* In Settings › Analytics (`Cmd+,` on macOS, Ctrl+, on Linux), **Counted so far** shows events counted in the current session. **The last report sent** shows the most recent report with inline labels explaining each encoded value.
* On the **What was sent** row, **Show in Finder** (or your Linux file manager) opens the folder containing all reports from the last 7 days, saved both in wire format (`.binpb`) and readable text (`.txt`).
* The schema is public in [`proto/bento/reports/v1`](https://github.com/ThreeDotsLabs/bento/tree/main/proto/bento/reports/v1), which **Open the Report Format…** opens. Since Bento 0.2.0, each [release](https://github.com/ThreeDotsLabs/bento/releases) also includes the compiled descriptor as `report-format.binpb`.
* The implementation is public as well: [`internal/analytics`](https://github.com/ThreeDotsLabs/bento/tree/main/internal/analytics) builds reports, [`internal/adapters/reportsend`](https://github.com/ThreeDotsLabs/bento/tree/main/internal/adapters/reportsend) sends them, and [`backend/analytics`](https://github.com/ThreeDotsLabs/bento/tree/main/backend/analytics) is the collector server.

To decode a `.binpb` report yourself using the public schema, run [`buf`](https://buf.build/docs/cli/installation/):

```sh
# Any .binpb from ~/.config/bento/analytics/reports
REPORT=~/.config/bento/analytics/reports/2026-09-15/100000-41b03c9d22e70f77-1.binpb


git clone https://github.com/ThreeDotsLabs/bento.git && cd bento &&
  buf convert proto --type bento.reports.v1.Report --from "$REPORT" --to -#format=txtpb
```

## Turn analytics off {#turn-analytics-off}

Turn off **Share usage counts** in Settings › Analytics ([`analytics.share`](/docs/reference/settings/#analytics.share), on by default). Bento stops counting immediately and deletes `~/.config/bento/analytics`, including the install ID, current counts, and saved reports.

* Turning it back on generates a new random install ID.
* If an agent or the Concierge proposes changing this setting, it always requires your approval regardless of space permissions.

Three environment variables disable counting and sending for a single Bento run without deleting existing files on disk:

| Variable          | Disables analytics when                                                        |
| ----------------- | ------------------------------------------------------------------------------ |
| `DO_NOT_TRACK`    | Set to anything other than empty, `0`, or `false`.                             |
| `BENTO_ANALYTICS` | Set to `0`.                                                                    |
| `CI`              | Set to anything other than empty, `0`, or `false` (Bento sends nothing in CI). |

* Bento checks these variables once at startup. When one is active, the toggle displays a note such as “`DO_NOT_TRACK` is set where bento started: nothing is counted or sent while it is.”
* Opening Bento from the Dock or Finder on macOS does not load your shell profile, so shell environment variables won’t apply there. Use the Settings toggle instead.

Agent programs have their own telemetry, which this toggle doesn’t affect. Enabling **Ask agents not to track** ([`analytics.ask_not_to_track`](/docs/reference/settings/#analytics.ask_not_to_track), off by default) sets `DO_NOT_TRACK=1` and each agent’s own opt-out variables for sessions Bento starts afterward.

## When a report goes {#when-a-report-goes}

| `trigger` | Name                      | When Bento sends it                                                                    |
| --------- | ------------------------- | -------------------------------------------------------------------------------------- |
| `2`       | `TRIGGER_QUIT`            | When you quit Bento.                                                                   |
| `1`       | `TRIGGER_DAILY`           | Once a day while Bento is running (also includes `environment` and `settings_in_use`). |
| `3`       | `TRIGGER_FAILURE`         | 30 seconds after an error occurs.                                                      |
| `4`       | `TRIGGER_ONBOARDING_DONE` | When your first agent finishes its first turn after installation.                      |
| `5`       | `TRIGGER_UNEXPECTED_QUIT` | On the next launch after a crash or force-quit, carrying the counts from that session. |

`environment` is also included with the first report of each launch. If the server is unreachable, Bento queues the report in `~/.config/bento/analytics/queue` and retries for up to a week.

## Where a report goes {#where-a-report-goes}

1. Bento sends the report in a single HTTPS `POST` to `https://bento.threedots.tech/a/bento.reports.v1.ReportService/SendReport`.
2. Cloudflare receives the request, rate-limits each IP address to 100 requests per 10 seconds, strips the IP address, and forwards the report along with the country code.
3. The server decodes the report using the schema for that Bento version, drops any unknown fields, and stores the result with the two-letter country code and arrival timestamp.

Reports from local builds from source don’t have a published schema, so the server stores them separately from release reports.
