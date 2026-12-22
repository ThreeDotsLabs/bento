# Usage analytics: what Bento sends and how to turn it off

> What does Bento send to the people who make it? Here is every part of a usage report with an example, what a report never holds, where to read your own reports, and the switch and variables that turn them off.

Page: https://bento.threedots.tech/docs/reference/analytics/

Bento counts how many times you use each of its parts and sends the counts to Three Dots Labs, who make Bento. Sending is on until you turn it off.

| Question                                               | Short answer                                                                                                                                                         |
| ------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [What does Bento send?](#what-a-report-holds)          | How many times each thing happened in Bento since the previous report, facts about the computer rounded down, and places in Bento’s own code where something failed. |
| [What does it never send?](#what-a-report-never-holds) | Text: code, prompts, file paths, names. The report format has no field that can hold text.                                                                           |
| [How do I see it?](#see-a-report-yourself)             | Settings › Analytics shows what Bento has counted so far and the last report. Every report of the last 7 days is a text file in `~/.config/bento/analytics/reports`. |
| [How do I turn it off?](#turn-analytics-off)           | Switch off **Share usage counts** in Settings › Analytics, or start Bento with `DO_NOT_TRACK=1`.                                                                     |

## What a report holds {#what-a-report-holds}

A report says how many times each thing happened since the report before, never in what order. This is one as Bento keeps it in `~/.config/bento/analytics`.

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

Bento sends the numbers alone. The words after `#` are notes in your copy: the name a number stands for, or the range a rounded number covers.

| Part of the report                                 | What it holds                                                                                                                                                                                                                                                 |
| -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `install_id`                                       | 16 random bytes that Bento makes the first time sharing is on. Nothing from your computer goes into them: no file, key or sign-in.                                                                                                                            |
| `launch_id`, `part`, `sent_at`, `trigger`          | A random number made at each launch, the report’s number within that launch, your computer’s clock, and [why the report went](#when-a-report-goes).                                                                                                           |
| `bento_version`, `os`                              | Bento’s version, and macOS, Linux or Windows as a number. A build from source sends `local: true` in place of a version.                                                                                                                                      |
| `environment.machine`                              | The system’s version without its patch number, the CPU’s architecture, and one core’s speed as a step of a fixed series. Memory and cores go rounded down to a power of two: 36 GB is sent as 32.                                                             |
| `environment.linux` Linux only                     | The distribution’s family, Wayland or X11, and the desktop, each as a number from a fixed list.                                                                                                                                                               |
| `environment.agents`, `container_engines`, `tools` | The agent programs installed, with versions without the patch number, and the container engines that answer. Whether `gh` and `glab` are installed, your shell, and the language servers Bento looked for.                                                    |
| `environment.setup`                                | How many spaces (the repositories and folders open in Bento) and remote environments you have, rounded down to a power of two, and how many worktrees and open agents. The kinds of agent account and sandbox network in use, never which account or address. |
| `onboarding`                                       | Two times in seconds, sent once per install: how long the first demo ran, and how long the install took from its first launch to its first working agent.                                                                                                     |
| `bento_problems`                                   | Places in Bento’s own source code where something failed or crashed: a line, and the file as FNV-1a (32 bits) of its path in Bento’s repository. `3467641342` in the example is `internal/app/accounts_keys.go`.                                              |
| `settings_in_use`                                  | In the daily report: the switches and choices in Settings that change how Bento works, each only where it differs from Bento’s default.                                                                                                                       |
| `by_you`, `by_concierge`, `by_agents`, `by_bento`  | Counters in 26 areas such as agents, sign-in, sandboxes and shipping. Bento keeps them apart by who did the thing: you, the Concierge (Bento’s own assistant), agents in tabs through Bento’s tools, or Bento itself.                                         |
| `actions`                                          | How many times you ran each of Bento’s actions, by the way you reached it: shortcut, menu, Find Action or click.                                                                                                                                              |
| `timings`                                          | How long things such as an app start, an agent start or a clone took, as counts in six buckets from under one second to over two minutes.                                                                                                                     |
| `languages`                                        | How many files you edited, committed or marked reviewed in each of 35 common languages. Bento tells the language from the file’s name and sends the count.                                                                                                    |
| `first_frame_drawn`                                | Whether Bento’s window had drawn when the report was made.                                                                                                                                                                                                    |

Bento leaves out every zero, so a report lists only what happened. The example went before anything was counted, which is why it has no counters, actions, timings or languages.

## What a report never holds {#what-a-report-never-holds}

* Text of any kind: code, prompts, file paths, or the names of repositories, branches and spaces. The format has no `string` field, its only `bytes` field is `install_id`, and a test in Bento’s build fails when someone adds one.
* What you type, copy, paste or scroll. Bento counts its own actions and leaves copying, pasting, selecting and scrolling out of them.
* A language outside the list of 35. Bento counts that file as `LANGUAGE_OTHER`, because a rare language could say who sent the report.
* The chip’s name, or an exact size of the computer.
* A setting that is a look, a name, a path or a number you typed, such as a font.
* Your IP address. [It stops at Cloudflare](#where-a-report-goes), which passes on the country.
* An account, a token or a cookie. The request that carries a report has none.
* How you use anything outside Bento: an agent you run in another terminal, your chats, or other apps on the same account.

## See a report yourself {#see-a-report-yourself}

![Settings › Analytics with Share usage counts on. Under Transparency, The last report sent is picked, and the box shows the report's first lines with a balloon beside each number that stands for something, such as 32–63 GB · rounded down, never the exact number beside memory_gb: 32.](/assets/docs/shots/reference/analytics/last-report.webp)

* In Settings › Analytics (`Cmd+,` opens Settings, Ctrl+, on Linux), **Counted so far** shows what Bento has counted since it started. **The last report sent** shows the last report, and a balloon beside a number says what it stands for.
* On the row **What was sent**, **Show in Finder** opens the folder with every report of the last 7 days (on Linux the button names your file manager). Each report is there as it was sent (`.binpb`) and as text (`.txt`).
* The format is the public protobuf schema [`proto/bento/reports/v1`](https://github.com/ThreeDotsLabs/bento/tree/main/proto/bento/reports/v1), which **Open the Report Format…** opens. Since Bento 0.2.0, each [release](https://github.com/ThreeDotsLabs/bento/releases) also carries it compiled, as `report-format.binpb`.
* The code is public too: [`internal/analytics`](https://github.com/ThreeDotsLabs/bento/tree/main/internal/analytics) counts and builds a report, [`internal/adapters/reportsend`](https://github.com/ThreeDotsLabs/bento/tree/main/internal/adapters/reportsend) sends it, and [`backend/analytics`](https://github.com/ThreeDotsLabs/bento/tree/main/backend/analytics) is the server.

To decode a report with the public schema yourself, run [`buf`](https://buf.build/docs/cli/installation/) on a `.binpb` from that folder:

```sh
# Any .binpb from ~/.config/bento/analytics/reports
REPORT=~/.config/bento/analytics/reports/2026-09-15/100000-41b03c9d22e70f77-1.binpb


git clone https://github.com/ThreeDotsLabs/bento.git && cd bento &&
  buf convert proto --type bento.reports.v1.Report --from "$REPORT" --to -#format=txtpb
```

## Turn analytics off {#turn-analytics-off}

Switch off **Share usage counts** in Settings › Analytics ([`analytics.share`](/docs/reference/settings/#analytics.share), on by default). Bento stops counting at once and deletes `~/.config/bento/analytics`: the install id, the counts and the stored reports.

* Switching it on again makes a new install id.
* When an agent or the Concierge proposes a change to this switch, the change waits for your approval, whatever the space allows.

Three environment variables turn counting and sending off for one run of Bento, whatever the switch says. They delete nothing that is already on disk.

| Variable          | Off when it is                                                          |
| ----------------- | ----------------------------------------------------------------------- |
| `DO_NOT_TRACK`    | Anything but empty, `0` or `false`.                                     |
| `BENTO_ANALYTICS` | `0`.                                                                    |
| `CI`              | Anything but empty, `0` or `false`: Bento sends nothing on CI machines. |

* Bento reads them once, as it starts. The switch’s row then names the variable: “`DO_NOT_TRACK` is set where bento started: nothing is counted or sent while it is.”
* A Bento opened from the Dock or Finder on macOS doesn’t start in your shell, so a variable your shell profile exports doesn’t reach it. Use the switch there.

The agent programs send their own telemetry, and this switch doesn’t change that. **Ask agents not to track** ([`analytics.ask_not_to_track`](/docs/reference/settings/#analytics.ask_not_to_track), off by default) sets `DO_NOT_TRACK=1` and the agents’ own opt-outs for the sessions Bento starts afterwards.

## When a report goes {#when-a-report-goes}

| `trigger` | Its name                  | Bento makes the report                                                                      |
| --------- | ------------------------- | ------------------------------------------------------------------------------------------- |
| `2`       | `TRIGGER_QUIT`            | When you quit Bento.                                                                        |
| `1`       | `TRIGGER_DAILY`           | Once a day while Bento runs. It also carries `environment` and `settings_in_use`.           |
| `3`       | `TRIGGER_FAILURE`         | Half a minute after something failed.                                                       |
| `4`       | `TRIGGER_ONBOARDING_DONE` | When the install’s first agent finishes its first turn.                                     |
| `5`       | `TRIGGER_UNEXPECTED_QUIT` | At the next start after Bento crashed or was force-quit, with what that launch had counted. |

`environment` also goes with the first report of each launch. When the server can’t take a report, Bento keeps it in `~/.config/bento/analytics/queue` and tries again for a week.

## Where a report goes {#where-a-report-goes}

1. Bento sends the report in one HTTPS `POST` to `https://bento.threedots.tech/a/bento.reports.v1.ReportService/SendReport`.
2. Cloudflare receives the request, limits each IP address to 100 requests in 10 seconds, and passes the report on with the country it saw and without the address.
3. The server reads the report with the format of the Bento version that sent it, drops every field that format doesn’t name, and stores the rest with the two letters of your country and the time the report arrived.

A report from a build from source has no published format, so the server stores it as sent, apart from the reports of releases.
