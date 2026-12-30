# Work in Bento without the mouse

> Start agents, answer prompts, review changes, and ship pull requests without leaving the keyboard. Even with ten agents open, one shortcut jumps straight to the one waiting for you.

Page: https://bento.threedots.tech/docs/start/keyboard/

The first time you open Bento, a notification titled **bento works without the pointer** shows three shortcuts. Those three are enough to find any other shortcut in the app.

| Press         | On Linux    | You get                                                                  |
| ------------- | ----------- | ------------------------------------------------------------------------ |
| `Shift Shift` | Shift Shift | **Search Everywhere**: any space, agent, tab, file, or action, by name   |
| `Ctrl+Cmd+K`  | F1          | **Keyboard Shortcuts**: every shortcut, with the ones you use most first |
| Hold `Cmd`    | Hold Alt    | Shows each button’s shortcut right on the button                         |

![The title bar, the left rail and the tab strip with ⌘ held: each button shows its key, 2 on the Agents icon.](/assets/docs/shots/start/keyboard/keycaps-held.webp)

Hold ⌘ for half a second to show each button's shortcut, such as 2 on the Agents icon.

## What you need {#what-you-need}

* Bento 0.2.6 on macOS or Linux, with one repository open as a space (a repository or folder Bento runs agents in) and one agent tab.
* The default keymap, **JetBrains**.
* On a Mac, Bento displays ⇧⌘A as Shift+Cmd+A (⌥ is Opt, ⌃ is Ctrl) unless you choose **Symbols** in Settings › Keymap › Show keys as.

## Move between lists, tabs and panes {#move-between-lists-tabs-and-panes}

The window has side panels (Bento calls them tool windows), tabs in the middle, and panes inside a split tab. One shortcut opens a panel and focuses it: use ↑ and ↓ to move, Return to open, and `Esc` to return focus to the tab.

| To go to                                                 | macOS                       | Linux                      |
| -------------------------------------------------------- | --------------------------- | -------------------------- |
| The Spaces or Agents list                                | `Cmd+1` `Cmd+2`             | Ctrl+1, Ctrl+2             |
| A tab by its position in the strip                       | `Ctrl+1` to `Ctrl+9`        | Alt+1 to Alt+9             |
| The next or previous tab                                 | `Shift+Cmd+]` `Shift+Cmd+[` | Ctrl+PageDown, Ctrl+PageUp |
| A recently open tab, in any space                        | `Cmd+E`                     | Ctrl+Shift+E               |
| Back to where you were, and forward                      | `Cmd+[` `Cmd+]`             | Ctrl+Alt+←, Ctrl+Alt+→     |
| Another pane of a split tab                              | `Ctrl+A` then an arrow      | Ctrl+A then an arrow       |
| The selected row’s right-click menu (outside a terminal) | `Ctrl+Return`               | Alt+Enter                  |

In the Agents list, pressing ↑ and ↓ switches to each agent’s tab, and anything you type goes directly to the visible agent.

You should see

Press `Cmd+2`. The selected row in the Agents list is highlighted, and the status bar shows the shortcuts available there. Press `Cmd+2` again to hide the list.

![The Agents list with the keyboard in it, and the status bar listing its keys: Move, Open, Into the Agent, Filter.](/assets/docs/shots/start/keyboard/agents-keys-line.webp)

⌘2 focuses the Agents list, and the status bar shows the shortcuts that work there.

## Find anything by typing {#find-anything-by-typing}

Search Everywhere (`Shift Shift`) includes every action, including items from right-click menus, so you can search by name whenever you don’t know the shortcut.

* `Shift+Cmd+A` (Ctrl+Shift+A on Linux) opens **Find Action**: actions only, each with its shortcut.
* Destructive actions (delete, remove, or close) only appear when you type every word in their name.

Search Everywhere also reads a sentence as a command. The first row says how it was read, and Return runs it.

![Search Everywhere with new worktree retry-jitter in watermill with opus: add jitter to the retry backoff typed in. The first row reads New Worktree retry-jitter in watermill, Claude Code, Opus, Mac sandbox, and under it the task.](/assets/docs/shots/start/keyboard/typed-start.webp)

Before you press Return, the row names the agent, model and place the sentence starts.

| Type                                                                                                | You get                                                                                                                                                     |
| --------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `new worktree bench in acorn with opus: fix the login test`                                         | A new worktree with an agent on that task. A program, a model or a place named in the sentence is used for this start.                                      |
| `commit: fix the login redirect`                                                                    | A commit of the worktree’s changes with that message. Its balloon has Undo.                                                                                 |
| `pr 45`, or words of a title                                                                        | The pull request or issue. Return opens it in Bento.                                                                                                        |
| `work on issue 12`                                                                                  | A worktree and an agent started from the issue.                                                                                                             |
| `create draft pull request`, `new issue login button does nothing`                                  | The window, filled in. You send it.                                                                                                                         |
| `restart idle agents`, `close idle agents in acorn`                                                 | Every agent in that state. Unless the sentence names a space, restart, sleep and wake take the agents of the space you are in, and close takes every space. |
| `mute for 2 hours`, `set acorn's budget to 20%`, `rename bench to login-bench`, `forward port 3000` | The change at once. Its balloon has the way back.                                                                                                           |

A sentence never pushes or merges. When the first row reads a command wrong, `Opt+Return` (Alt+Enter on Linux) marks it (**Not What I Meant**).

You should see

Press `Shift Shift` and type `keyboard`. **Keyboard Shortcuts** appears with its shortcut.

![Search Everywhere on its Actions tab, each action with its key, Opt+Cmd+1 for Select Space 1.](/assets/docs/shots/start/keyboard/search-actions.webp)

⇧⇧ opens Search Everywhere, showing each action's shortcut.

## Start agents and answer them {#start-agents-and-answer-them}

1. Press `Cmd+N` (Ctrl+7 on Linux). A sheet opens focused on **What should claude do?**. Type your task.
2. Press `Return` for **Start in Background**. Bento creates a worktree (a separate checkout on its own branch) and starts the agent there while you stay on your current tab. `Cmd+Return` (Ctrl+Enter) runs **Start and Open**. An agent’s first start in a space has one button, **Start claude**, and opens its tab.
3. Press `Cmd+6` (Ctrl+6) to open the Overview. When an agent is waiting for input, the Overview opens directly on its card with focus in its terminal.
4. Reply by typing and pressing Return, or press a number key to pick an option on a permission prompt. The card closes and the next one appears.
5. `Cmd+↑` skips to the next card and `Cmd+↓` goes back (Ctrl+Up, Ctrl+Down). On a finished agent’s card, `Cmd+Return` (Ctrl+Enter) clicks **Done**. `Cmd+Z` undoes each action.

New cards ignore keypresses for half a second, and ignore Return and number keys for a full second on permissions, plans, and questions, so a keypress meant for the previous card won’t accidentally answer the next one.

When a list has focus, `F2` and `Shift+F2` cycle through agents waiting for you. Inside a terminal, F2 is sent to the running program.

You should see

The front card shows its position in the header, and the Overview bar counts all agents by status: `4 wait for you · 2 finished · 3 working`.

![The Overview with an agent's question on the card in front, 1 of 4 in its head, and the counts in the bar.](/assets/docs/shots/start/keyboard/overview-deck.webp)

⌘6 opens the Overview on a waiting card (1 of 4), while the bar counts agents by status.

## Review and ship a change {#review-and-ship-a-change}

A finished agent proposes its commit, push, and pull request as steps that run only after you approve, called an approval card. It appears in the Overview with two views, **Steps** and **Terminal**. After you approve, **Pull request** and **Merge** tabs track the pull request it opened.

1. `Opt+Tab` (F6 on Linux) switches to the next view.
2. In **Steps**, `F7` and `Shift+F7` step through changes, and `Opt+Cmd+↓` and `Opt+Cmd+↑` (Alt+Down, Alt+Up) move between files. `Shift+Cmd+R` (Ctrl+Shift+R) marks the file reviewed and moves to the next one.
3. `Shift+Cmd+M` (Ctrl+Shift+M) opens a note field under the selected lines (such as `Note for claude · line 41`). Type your note and press `Cmd+Return` (Ctrl+Enter) to save it.
4. `Cmd+Return` triggers the card’s primary button. If you have notes waiting, it reads **Send 2 Notes to claude**; otherwise it describes the action, such as **Commit, Push and Open PR**.

Pressing Return alone never approves anything that leaves your Mac.

You should see

The card collapses into a notification that lists each step as it runs: `✓ Committed 9a1f2c0`, then `● Pushing to origin/fix/retry-backoff-regressions`.

![A card in the Overview for the agent Fix the retry backoff regressions: five steps on the left, the first step's diff beside them, and the button Commit, Push and Open PR with Cmd+Return on it.](/assets/docs/shots/start/keyboard/overview-ship.webp)

⌘ Return approves an agent's commit, push, and pull request from one card.

## Learn the keys you still click {#learn-the-keys-you-still-click}

| Where Bento shows a shortcut | What you see                                                      | When                                                                                                                                      |
| ---------------------------- | ----------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| On buttons                   | Each control’s shortcut drawn right on it                         | While you hold `Cmd` (Alt on Linux)                                                                                                       |
| Key tip                      | A notification such as `Next time, press Ctrl+2 for Select Tab 2` | The fifth time in a week you click an action that has a shortcut. At most one tip a day, once per action, and none in your first two days |
| Keyboard Shortcuts           | Every shortcut with your usage counts: `31 by key, 4 by hand`     | `Ctrl+Cmd+K` (F1 or Ctrl+Shift+/ on Linux), or the keyboard button in the title bar                                                       |

![The balloon Next time, press Ctrl+2 for Select Tab 2, and under it Ctrl+Cmd+K lists every key.](/assets/docs/shots/start/keyboard/key-tip.webp)

After five clicks on the same tab, a key tip shows the shortcut for it.

Opened from a list, Keyboard Shortcuts shows that list’s shortcuts first, under a heading like `Here: Agents`. You can search it by action name, by where a shortcut works, or by the shortcut in words (`cmd shift k`). An amber count marks an action you click more often than you trigger by shortcut.

You can toggle the first two options in Settings › Keymap: **Keys while Cmd is held** (Alt on Linux) and **Key tips**.

You should see

Open `Ctrl+Cmd+K` at the end of the day. The bottom line shows something like `Since Dec 21: 64% by keys`, and the amber counts point to the shortcuts worth learning next.

![Keyboard Shortcuts with counts on its rows, three in amber, and Since Sep 6: 74% by keys at the foot.](/assets/docs/shots/start/keyboard/keyboard-shortcuts-tally.webp)

⌃⌘K shows how often you use shortcuts vs. clicks for each action, highlighting click-heavy ones in amber.

## Change a key {#change-a-key}

![Settings › Keymap with the row New Space… selected. The box Keyboard Shortcut holds ⇧⌘T, says it is already assigned to Reopen Closed Tab, and offers Leave and Reassign.](/assets/docs/shots/start/keyboard/change-a-key.webp)

If another action already uses the shortcut you press, Bento names it before changing anything.

**Change keys in Settings › Keymap**, at the bottom of Keyboard Shortcuts, opens the keymap to the selected action. Open the row, press the new shortcut, and press Return. If another action already uses that shortcut, Bento asks whether to **Leave** it or **Reassign** it.

Bento has over 300 actions. About 100 of them have no shortcut by default, including **New Space…**, **Fork Conversation**, and **Ship…**.

The Keyboard shortcuts reference lists every action with its macOS and Linux shortcuts.
