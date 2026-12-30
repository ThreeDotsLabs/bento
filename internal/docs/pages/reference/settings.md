# App settings

> Look up any Bento setting by key, including its allowed values, default, and when changes take effect. Agents use the same keys to propose changes.

Page: https://bento.threedots.tech/docs/reference/settings/

Bento stores these settings locally in `~/.config/bento/state.json`. You can change them in Settings (`Cmd+,` on macOS, `Ctrl+,` on Linux). Per-space settings are documented in [space.yml](/docs/reference/space-yml/).

## General {#general}

### `appearance` {#appearance}

* one of 3, default `auto`
* Settings › General › **Appearance**

Light or dark, or as macOS is.

* `auto`
* `light`
* `dark`

- Reaches: At once

### `interface.font` {#interface.font}

* one of 2, default `Inter`
* Settings › General › **Interface font**

Typeface for menus, tabs, and dialogs; empty for the default (Inter).

* `Inter`
* `IBM Plex Sans`

- Reaches: At once

### `interface.zoom` {#interface.zoom}

* one of 11, default `100`
* Settings › General › **Interface zoom**

Scale of the whole window, in percent.

* `60`. In the app: 60%
* `70`. In the app: 70%
* `80`. In the app: 80%
* `90`. In the app: 90%
* `100`. In the app: 100%
* `110`. In the app: 110%
* `120`. In the app: 120%
* `130`. In the app: 130%
* `140`. In the app: 140%
* `150`. In the app: 150%
* `160`. In the app: 160%

- Reaches: At once

### `interface.share_feedback` {#interface.share_feedback}

* on or off, default on
* Settings › General › **Share Feedback in the title bar**

The megaphone button in the title bar. Off hides the icon; Help › Share Feedback… (on a Mac) and Search still open it.

* Reaches: At once

### `interface.sidebar.spaces` {#interface.sidebar.spaces}

* on or off, default on
* Settings › General › In the sidebars › **Spaces in the sidebar**

Off takes the Spaces window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.agents` {#interface.sidebar.agents}

* on or off, default on
* Settings › General › In the sidebars › **Agents in the sidebar**

Off takes the Agents window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.commit` {#interface.sidebar.commit}

* on or off, default on
* Settings › General › In the sidebars › **Commit in the sidebar**

Off takes the Commit window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.branch` {#interface.sidebar.branch}

* on or off, default on
* Settings › General › In the sidebars › **Branch in the sidebar**

Off takes the Branch window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.pulls` {#interface.sidebar.pulls}

* on or off, default on
* Settings › General › In the sidebars › **Pull Requests in the sidebar**

Off takes the Pull Requests window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.terminal` {#interface.sidebar.terminal}

* on or off, default on
* Settings › General › In the sidebars › **Terminal in the sidebar**

Off takes the Terminal window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.files` {#interface.sidebar.files}

* on or off, default on
* Settings › General › In the sidebars › **Worktree in the sidebar**

Off takes the Worktree window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.concierge` {#interface.sidebar.concierge}

* on or off, default on
* Settings › General › In the sidebars › **Concierge in the sidebar**

Off takes the Concierge window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.compose` {#interface.sidebar.compose}

* on or off, default on
* Settings › General › In the sidebars › **Compose in the sidebar**

Off takes the Compose window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `interface.sidebar.find-window` {#interface.sidebar.find-window}

* on or off, default on
* Settings › General › In the sidebars › **Find in the sidebar**

Off takes the Find window's button off its strip while the window is closed; its key, Search and agents' tools still open it.

* Reaches: At once

### `tabs.close_grace` {#tabs.close_grace}

* one of 4, default `10`
* Settings › General › **Keep a closed tab's process**

Keeps the process alive so Undo restores the tab; Off kills it at once.

* `off`
* `10`. In the app: 10 s
* `60`. In the app: 1 min
* `300`. In the app: 5 min

- Reaches: At once

### `tabs.close_on_clean_exit` {#tabs.close_on_clean_exit}

* on or off, default on
* Settings › General › **Close a tab when its program exits cleanly**

Programs ending without an error (/exit, Ctrl-D, exit) close their tab.

* Reaches: At once

### `tabs.shell_titles` {#tabs.shell_titles}

* on or off, default off
* Settings › General › **Name shell tabs after the shell**

Keep the shell's name (zsh) instead of the running command's.

* Reaches: At once

## Agents {#agents}

### `agents.sort` {#agents.sort}

* one of 2, default `recent`
* Settings › Agents › **Sort agents by**

Order in the Agents panel: recent activity or space and tab order.

* `recent`. In the app: Recent activity
* `space`. In the app: Space order

- Reaches: At once

### `agents.grouped` {#agents.grouped}

* on or off, default on
* Settings › Agents › **Group agents by space**

- Reaches: At once

### `agents.hide_idle` {#agents.hide_idle}

* on or off, default off
* Settings › Agents › **Hide idle agents**

Moves them under Hidden (the open agent stays visible).

* Reaches: At once

### `agents.hide_asleep` {#agents.hide_asleep}

* on or off, default off
* Settings › Agents › **Hide asleep agents**

Moves asleep agents under Hidden even when idle agents are shown (the open agent stays visible).

* Reaches: At once

### `agents.hide_idle_day` {#agents.hide_idle_day}

* on or off, default off
* Settings › Agents › **Hide agents idle for over a day**

Moves agents idle for over a day under Hidden even when idle agents are shown (the open agent stays visible).

* Reaches: At once

### `agents.hide_working` {#agents.hide_working}

* on or off, default off
* Settings › Agents › **Hide working agents**

Moves them under Hidden (the open agent stays visible).

* Reaches: At once

### `agents.sleep_after` {#agents.sleep_after}

* one of 5, default `4h`
* Settings › Agents › **Idle agents sleep after**

Stop idle background agents to save memory when many are running; typing or sending a prompt resumes them.

Keeps the most recent agents awake (a third of the Mac's RAM in GB, at least 4), unless macOS says memory is short; Never disables sleep.

* `never`
* `30m`. In the app: 30 minutes
* `1h`. In the app: 1 hour
* `4h`. In the app: 4 hours
* `24h`. In the app: 1 day

- Reaches: At once

### `restart.working_agent` {#restart.working_agent}

* one of 3, default `mark`
* Settings › Agents › **A working agent**

What happens on relaunch to agents that were still working when bento quit.

* `mark`. In the app: Waits, marked Interrupted
* `resume` (looser). In the app: Is resumed at once
* `idle`. In the app: Comes back idle

- Reaches: At bento's next start

### `restart.resume_prompt` {#restart.resume_prompt}

* text
* Settings › Agents › **Resume prompt**

Text sent to a resumed agent's session.

Empty uses the default, which notes that a restart interrupted the turn and asks to continue or repeat what was waiting.

Default: `A restart cut your turn off: go on where you stopped. If you were waiting on me, ask again.`

* Reaches: At bento's next start

### `tabs.stop_working_agent` {#tabs.stop_working_agent}

* on or off, default off
* Settings › Agents › **Stop a working agent when its tab closes**

Sends Esc when closing a working agent's tab; off, it keeps running until the grace period ends.

* Reaches: At once

### `tabs.agent_titles` {#tabs.agent_titles}

* on or off, default off
* Settings › Agents › **Name agent tabs after the agent**

Keep the agent's name (claude, codex) instead of the session title.

* Reaches: At once

### `overview.send_pause` {#overview.send_pause}

* one of 11, default `2`
* Settings › Agents › **Card stays after a send**

Seconds the Overview card remains visible after sending a prompt.

* `0`. In the app: 0 s
* `0.5`. In the app: 0.5 s
* `1`. In the app: 1 s
* `1.5`. In the app: 1.5 s
* `2`. In the app: 2 s
* `2.5`. In the app: 2.5 s
* `3`. In the app: 3 s
* `3.5`. In the app: 3.5 s
* `4`. In the app: 4 s
* `4.5`. In the app: 4.5 s
* `5`. In the app: 5 s

- Reaches: At once

### `overview.working_pause` {#overview.working_pause}

* one of 11, default `4`
* Settings › Agents › **After a send to a working agent**

Seconds the Overview card stays after sending to a working agent.

Claude queues prompts sent while it works.

* `0`. In the app: 0 s
* `0.5`. In the app: 0.5 s
* `1`. In the app: 1 s
* `1.5`. In the app: 1.5 s
* `2`. In the app: 2 s
* `2.5`. In the app: 2.5 s
* `3`. In the app: 3 s
* `3.5`. In the app: 3.5 s
* `4`. In the app: 4 s
* `4.5`. In the app: 4.5 s
* `5`. In the app: 5 s

- Reaches: At once

### `computer.keep_awake` {#computer.keep_awake}

* on or off, default off
* Settings › Agents › This Mac › **Keep this Mac awake while agents work**

The display can still turn off and lock. Quitting Bento ends it.

Holds off the computer's idle sleep while an agent that runs on it works or left a command running, on power. Agents on a remote environment never count.

* Reaches: At once
* Always asks you before an agent's change

### `computer.awake_on_battery` {#computer.awake_on_battery}

* on or off, default off
* Settings › Agents › This Mac › **On battery too**

Until the battery is down to 20%.

Only while computer.keep_awake is on. It covers the closed lid too.

* Reaches: At once
* Always asks you before an agent's change

### `computer.awake_lid_closed` {#computer.awake_lid_closed}

* on or off, default on
* Settings › Agents › This Mac › **Also with the lid closed**

Only while computer.keep_awake is on: on power, and on battery where computer.awake_on_battery is on.

* Reaches: At once
* Always asks you before an agent's change

### `computer.awake_while_waiting` {#computer.awake_while_waiting}

* on or off, default off
* Settings › Agents › This Mac › **Also while an agent waits for you**

Only while computer.keep_awake is on. Off, an agent that waits for a permission, a question or a card doesn't keep the computer awake; a command it left running does.

* Reaches: At once
* Always asks you before an agent's change

### `computer.keep_display_on` {#computer.keep_display_on}

* on or off, default off
* Settings › Agents › This Mac › **Keep the display on too**

For when a locked screen stops an agent, like a password manager that locks its SSH agent. The screen won't lock by itself then.

Only while computer.keep_awake is on.

* Reaches: At once
* Always asks you before an agent's change

## Notifications {#notifications}

### `notifications.sound` {#notifications.sound}

* on or off, default on
* Settings › Notifications › **Play a sound**

When a background agent finishes or needs input.

* Reaches: At once

### `notifications.dock_badge` {#notifications.dock_badge}

* on or off, default on
* Settings › Notifications › **Show the count on the Dock icon**

- Reaches: At once

### `notifications.notice` {#notifications.notice}

* on or off, default on
* Settings › Notifications › **Show a notice in the window**

Shown top right while bento is in front when a background agent finishes or needs input.

* Reaches: At once

### `notifications.pulse` {#notifications.pulse}

* on or off, default on
* Settings › Notifications › **Pulse the agent's status dot**

Pulses briefly when an agent finishes or needs input (disabled by Reduce motion).

* Reaches: At once

### `notifications.toast` {#notifications.toast}

* on or off, default on
* Settings › Notifications › **Show a system notification**

Shown as a system notification when bento is in the background and a background agent finishes or needs input.

* Reaches: At once

### `notifications.muted-until` {#notifications.muted-until}

* one of 6, default `off`
* Settings › Notifications › **Mute**

Holds sounds, notices, and system notifications; missed items wait in the bell.

Values: off, 30m, 1h, 2h, tomorrow (08:00), no-end, or an RFC 3339 timestamp (e.g. 2026-11-15T08:00:00+01:00). Reads back as the end time while active.

* `off`. In the app: Not muted
* `30m`. In the app: For 30 Minutes
* `1h`. In the app: For 1 Hour
* `2h`. In the app: For 2 Hours
* `tomorrow`. In the app: Until Tomorrow
* `no-end`. In the app: Until I Turn It Back On

- Reaches: At once

### `notifications.sound_needs_you` {#notifications.sound_needs_you}

* a file, default empty
* Settings › Notifications › **Needs you sound**

Audio file played when an agent needs you; empty for the built-in.

* Reaches: At once

### `notifications.sound_finished` {#notifications.sound_finished}

* a file, default empty
* Settings › Notifications › **Finished sound**

Audio file played when an agent finishes; empty for the built-in.

* Reaches: At once

### `notifications.sound_concierge` {#notifications.sound_concierge}

* a file, default empty
* Settings › Notifications › **Concierge sound**

Audio file played when the Concierge writes; empty for the built-in.

* Reaches: At once

### `notifications.sound_pull_requests` {#notifications.sound_pull_requests}

* a file, default empty
* Settings › Notifications › **Pull request sound**

Audio file played for pull request updates; empty for the built-in.

* Reaches: At once

## Keymap {#keymap}

### `keymap.preset` {#keymap.preset}

* one of 2, default `JetBrains`
* Settings › Keymap › **Keymap preset**

Base keymap. Switching resets your custom shortcut changes.

* `JetBrains`
* `Prefix`

- Reaches: At once

### `keymap.keys_as` {#keymap.keys_as}

* one of 2, default `words`
* Settings › Keymap › **Show keys as**

Shortcuts as words, such as Ctrl+4 or Shift+Cmd+T, or as the keyboard's symbols. Linux and Windows write words either way.

* `words`
* `symbols`

- Reaches: At once

### `keymap.key_tips` {#keymap.key_tips}

* on or off, default on
* Settings › Keymap › **Key tips**

After you do something by hand five times, bento shows its shortcut.

* Reaches: At once

### `keymap.held_keys` {#keymap.held_keys}

* on or off, default on
* Settings › Keymap › **Keys while ⌘ is held**

Hold ⌘ for half a second to show shortcuts on buttons.

* Reaches: At once

### `keymap.shortcuts.*` {#keymap.shortcuts.*}

* a shortcut, default not set
* Settings › Keymap › **Shortcut**

Key is keymap.shortcuts.\<action_id> (e.g. keymap.shortcuts.space.new). Value: chord like cmd+shift+t, empty for none, or "default" for the preset.

* Reaches: At once

## Terminal {#terminal}

### `terminal.block_agent_escape` {#terminal.block_agent_escape}

* on or off, default off
* Settings › Terminal › **Block Esc in agent terminals**

- Reaches: At once

### `terminal.font` {#terminal.font}

* one of 2, default `Source Code Pro`
* Settings › Terminal › **Font**

Terminal typeface; empty for the default (Source Code Pro).

* `Source Code Pro`
* `JetBrains Mono`

- Reaches: At once

### `terminal.font_size` {#terminal.font_size}

* a number, 8 to 32, default empty
* Settings › Terminal › **Size (points)**

Terminal text size in points (8–32); empty for the default.

* Reaches: At once

### `terminal.weight` {#terminal.weight}

* one of 3, default `Regular`
* Settings › Terminal › **Weight**

Terminal font weight preset; empty for the default (Regular).

* `Light`
* `Regular`
* `Medium`

- Reaches: At once

### `terminal.thickness` {#terminal.thickness}

* one of 7, default `0`
* Settings › Terminal › **Thickness**

Each step makes the strokes a tenth heavier or lighter. 0 is the default.

* `-3`. In the app: −3
* `-2`. In the app: −2
* `-1`. In the app: −1
* `0`
* `1`. In the app: +1
* `2`. In the app: +2
* `3`. In the app: +3

- Reaches: At once

### `terminal.colours` {#terminal.colours}

* one of 2, default `match`
* Settings › Terminal › **Colours**

Background colour reported to programs: match the window or always dark.

* `match`. In the app: Match appearance
* `dark`. In the app: Always dark

- Reaches: At once

### `terminal.copy_on_select` {#terminal.copy_on_select}

* on or off, default on
* Settings › Terminal › **Copy what I select**

- Reaches: At once

### `terminal.secure_prompts` {#terminal.secure_prompts}

* on or off, default on, looser when off
* Settings › Terminal › **Turn on secure input at password prompts**

Blocks other apps from reading password prompts (sudo, ssh). macOS only.

* Reaches: At once

### `terminal.secure_keyboard_entry` {#terminal.secure_keyboard_entry}

* on or off, default off
* Settings › Terminal › **Secure Keyboard Entry**

Block other apps from reading keystrokes while bento is focused (may break text expanders and auto-type). macOS only.

* Reaches: At once

### `terminal.shell_integration` {#terminal.shell_integration}

* on or off, default on
* Settings › Terminal › **Say how a long shell command ended**

Uses bento's shell startup file to report exit codes of long commands (zsh, bash, fish).

* Reaches: Shells opened after the change

### `terminal.typed_agents` {#terminal.typed_agents}

* one of 2, default `agents`
* Settings › Terminal › **claude, codex and opencode you type in a shell tab**

Run typed agent commands as bento agent tabs (with hooks, tools, and space account) or plainly as typed.

"Start as bento's agents" converts the shell tab into an agent tab until it exits, with session tracking and effort.

* `agents`. In the app: Start as bento's agents
* `typed`. In the app: Start as typed

- Reaches: At once

### `terminal.offer_rerun` {#terminal.offer_rerun}

* on or off, default on
* Settings › Terminal › **Offer to run again what a shell tab was running**

A reopened shell tab offers its command again; nothing runs by itself.

* Reaches: At bento's next start

## Editor {#editor}

### `editor.open_in` {#editor.open_in}

* one of 2, default `preview`
* Settings › Editor › **Open files in**

Preview tab (reused by the next file) or a separate tab.

* `preview`. In the app: Preview tab
* `new_tab`. In the app: New tab

- Reaches: At once

### `editor.autosave` {#editor.autosave}

* one of 5, default `default`
* Settings › Editor › **Autosave**

When the editor saves automatically.

* `default`. In the app: On app or tab switch, idle, close, commit
* `delay`. In the app: After delay (1 s)
* `focus`. In the app: On focus change
* `window`. In the app: On window change
* `off`

- Reaches: At once

### `editor.hide_unsaved_dot` {#editor.hide_unsaved_dot}

* on or off, default off
* Settings › Editor › **Hide the unsaved dot on tabs**

- Reaches: At once

### `editor.font_size` {#editor.font_size}

* a number, default empty
* Settings › Editor › **Font size (points)**

Empty follows Diff font size.

Range 8–32 points.

* Reaches: At once

### `editor.weight` {#editor.weight}

* one of 3, default `Regular`
* Settings › Editor › **Weight**

Editor font weight preset.

* `Light`
* `Regular`
* `Medium`

- Reaches: At once

### `editor.soft_wrap` {#editor.soft_wrap}

* one of 3, default `matching`
* Settings › Editor › **Soft wrap**

Which files wrap long lines: off, matching patterns, or all.

* `off`
* `matching`. In the app: Files matching
* `all`. In the app: All files

- Reaches: At once

### `editor.wrap_patterns` {#editor.wrap_patterns}

* text, default `*.md; *.markdown; *.txt; *.rst; *.adoc`
* Settings › Editor › **Files matching**

Filename patterns separated by semicolons.

* Reaches: At once

### `editor.wrap_indent` {#editor.wrap_indent}

* on or off, default on
* Settings › Editor › **Indent wrapped rows under the text**

- Reaches: At once

### `editor.word_count` {#editor.word_count}

* on or off, default on
* Settings › Editor › **Show the word count of Markdown and text files**

Shown in the status bar for the file and selection.

* Reaches: At once

### `markdown.opens_in` {#markdown.opens_in}

* one of 4, default `rendered`
* Settings › Editor › **Opens in**

Default layout for Markdown files: rendered (read-only), live (edited as rendered), split, or source.

* `rendered`
* `live`
* `split`
* `source`

- Reaches: At once

### `markdown.face` {#markdown.face}

* one of 3, default `quiet`
* Settings › Editor › **Rendered text**

Typeface for rendered Markdown: Quiet (UI font), Book (Literata serif), or Writer (IBM Plex).

Writer pairs IBM Plex Sans with IBM Plex Mono and flat headings.

* `quiet`
* `book`
* `writer`

- Reaches: At once

### `markdown.size` {#markdown.size}

* text, default `auto`
* Settings › Editor › **Size of Rendered text (pixels)**

auto follows the display, auto+1/auto-1 adjusts it, or type 12–32 px.

auto is 16 px on a laptop and 18 px on a large display; fixed sizes accept 12–32.

* Reaches: At once

### `markdown.width` {#markdown.width}

* one of 4, default `medium`
* Settings › Editor › **Line width**

Narrow (\~72 chars), Medium (80), Wide (93), or Full (pane width).

* `narrow`
* `medium`
* `wide`
* `full`

- Reaches: At once

### `markdown.outline` {#markdown.outline}

* on or off, default on
* Settings › Editor › **Show the outline**

Shown beside the document when the pane is wide enough.

* Reaches: At once

### `markdown.images` {#markdown.images}

* on or off, default on
* Settings › Editor › **Show images from the worktree**

- Reaches: At once

### `markdown.remote_images` {#markdown.remote_images}

* on or off, default on
* Settings › Editor › **Fetch and show images from the web**

Opening a document or diff requests its images from their servers.

* Reaches: At once

### `markdown.source_styles` {#markdown.source_styles}

* on or off, default on
* Settings › Editor › **Style bold, italic and strikethrough in source**

- Reaches: At once

### `markdown.smart_lists` {#markdown.smart_lists}

* on or off, default on
* Settings › Editor › **Smart lists**

Return in a list starts the next item.

* Reaches: At once

### `markdown.renumber` {#markdown.renumber}

* on or off, default on
* Settings › Editor › **Renumber the items after a new one**

- Reaches: At once

### `markdown.close_pairs` {#markdown.close_pairs}

* on or off, default on
* Settings › Editor › **Close \[ ( and " with their other half**

Typing an opening character inserts its pair or wraps the selection.

* Reaches: At once

### `markdown.wrap_selection` {#markdown.wrap_selection}

* on or off, default on
* Settings › Editor › **Typing \* \_ \` \~ over a selection wraps it**

- Reaches: At once

### `markdown.paste_link` {#markdown.paste_link}

* on or off, default on
* Settings › Editor › **A pasted address over a selection links it**

- Reaches: At once

### `editor.inline_blame` {#editor.inline_blame}

* on or off, default off
* Settings › Editor › **Show who last changed the caret's line**

Shows author and age in grey after the caret's line.

* Reaches: At once

### `editor.usages_popup` {#editor.usages_popup}

* on or off, default off
* Settings › Editor › **Usages in a popup at the caret**

Opens usages in a popup instead of the Find window.

* Reaches: At once

### `editor.hover_docs` {#editor.hover_docs}

* on or off, default on
* Settings › Editor › **Show a name's documentation when the pointer rests on it**

Off, it still comes on F1 at the caret.

* Reaches: At once

### `editor.find_panel` {#editor.find_panel}

* on or off, default off
* Settings › Editor › **Find in Files opens in the Find window**

⇧⌘F puts the keyboard in the Find window's query instead of opening the dialog.

* Reaches: At once

### `editor.format_on_save.go` {#editor.format_on_save.go}

* on or off, default off
* Settings › Editor › **Format Go files on save**

With gofmt, through gopls, when you press ⌘S, close or leave the file, and before Commit and Push.

* Reaches: At once

### `editor.format_on_save.typescript` {#editor.format_on_save.typescript}

* on or off, default off
* Settings › Editor › **Format TypeScript and JavaScript files on save**

With TypeScript's own style, through vtsls, when you press ⌘S, close or leave the file, and before Commit and Push. Not Prettier: files formatted with Prettier change throughout.

* Reaches: At once

### `editor.format_on_save.rust` {#editor.format_on_save.rust}

* on or off, default off
* Settings › Editor › **Format Rust files on save**

With rustfmt, through rust-analyzer, when you press ⌘S, close or leave the file, and before Commit and Push. Needs rustfmt: rustup component add rustfmt.

* Reaches: At once

### `editor.format_on_save.python` {#editor.format_on_save.python}

* on or off, default off
* Settings › Editor › **Format Python files on save**

ty doesn't format Python files.

* Reaches: At once

### `editor.format_on_save.c` {#editor.format_on_save.c}

* on or off, default off
* Settings › Editor › **Format C and C++ files on save**

With clang-format, through clangd, when you press ⌘S, close or leave the file, and before Commit and Push. Reads the project's .clang-format.

* Reaches: At once

### `editor.format_on_save.java` {#editor.format_on_save.java}

* on or off, default off
* Settings › Editor › **Format Java files on save**

With Eclipse's formatter, through Eclipse JDT LS, when you press ⌘S, close or leave the file, and before Commit and Push.

* Reaches: At once

### `editor.format_on_save.kotlin` {#editor.format_on_save.kotlin}

* on or off, default off
* Settings › Editor › **Format Kotlin files on save**

With IntelliJ's Kotlin style, through kotlin-lsp, when you press ⌘S, close or leave the file, and before Commit and Push.

* Reaches: At once

### `editor.format_on_save.csharp` {#editor.format_on_save.csharp}

* on or off, default off
* Settings › Editor › **Format C# files on save**

With Roslyn's formatter, through csharp-ls, when you press ⌘S, close or leave the file, and before Commit and Push.

* Reaches: At once

### `editor.format_on_save.php` {#editor.format_on_save.php}

* on or off, default off
* Settings › Editor › **Format PHP files on save**

phpactor doesn't format PHP files.

* Reaches: At once

### `editor.format_on_save.swift` {#editor.format_on_save.swift}

* on or off, default off
* Settings › Editor › **Format Swift files on save**

With swift-format, through sourcekit-lsp, when you press ⌘S, close or leave the file, and before Commit and Push.

* Reaches: At once

### `editor.format_on_save.shellscript` {#editor.format_on_save.shellscript}

* on or off, default off
* Settings › Editor › **Format Shell files on save**

With shfmt, through bash-language-server, when you press ⌘S, close or leave the file, and before Commit and Push. Needs shfmt on this computer's PATH.

* Reaches: At once

### `editor.format_on_save.sql` {#editor.format_on_save.sql}

* on or off, default off
* Settings › Editor › **Format SQL files on save**

With sqls's formatter, through sqls, when you press ⌘S, close or leave the file, and before Commit and Push.

* Reaches: At once

### `editor.language_servers.go` {#editor.language_servers.go}

* on or off, default on
* Settings › Editor › **Go navigation through gopls v0.23.0**

Runs gopls for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.typescript` {#editor.language_servers.typescript}

* on or off, default on
* Settings › Editor › **TypeScript and JavaScript navigation through vtsls 0.3.0**

Runs vtsls for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.rust` {#editor.language_servers.rust}

* on or off, default on
* Settings › Editor › **Rust navigation through rust-analyzer 2026-09-21**

Runs rust-analyzer for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.python` {#editor.language_servers.python}

* on or off, default on
* Settings › Editor › **Python navigation through ty 0.0.112**

Runs ty for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.c` {#editor.language_servers.c}

* on or off, default on
* Settings › Editor › **C and C++ navigation through clangd 23.1.0**

Runs clangd for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.java` {#editor.language_servers.java}

* on or off, default on
* Settings › Editor › **Java navigation through Eclipse JDT LS 1.63.0**

Runs Eclipse JDT LS for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.kotlin` {#editor.language_servers.kotlin}

* on or off, default on
* Settings › Editor › **Kotlin navigation through kotlin-lsp 271.3588.0**

Runs kotlin-lsp for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.csharp` {#editor.language_servers.csharp}

* on or off, default on
* Settings › Editor › **C# navigation through csharp-ls 0.29.0**

Runs csharp-ls for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.php` {#editor.language_servers.php}

* on or off, default on
* Settings › Editor › **PHP navigation through phpactor 2026.11.22.0**

Runs phpactor for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.swift` {#editor.language_servers.swift}

* on or off, default on
* Settings › Editor › **Swift navigation through sourcekit-lsp**

Runs sourcekit-lsp for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.shellscript` {#editor.language_servers.shellscript}

* on or off, default on
* Settings › Editor › **Shell navigation through bash-language-server 5.8.1**

Runs bash-language-server for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.language_servers.sql` {#editor.language_servers.sql}

* on or off, default off, looser when on
* Settings › Editor › **SQL navigation through sqls 0.2.48**

Runs sqls for ⌘B, implementations, and usages (offers to install).

* Reaches: At once

### `editor.vim` {#editor.vim}

* on or off, default off
* Settings › Editor › **Vim motions**

Enables normal, insert, and visual modes in the editor.

* Reaches: At once

### `editor.vim_yanks_only` {#editor.vim_yanks_only}

* on or off, default off
* Settings › Editor › **Only yanks go to the clipboard**

Deletes stay in Vim's unnamed register instead of the macOS clipboard.

* Reaches: At once

### `editor.vim_hints_off` {#editor.vim_hints_off}

* on or off, default off
* Settings › Editor › **Hide the key hints after g, z and operators**

- Reaches: At once

## Diff {#diff}

### `diff.font_size` {#diff.font_size}

* a number, 8 to 32, default empty
* Settings › Diff › **Font size (points)**

Empty follows Terminal font size.

Range 8–32 points.

* Reaches: At once

### `diff.soft_wrap` {#diff.soft_wrap}

* on or off, default off
* Settings › Diff › **Soft-wrap long lines**

- Reaches: At once

### `diff.live_changes` {#diff.live_changes}

* one of 3, default `animated`
* Settings › Diff › **Highlight live changes**

How lines added by an agent appear while a diff is open.

* `animated`
* `static`
* `off`

- Reaches: At once

## Review {#review}

### `review.group` {#review.group}

* one of 3, default `above`
* Settings › Review › **Group by importance**

When diffs are grouped by importance; "above" uses the threshold in review.group_above.

* `never`
* `above`. In the app: Above a number of files
* `always`

- Reaches: At once

### `review.group_above` {#review.group_above}

* a number, 1 to 10000, default `20`
* Settings › Review › **Group by importance**

File count threshold for grouping diffs by importance.

* Reaches: At once

### `review.fold` {#review.fold}

* on or off, default on
* Settings › Review › **Fold files that need no review**

Off keeps them in place, dimmed and tagged.

On folds them under "No review needed".

* Reaches: At once

### `review.count_folded_reviewed` {#review.count_folded_reviewed}

* on or off, default on
* Settings › Review › **Count folded files as reviewed**

- Reaches: At once

### `review.rules.identical` {#review.rules.identical}

* one of 3, default `fold`
* Settings › Review › **Identical changes**

Action for identical changes: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.generated` {#review.rules.generated}

* one of 3, default `fold`
* Settings › Review › **Generated**

Action for generated: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.lock` {#review.rules.lock}

* one of 3, default `fold`
* Settings › Review › **Lock files**

Action for lock files: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.vendored` {#review.rules.vendored}

* one of 3, default `fold`
* Settings › Review › **Vendored**

Action for vendored: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.moved` {#review.rules.moved}

* one of 3, default `fold`
* Settings › Review › **Moved, unchanged**

Action for moved, unchanged: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.symlinks` {#review.rules.symlinks}

* one of 3, default `fold`
* Settings › Review › **Symlinks**

Action for symlinks: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.binary` {#review.rules.binary}

* one of 3, default `fold`
* Settings › Review › **Binary files**

Action for binary files: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.fixtures` {#review.rules.fixtures}

* one of 3, default `lower`
* Settings › Review › **Fixtures and snapshots**

Action for fixtures and snapshots: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.whitespace` {#review.rules.whitespace}

* one of 3, default `lower`
* Settings › Review › **Whitespace only**

Action for whitespace only: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.rules.deleted` {#review.rules.deleted}

* one of 3, default `lower`
* Settings › Review › **Deleted files**

Action for deleted files: fold, lower (or "lower -5" with custom points -1 to -20), or off.

* `fold`
* `lower`
* `off`

- Reaches: At once
- Applies to every space

### `review.signals.size` {#review.signals.size}

* on or off, default on
* Settings › Review › **Size within the change**

Adds to a file's review score.

Whether size within the change adds to a file's score.

* Reaches: At once
* Applies to every space

### `review.signals.churn` {#review.signals.churn}

* on or off, default on
* Settings › Review › **Churn in the last year**

Adds to a file's review score.

Whether churn in the last year adds to a file's score.

* Reaches: At once
* Applies to every space

### `review.signals.authors` {#review.signals.authors}

* on or off, default on
* Settings › Review › **Number of authors**

Adds to a file's review score.

Whether number of authors adds to a file's score.

* Reaches: At once
* Applies to every space

### `review.signals.age` {#review.signals.age}

* on or off, default on
* Settings › Review › **Old code changed again**

Adds to a file's review score.

Whether old code changed again adds to a file's score.

* Reaches: At once
* Applies to every space

### `review.signals.kind` {#review.signals.kind}

* on or off, default on
* Settings › Review › **Kind of file**

Adds to a file's review score.

Whether kind of file adds to a file's score.

* Reaches: At once
* Applies to every space

### `review.channels` {#review.channels}

* on or off, default off, looser when on
* Settings › Review › **Deliver through Claude Code channels**

Sends review comments to plain claude sessions via Claude Code channels.

Starts plain claude agents with Claude Code's --dangerously-development-channels flag.

* Reaches: New agents get it; running ones keep theirs until a restart
* Applies to every space

### `commit.staged_split` {#commit.staged_split}

* on or off, default off
* Settings › Review › Commit window › **Split the list into Staged and Unstaged**

- Reaches: At once

### `commit.preview_diff` {#commit.preview_diff}

* on or off, default on
* Settings › Review › Commit window › **Open the diff on a click**

Opens the selected file's diff in the Commit window.

* Reaches: At once

### `commit.hide_reviewed` {#commit.hide_reviewed}

* on or off, default on
* Settings › Review › Commit window › **Hide reviewed files**

Hides files marked reviewed in the Commit window.

* Reaches: At once

### `commit.hide_generated` {#commit.hide_generated}

* on or off, default on
* Settings › Review › Commit window › **Hide generated files**

- Reaches: At once

### `commit.hide_identical` {#commit.hide_identical}

* on or off, default on
* Settings › Review › Commit window › **Hide identical files**

Hides files that repeat another file's change in the Commit window.

* Reaches: At once

### `pull_requests.tree` {#pull_requests.tree}

* on or off, default off
* Settings › Review › Pull Requests window › **Nest files in a directory tree**

Instead of one header per directory.

* Reaches: At once

### `pull_requests.hide_reviewed` {#pull_requests.hide_reviewed}

* on or off, default on
* Settings › Review › Pull Requests window › **Hide reviewed files**

Hides files marked reviewed in pull requests.

* Reaches: At once

### `pull_requests.hide_generated` {#pull_requests.hide_generated}

* on or off, default on
* Settings › Review › Pull Requests window › **Hide generated files**

- Reaches: At once

### `pull_requests.hide_identical` {#pull_requests.hide_identical}

* on or off, default on
* Settings › Review › Pull Requests window › **Hide identical files**

Hides files that repeat another file's change in pull requests.

* Reaches: At once

### `worktree.hide_unchanged` {#worktree.hide_unchanged}

* on or off, default off
* Settings › Review › Worktree window › **Hide unchanged files**

Shows only files with uncommitted changes.

Shows only the files with an uncommitted change, new ones too, in the Worktree window's tree.

* Reaches: At once

## Pull Requests {#pull-requests}

### `notifications.pull_requests` {#notifications.pull_requests}

* on or off, default on
* Settings › Pull Requests › **Notify me about my pull requests**

Notify about comments, reviews, and checks on pull requests you opened.

* Reaches: At once

### `notifications.pull_requests.comments` {#notifications.pull_requests.comments}

* on or off, default on
* Settings › Pull Requests › **Comments**

Comments and reviews with text from others.

* Reaches: At once

### `notifications.pull_requests.bots` {#notifications.pull_requests.bots}

* on or off, default off
* Settings › Pull Requests › **Also from bots**

Include comments from GitHub bot accounts (e.g. Codecov, Copilot).

* Reaches: At once

### `notifications.pull_requests.reviews` {#notifications.pull_requests.reviews}

* on or off, default on
* Settings › Pull Requests › **Reviews**

Approvals, change requests, merges, or closes by others.

* Reaches: At once

### `notifications.pull_requests.checks` {#notifications.pull_requests.checks}

* on or off, default on
* Settings › Pull Requests › **Checks failed on the branch**

First required check failure per push.

* Reaches: At once

### `notifications.pull_requests.weak_checks` {#notifications.pull_requests.weak_checks}

* on or off, default off
* Settings › Pull Requests › **Also checks that do not block the merge**

- Reaches: At once

### `notifications.pull_requests.checks_pass` {#notifications.pull_requests.checks_pass}

* on or off, default on
* Settings › Pull Requests › **Checks passed on the branch**

Once per push when all required checks pass.

* Reaches: At once

### `notifications.pull_requests.after_merge` {#notifications.pull_requests.after_merge}

* on or off, default on
* Settings › Pull Requests › **Checks failed after the merge**

Watches base-branch checks for an hour after merging.

* Reaches: At once

### `notifications.pull_requests.after_merge_pass` {#notifications.pull_requests.after_merge_pass}

* on or off, default on
* Settings › Pull Requests › **Also when they all pass**

- Reaches: At once

### `notifications.pull_requests.after_push` {#notifications.pull_requests.after_push}

* on or off, default on
* Settings › Pull Requests › **Checks after a push to the default branch**

Watches checks for an hour after pushing straight to the default branch.

* Reaches: At once

### `notifications.pull_requests.review_requests` {#notifications.pull_requests.review_requests}

* on or off, default on
* Settings › Pull Requests › **Review requested from you**

- Reaches: At once

### `pull_requests.suggest` {#pull_requests.suggest}

* one of 3, default `balloon`
* Settings › Pull Requests › **Suggest a pull request after a push**

How bento suggests opening a pull request after a push.

* `balloon`. In the app: Balloon and mark
* `mark`. In the app: Mark only
* `off`

- Reaches: At once

## Worktrees {#worktrees}

### `worktrees.behind` {#worktrees.behind}

* one of 3, default `above`
* Settings › Worktrees › **Show how far behind**

Show commits behind the default branch on each worktree row.

Values: never, always, or "above" (uses worktrees.behind_above threshold).

* `never`
* `above`. In the app: From a number of commits
* `always`

- Reaches: At once

### `worktrees.behind_above` {#worktrees.behind_above}

* a number, 1 to 10000, default `10`
* Settings › Worktrees › **Show how far behind**

Minimum commits behind before showing the count.

* Reaches: At once

### `worktrees.show_ahead` {#worktrees.show_ahead}

* on or off, default on
* Settings › Worktrees › **Show the branch's own commits too (↑↓)**

- Reaches: At once

### `worktrees.merged` {#worktrees.merged}

* one of 2, default `dim`
* Settings › Worktrees › **Merged worktrees**

How the Spaces tree draws a merged worktree.

* `dim`. In the app: Dim them, with the merged icon
* `leave`. In the app: Leave them as they are

- Reaches: At once

### `worktrees.last_place` {#worktrees.last_place}

* on or off, default on
* Settings › Worktrees › **Start where you last started**

New worktree sheet defaults to the last place used; off always uses New worktrees on.

Agents' create_worktrees always uses the space's New worktrees on.

* Reaches: At once

### `worktrees.fetch_main` {#worktrees.fetch_main}

* on or off, default on
* Settings › Worktrees › **Fetch the default branch in the background**

Every 10 minutes while focused; one branch, no tags, never prompts for passwords.

* Reaches: At once
* Applies to every space

### `worktrees.merge_prompt` {#worktrees.merge_prompt}

* text
* Settings › Worktrees › **Fix Conflicts' prompt, a branch on origin**

Prompt for Fix Conflicts when the branch is already on origin (merges).

Shown before starting; {ref} and {branch} are substituted.

Default: `Merge {ref} into {branch} ({ref} was just fetched; do not fetch again). Resolve any conflicts, keeping the intent of both sides, run the tests, commit the merge, and tell me what you chose in each conflict.`

* Reaches: At once
* Applies to every space

### `worktrees.rebase_prompt` {#worktrees.rebase_prompt}

* text
* Settings › Worktrees › **Fix Conflicts' prompt, a branch never pushed**

Prompt for Fix Conflicts when the branch was never pushed (rebases).

Shown before starting; {ref} and {branch} are substituted.

Default: `Rebase {branch} onto {ref} ({ref} was just fetched; do not fetch again). Resolve any conflicts, keeping the intent of both sides, run the tests, and tell me what you chose in each conflict.`

* Reaches: At once
* Applies to every space

### `worktrees.uncommitted_count` {#worktrees.uncommitted_count}

* on or off, default on
* Settings › Worktrees › **Show the number of uncommitted files**

- Reaches: At once

### `worktrees.uncommitted_hide_working` {#worktrees.uncommitted_hide_working}

* on or off, default off
* Settings › Worktrees › **Hide it while an agent is working**

- Reaches: At once

### `worktrees.remove_in_background` {#worktrees.remove_in_background}

* on or off, default on
* Settings › Worktrees › **Delete its files in the background**

Moves removed worktrees aside first so removal finishes immediately.

* Reaches: At once

### `push.check_origin` {#push.check_origin}

* on or off, default on
* Settings › Worktrees › **Check origin when Push opens**

Fetches origin in the background so "origin moved" is shown before pushing.

* Reaches: At once

### `push.reuse_connection` {#push.reuse_connection}

* on or off, default on
* Settings › Worktrees › **Keep the connection to origin open**

Reuses one ssh connection for the check and push (1 minute).

* Reaches: At once

### `push.show_output` {#push.show_output}

* on or off, default off
* Settings › Worktrees › **Always show git's output while pushing**

- Reaches: At once

### `spaces.hide_merged` {#spaces.hide_merged}

* on or off, default off
* Settings › Worktrees › Spaces tree › **Hide merged worktrees**

Moves merged worktrees under Hidden in the Spaces tree.

* Reaches: At once

### `spaces.hide_no_agents` {#spaces.hide_no_agents}

* on or off, default off
* Settings › Worktrees › Spaces tree › **Hide worktrees without agents**

Moves worktrees without agents under Hidden in the Spaces tree.

* Reaches: At once

### `pull_requests.show_numbers` {#pull_requests.show_numbers}

* on or off, default on
* Settings › Worktrees › Spaces tree › **Show pull request numbers**

The pull request's number beside its icon on a worktree's row in the Spaces tree.

* Reaches: At once

## Accounts {#accounts}

### `new_space.agent` {#new_space.agent}

* a name, default empty
* Settings › Accounts › **Agent for New Spaces**

Default agent for new spaces (and the Concierge when set to Same as New Spaces).

Values: claude, codex, or custom command; empty uses the sole installed agent. Existing spaces keep their agent.command.

* Reaches: New spaces only: a space keeps its own

### `default_account.*` {#default_account.*}

* a name, default not set
* Settings › Accounts › **Use for New Agents**

Default account for new agents of this type.

Key is default_account.claude, default_account.codex, or default_account.\<command>; OpenCode uses default_account.opencode.anthropic or .openai (API key or gateway only, never a plan, or "OpenCode's own sign-in"). Spaces that name their own account keep theirs.

* Reaches: New agents get it; running ones keep theirs until a restart
* Always asks you before an agent's change

### `account_name.*` {#account_name.*}

* text, default not set
* Settings › Accounts › **Name**

Spaces pick accounts by name, so renaming waits for approval.

Key is account_name.\<id> (from list_accounts). The approval card lists any spaces whose new agents move to another account.

* Reaches: New agents get it; running ones keep theirs until a restart
* Always asks you before an agent's change

### `mac_account.*` {#mac_account.*}

* text, default not set
* Settings › Accounts › **Account of This Mac**

An account on This Mac and how bento gets its key.

Key is mac_account.\<name>. Value format (same as space.yml accounts:): {for: claude | codex | \<command>, kind: plan | api-key | gateway, key: {script | env | file: …, keep: \<minutes> | until-quit}, gateway: {url, fable, opus, sonnet, haiku, model, models: \[name | {model, context}]}}. Slots may also be {model, context}. New name adds; existing updates. Tokens, browser sign-ins, and Claude plans cannot be set here — users add them in Settings › Accounts › Add Account….

* Reaches: New agents get it; running ones keep theirs until a restart
* Always asks you before an agent's change

### `new_tab.offer.*` {#new_tab.offer.*}

* on or off, default not set
* Settings › Accounts › **Offer in New Tab**

Offer this agent in New Agent Tab with… when installed.

Key is new_tab.offer.\<command> (e.g. new_tab.offer.claude, new_tab.offer.codex).

* Reaches: At once

### `opencode.sign_in_in_sandboxes` {#opencode.sign_in_in_sandboxes}

* on or off, default off, looser when on
* Settings › Accounts › **Use in sandboxes and on remote environments**

Copy the API keys OpenCode has on this Mac into sandboxes and remote environments. Off or on, your OpenCode account (Go, Zen) works in sandboxes on this Mac: bento puts its token on their requests. GitHub Copilot and ChatGPT sign-ins are never copied. Anthropic and OpenAI use bento's accounts.

Copies stay in each sandbox's or remote environment's OpenCode data until turned off and removed there. OpenCode runs in a sandbox on this Mac with this off; turn it on only for an API key OpenCode itself holds.

* Reaches: Agents and terminals started after the change get it; running ones keep theirs until a restart
* Always asks you before an agent's change

## Remote Environments {#remote-environments}

### `remote_environments.never_send_keys.*` {#remote_environments.never_send_keys.*}

* on or off, default not set
* Settings › Remote Environments › **Keys and tokens**

Skips files that look like keys or tokens (.env, credentials, private keys) when copying worktrees; git commits and agent sign-ins still go.

Key is remote_environments.never_send_keys.\<name> (from list_remote_environments).

* Reaches: At once
* Applies to every space

## Sandboxing {#sandboxing}

### `sandboxing.new_spaces_run_in` {#sandboxing.new_spaces_run_in}

* one of 4, default `none`
* Settings › Sandboxing › **New spaces run in**

Default sandbox for new spaces.

* `none`. In the app: No sandbox
* `mac`. In the app: Mac sandbox
* `docker`
* `vm`. In the app: Private VM

- Reaches: New spaces only: a space keeps its own
- Applies to every space

### `sandboxing.usual_network` {#sandboxing.usual_network}

* one of 5, default `ask`
* Settings › Sandboxing › **Usual network**

Preselected network when adding a sandbox to a new space; Each kind's preset: the kind's own, Internet and your Mac's ports in the Mac sandbox, Internet in Docker and a Private VM.

* `ask`. In the app: Each kind's preset
* `listed`. In the app: HTTPS and listed ports
* `no-local` (looser). In the app: Internet
* `open` (looser). In the app: Internet and your Mac's ports
* `host` (looser)

- Reaches: New spaces only: a space keeps its own
- Applies to every space

## Concierge {#concierge}

What the Concierge and agents may do on their own is on the same page of Settings. No key names it: you set it there by hand.

### `concierge.suggestions` {#concierge.suggestions}

* on or off, default on
* Settings › Concierge › **Suggestions**

One at a time from the Concierge, when you pause, and never the same one twice. Each project you add, the first task in the background and the first look at the Overview get one at once. Off turns off key tips, the keys intro, the star ask and pull request suggestions too. All but the intro have a switch of their own, in Keymap, GitHub and Pull Requests.

Everything bento brings up by itself: the Concierge's suggestions (its bubble beside its button), key tips, the keys intro, the star question and the pull request suggestion's balloon. Off turns off the switches of those that have their own (keymap.key_tips, github.star_ask, pull_requests.suggest), so one can be turned on again alone; on turns on again what off had turned off.

* Reaches: At once

## GitHub {#github}

### `github.star_ask` {#github.star_ask}

* on or off, default on
* Settings › GitHub › **Ask about a star**

Asks at most twice after two weeks of use; off never asks.

Asks for a star on ThreeDotsLabs/bento after work lands; Help › Star bento on GitHub… remains available.

* Reaches: At once

### `github.viewed_sync` {#github.viewed_sync}

* on or off, default on
* Settings › GitHub › **Tick GitHub's Viewed box with your ✓**

Sync your reviewed checkmarks with GitHub's Viewed boxes in both directions.

* Reaches: At once
* Applies to every space

### `github.clone_folder` {#github.clone_folder}

* text, default `~/src`
* Settings › GitHub › **Where new clones go**

The folder the Concierge clones a repository into for a link you paste.

* Reaches: At once

### `github.clone_name` {#github.clone_name}

* one of 3, default `repo`
* Settings › GitHub › **Name**

How cloned repository folders are named.

* `repo`
* `owner-repo`
* `owner/repo`. In the app: Owner / repo

- Reaches: At once

## GitLab {#gitlab}

### `code_hosts.kind.*` {#code_hosts.kind.*}

* one of 3, default not set
* Settings › GitLab › Self-hosted servers › **Kind**

What Bento reads this server as; Detected by Bento asks glab's and gh's configs and the server itself.

Key is code_hosts.kind.\<host>, the server's bare host name (code_hosts.kind.git.corp.internal). Values: gitlab (Bento reads its merge requests with GitLab's API), other (neither GitLab nor GitHub: Bento reads nothing there), "" (Detected by Bento: clears the setting, and Bento decides from glab's or gh's config or by asking the server). github.com and gitlab.com are fixed. Setting it signs in to nothing: the user signs in to it by hand afterwards, in Settings › GitLab.

* `gitlab`
* `other`. In the app: Not GitLab or GitHub
* `""`. In the app: Detected by Bento

- Reaches: At once
- Applies to every space

## MCP Sign-ins {#mcp-sign-ins}

### `mcp.through` {#mcp.through}

* one of 2, default `bento`
* Settings › MCP Sign-ins › **MCP servers**

Through bento, bento keeps the sign-ins and holds writes on a card; on its own, each agent signs in itself and calls the server directly. A space's and a server's own choice win.

* `bento`. In the app: Through bento
* `agent` (looser). In the app: Each agent on its own

- Reaches: New agents get it; running ones keep theirs until a restart
- Applies to every space

### `mcp.keep_with_bento` {#mcp.keep_with_bento}

* text, default empty
* Settings › MCP Sign-ins › MCP servers › **Stays with bento**

Servers that stay through bento while agents connect on their own, by name, comma-separated: a server that signs in with your own app (gmail) needs its client secret in each agent's own config otherwise.

Only read while mcp.through is agent. list_mcp_servers names the servers that sign in with the user's own app.

* Reaches: New agents get it; running ones keep theirs until a restart
* Applies to every space

## Search {#search}

### `search.read_sentences` {#search.read_sentences}

* on or off, default on
* Settings › Search › **Read a typed sentence as a command**

Reads Search queries as commands with a local model in bento. The text isn't sent anywhere; a pull request or issue number is looked up on the space's code host.

* Reaches: At once

### `search.keep_log` {#search.keep_log}

* on or off, default on
* Settings › Search › **Keep the sentences in commands.jsonl**

Logs typed queries and interpretations to \~/Library/Logs/bento/commands.jsonl.

* Reaches: At once

## Usage {#usage}

### `usage.budget` {#usage.budget}

* text, default empty
* Settings › Usage › Budgets › **Each agent, everywhere**

Weekly usage budget per agent unless a space, worktree, or agent budget overrides it.

Format: "25% each week", "15% in total", or empty for none.

* Reaches: At once
* Applies to every space

### `usage.budget.*` {#usage.budget.*}

* text, default not set
* Settings › Usage › **Budget set in a menu**

Usage budget for one agent, worktree, or space.

Key is usage.budget.agent.\<id>, usage.budget.worktree.\<id>, or usage.budget.space.\<id>. Format: "25% each week", "15% in total", empty for none, or "unlimited" (agent only, bypasses all bento limits).

* Reaches: At once
* Applies to every space

### `usage.rules.burst.percent` {#usage.rules.burst.percent}

* a number, 1 to 100, default `10`
* Settings › Usage › First rule on pace › **Uses (% of a week)**

Weekly usage percentage (including subagents) that triggers this rule.

* Reaches: At once
* Applies to every space

### `usage.rules.burst.hours` {#usage.rules.burst.hours}

* a number, 1 to 12, default `1`
* Settings › Usage › First rule on pace › **Within (hours)**

Lookback window in hours.

* Reaches: At once
* Applies to every space

### `usage.rules.burst.action` {#usage.rules.burst.action}

* one of 3, default `tell`
* Settings › Usage › First rule on pace › **Then**

Hold It pauses and asks before the next request; Tell Me shows a notice.

* `hold`. In the app: Hold It
* `tell`. In the app: Tell Me
* `off` (looser)

- Reaches: At once
- Applies to every space

### `usage.rules.day.percent` {#usage.rules.day.percent}

* a number, 1 to 100, default `50`
* Settings › Usage › Second rule on pace › **Uses (% of a week)**

Weekly usage percentage (including subagents) that triggers this rule.

* Reaches: At once
* Applies to every space

### `usage.rules.day.hours` {#usage.rules.day.hours}

* a number, 1 to 12, default `12`
* Settings › Usage › Second rule on pace › **Within (hours)**

Lookback window in hours.

* Reaches: At once
* Applies to every space

### `usage.rules.day.action` {#usage.rules.day.action}

* one of 3, default `hold`
* Settings › Usage › Second rule on pace › **Then**

Hold It pauses and asks before the next request; Tell Me shows a notice.

* `hold`. In the app: Hold It
* `tell` (looser). In the app: Tell Me
* `off` (looser)

- Reaches: At once
- Applies to every space

### `usage.while` {#usage.while}

* text, default empty
* Settings › Usage › **A budget for a while**

Shared usage cap across all agents on an account until a set time.

Format: "10% until 2026-11-15T08:00:00+01:00" to start, empty to end. One active at a time; when reached, all agents on that account pause and ask once.

* Reaches: At once
* Applies to every space

### `usage.show` {#usage.show}

* on or off, default on
* Settings › Usage › **Show usage in the status bar**

- Reaches: At once

### `usage.compact` {#usage.compact}

* one of 2, default `false`
* Settings › Usage › **Status bar shows: all windows, or session and the tightest weekly**

Show only the session window and the tightest weekly window in the status bar, instead of every window.

* `false`. In the app: all windows
* `true`. In the app: session and the tightest weekly

- Reaches: At once

### `usage.warn` {#usage.warn}

* a number, 1 to 100, default `70`
* Settings › Usage › **Warn at**

Turns the meter amber at this percentage.

* Reaches: At once

### `usage.alert` {#usage.alert}

* a number, 1 to 100, default `90`
* Settings › Usage › **Alert at**

Turns the meter red and alerts at this percentage.

* Reaches: At once

### `usage.alerts` {#usage.alerts}

* on or off, default on
* Settings › Usage › **Alert when a limit fills up**

Alert when crossing Warn or Alert thresholds, or reaching a limit.

* Reaches: At once

### `usage.pace` {#usage.pace}

* on or off, default on
* Settings › Usage › **Alert when it will run out early**

Alert when a window will likely fill before it resets: a week by its forecast, the 5-hour session by its current pace.

* Reaches: At once

### `usage.reset` {#usage.reset}

* on or off, default on
* Settings › Usage › **Alert when it resets**

Alert when a window resets after a warning.

* Reaches: At once

### `usage.sound` {#usage.sound}

* a file, default empty
* Settings › Usage › **Usage sound**

Audio file played with a usage alert; empty for the built-in.

* Reaches: At once

### `usage.shares` {#usage.shares}

* on or off, default off
* Settings › Usage › **Show each agent's share of the week**

Shown in the Agents and Spaces tool windows.

* Reaches: At once

## Analytics {#analytics}

### `analytics.share` {#analytics.share}

* on or off, default on
* Settings › Analytics › **Share usage counts**

Sends anonymous usage counts and error summaries to Three Dots Labs. Off deletes stored reports.

Every value is a number; Settings › Analytics shows each report.

* Reaches: At once
* Always asks you before an agent's change

### `analytics.ask_not_to_track` {#analytics.ask_not_to_track}

* on or off, default off
* Settings › Analytics › **Ask agents not to track**

Sets DO_NOT_TRACK=1 and agent telemetry opt-outs for new sessions (disables some Claude Code features like /ship and synced skills).

Also sets Copilot, Kiro, Qwen, Aider, and Goose opt-out variables and Codex analytics.enabled=false; disables Claude Code /ship, /steward, /restart, claude import, and synced skills. Cursor, Amp, Gemini, droid, and Cline ignore these.

* Reaches: Agents and terminals started after the change get it; running ones keep theirs until a restart
* Applies to every space
* Always asks you before an agent's change

## Beta {#beta}

### `beta.private-vm` {#beta.private-vm}

* on or off, default on
* Settings › Beta › **Private VM sandbox**

Run agents in an isolated virtual machine with its own Docker. Turning off hides it from pickers; existing spaces keep it.

* Reaches: At once
* Always asks you before an agent's change

## Debug {#debug}

### `debug.keep` {#debug.keep}

* one of 3, default `60`
* Settings › Debug › **Keep**

How much Performance chart history to keep in memory.

* `15`. In the app: 15 min
* `60`. In the app: 1 h
* `240`. In the app: 4 h

- Reaches: At once

### `debug.meter` {#debug.meter}

* on or off, default off
* Settings › Debug › **Show a meter in the status bar, left of Claude usage**

Shows a compact meter of bento's own resource use in the status bar.

* Reaches: At once

### `debug.meter_shows.cpu` {#debug.meter_shows.cpu}

* on or off, default on
* Settings › Debug › Show a meter in the status bar, left of Claude usage › **CPU**

Whether the status bar meter shows CPU.

* Reaches: At once

### `debug.meter_shows.memory` {#debug.meter_shows.memory}

* on or off, default on
* Settings › Debug › Show a meter in the status bar, left of Claude usage › **Memory**

Whether the status bar meter shows Memory.

* Reaches: At once

### `debug.meter_shows.gpu` {#debug.meter_shows.gpu}

* on or off, default off
* Settings › Debug › Show a meter in the status bar, left of Claude usage › **GPU**

Whether the status bar meter shows GPU.

* Reaches: At once

### `debug.meter_shows.terminals` {#debug.meter_shows.terminals}

* on or off, default off
* Settings › Debug › Show a meter in the status bar, left of Claude usage › **Terminals**

Whether the status bar meter shows Terminals.

* Reaches: At once

### `debug.meter_shows.thread` {#debug.meter_shows.thread}

* on or off, default off
* Settings › Debug › Show a meter in the status bar, left of Claude usage › **Busiest thread**

Whether the status bar meter shows Busiest thread.

* Reaches: At once

### `debug.cpu_marks` {#debug.cpu_marks}

* one of 4, default `25`
* Settings › Debug › **Mark agents and worktrees that use more than**

Shows an orange chip on rows exceeding this share of the whole Mac.

* `off`
* `10`. In the app: 10%
* `25`. In the app: 25%
* `50`. In the app: 50%

- Reaches: At once

### `debug.mac_busy` {#debug.mac_busy}

* on or off, default on
* Settings › Debug › **Say in the status bar when the Mac is busy**

Shown while CPU cores are above 85%.

* Reaches: At once

### `debug.scroll_at_once` {#debug.scroll_at_once}

* on or off, default on
* Settings › Debug › **Draw a scroll the moment it arrives**

Instead of waiting for the display's next tick.

* Reaches: At once
