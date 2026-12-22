# Work in Bento without the mouse

> Start an agent, answer the ones that wait, review a change and ship it, all from the keyboard. With ten agents open, one key brings up the one that needs you.

Page: https://bento.threedots.tech/docs/start/keyboard/

After your first start, a balloon titled **bento works without the pointer** names three keys. They are enough to find every other key.

| Press         | On Linux    | You get                                                               |
| ------------- | ----------- | --------------------------------------------------------------------- |
| `Shift Shift` | Shift Shift | **Search Everywhere**: any space, agent, tab, file or action, by name |
| `Ctrl+Cmd+K`  | F1          | **Keyboard Shortcuts**: every key, the ones you use most first        |
| Hold `Cmd`    | Hold Alt    | Each button’s key, drawn on the button                                |

![The title bar, the left rail and the tab strip with ⌘ held: each button shows its key, 2 on the Agents icon.](/assets/docs/shots/start/keyboard/keycaps-held.webp)

With ⌘ held for half a second, each button shows its key, such as 2 on the Agents icon.

## What you need {#what-you-need}

* Bento 0.2.3 on macOS or Linux, with one repository open as a space (a repository or folder Bento runs agents in) and one agent tab.
* The default keymap, **JetBrains**.
* On a Mac, Bento writes ⇧⌘A as Shift+Cmd+A (⌥ is Opt, ⌃ is Ctrl) unless you pick **Symbols** in Settings › Keymap › Show keys as.

## Move between lists, tabs and panes {#move-between-lists-tabs-and-panes}

The window has lists at the sides (Bento calls them tool windows), tabs in the middle, and panes inside a split tab. One key shows a list and puts the keyboard in it: ↑ and ↓ move, Return opens, and `Esc` gives the keyboard back to the tab.

| To go to                                                | macOS                       | Linux                      |
| ------------------------------------------------------- | --------------------------- | -------------------------- |
| The Spaces or Agents list                               | `Cmd+1` `Cmd+2`             | Ctrl+1, Ctrl+2             |
| A tab by its place in the strip                         | `Ctrl+1` to `Ctrl+9`        | Alt+1 to Alt+9             |
| The next or previous tab                                | `Shift+Cmd+]` `Shift+Cmd+[` | Ctrl+PageDown, Ctrl+PageUp |
| A tab you had open, in any space                        | `Cmd+E`                     | Ctrl+Shift+E               |
| Back to where you were, and forward                     | `Cmd+[` `Cmd+]`             | Ctrl+Alt+←, Ctrl+Alt+→     |
| Another pane of a split tab                             | `Ctrl+A` then an arrow      | Ctrl+A then an arrow       |
| The selected row’s right-click menu (not in a terminal) | `Ctrl+Return`               | Alt+Enter                  |

Bento tints the selected row and the tab of the place that has the keyboard.

In the Agents list, ↑ and ↓ bring each agent’s tab forward, and what you type goes to the agent on screen.

You should see

Press `Cmd+2`. The selected row of the Agents list is tinted, and the status bar lists the keys that work there. Press `Cmd+2` again and the list hides.

![The Agents list with the keyboard in it, and the status bar listing its keys: Move, Open, Into the Agent, Filter.](/assets/docs/shots/start/keyboard/agents-keys-line.webp)

⌘2 puts the keyboard in the Agents list, and the status bar lists the keys that work there.

## Find anything by typing {#find-anything-by-typing}

Every action is in Search Everywhere (`Shift Shift`), the right-click menus’ too, so a name is enough when you don’t know the key.

* `Shift+Cmd+A` (Ctrl+Shift+A on Linux) is **Find Action**: actions only, each with its key.
* A row that deletes, removes or closes comes only when its name has every word you typed.
* A sentence acts on many things at once: `Shift Shift` then type close idle agents.

You should see

Press `Shift Shift` and type `keyboard`. The row **Keyboard Shortcuts** comes up with its key.

![Search Everywhere on its Actions tab, each action with its key, ⌥⌘1 for Select Space 1.](/assets/docs/shots/start/keyboard/search-actions.webp)

⇧⇧ opens Search Everywhere, where each action shows its key.

## Start agents and answer them {#start-agents-and-answer-them}

1. Press `Cmd+N` (Ctrl+7 on Linux). A sheet opens on the field **What should claude do?** Type the task.
2. Press `Return` for **Start in Background**. Bento makes a worktree (a separate checkout on its own branch), starts the agent there, and you stay where you are. `Cmd+Return` (Ctrl+Enter) is **Start and Open**.
3. Press `Cmd+6` (Ctrl+6) for the Overview. When an agent waits for you, the Overview opens on that agent’s card: its terminal, with the keyboard in it.
4. Answer: type and press Return, or press the digit of a choice on a permission prompt. The card leaves and the next one comes down.
5. `Cmd+↑` skips to the next card and `Cmd+↓` goes back (Ctrl+Up, Ctrl+Down). On a finished agent’s card, `Cmd+Return` (Ctrl+Enter) is **Done**. `Cmd+Z` undoes each move.

A new card takes no key for half a second, and Return and the digits wait a full second on a permission, a plan or a question, so a key meant for the last card can’t answer it.

With the keyboard in a list, `F2` and `Shift+F2` walk the agents that need you. In a terminal, F2 goes to the program.

You should see

The card in front shows its place in the deck in its head, and the Overview’s bar counts the agents: `4 wait for you · 2 finished · 3 working`.

![The Overview with an agent's question on the card in front, 1 of 4 in its head, and the counts in the bar.](/assets/docs/shots/start/keyboard/overview-deck.webp)

⌘6 opens the Overview on a card that waits for you, 1 of 4 in the deck, and the bar counts every agent by state.

## Review and ship a change {#review-and-ship-a-change}

A finished agent proposes its commit, push and pull request as steps that run only after you approve, called an approval card. It comes down in the Overview with two views, **Steps** and **Terminal**. After you approve, **Pull request** and **Merge** follow the pull request it opened.

1. `Opt+Tab` (F6 on Linux) goes to the next view.
2. In **Steps**, `F7` and `Shift+F7` walk the changes, and `Opt+Cmd+↓` and `Opt+Cmd+↑` (Alt+Down, Alt+Up) walk the files. `Shift+Cmd+R` (Ctrl+Shift+R) marks the file reviewed and goes to the next one.
3. `Shift+Cmd+M` (Ctrl+Shift+M) opens a note under the lines, headed like `Note for claude · line 41`. Type it and press `Cmd+Return` (Ctrl+Enter) to keep it.
4. `Cmd+Return` presses the card’s filled button. With notes waiting it reads **Send 2 Notes to claude**. With none it names what runs: **Commit, Push and Open PR**.

Return alone approves nothing that leaves your Mac.

You should see

The card leaves into a balloon that lists its steps as they run: `✓ Committed 9a1f2c0`, then `● Pushing to origin/fix/retry-backoff-regressions`.

![A card in the Overview for the agent Fix the retry backoff regressions: five steps on the left, the first step's diff beside them, and the button Commit, Push and Open PR with ⌘ Return on it.](/assets/docs/shots/start/keyboard/overview-ship.webp)

⌘ Return approves an agent's commit, push and pull request on one card.

## Learn the keys you still click {#learn-the-keys-you-still-click}

| Where Bento shows a key | What you see                                       | When                                                                                                                                                  |
| ----------------------- | -------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| On the buttons          | Each control’s key, drawn on it                    | For as long as you hold `Cmd` (Alt on Linux)                                                                                                          |
| A key tip               | A balloon such as `Select Tab 2 is Ctrl+2`         | The fifth time in a week that you do something by hand and never by its key. One tip a day at most, never in your first two days, and once per action |
| Keyboard Shortcuts      | Every key with your count: `31 by key · 4 by hand` | `Ctrl+Cmd+K` (F1 or Ctrl+Shift+/ on Linux), or the keyboard button in the title bar                                                                   |

![The balloon Select Tab 2 is ⌃2, with Turn Off Key Tips.](/assets/docs/shots/start/keyboard/key-tip.webp)

After the fifth click on the same tab, a key tip names the key that does the same.

Opened from a list, Keyboard Shortcuts starts with that list’s keys, under a heading such as `Here: Agents`. A count in amber is an action you clicked more often than you keyed. The line at the bottom gives your share by keys: `Last 30 days: 72% by keys`.

Search the list by an action’s name, by where it works, or by the key in words (`cmd shift k`).

The first two have a switch in Settings › Keymap: **Keys while Cmd is held** (Alt on Linux) and **Key tips**.

You should see

Open `Ctrl+Cmd+K` at the end of the day. The bottom line reads like `Since Dec 21: 64% by keys`, and the amber counts are the keys to learn next.

![Keyboard Shortcuts with counts on its rows, three in amber, and Since Sep 6: 74% by keys at the foot.](/assets/docs/shots/start/keyboard/keyboard-shortcuts-tally.webp)

⌃⌘K lists how often you keyed and clicked each action, with an amber count where you mostly click and your share of keys at the foot.

## Change a key {#change-a-key}

![Settings › Keymap with the row New Space… selected. The box Keyboard Shortcut holds ⇧⌘T, says it is already assigned to Reopen Closed Tab, and offers Leave and Reassign.](/assets/docs/shots/start/keyboard/change-a-key.webp)

When another action has the key you press, Bento names that action before anything changes.

**Change keys in Settings › Keymap**, at the foot of Keyboard Shortcuts, opens the keymap on the selected action. Open the action’s row, press the new keys, then Return. When another action has that key, Bento asks you to **Leave** it or **Reassign** it.

Bento has over 300 actions, and about 100 of them have no key until you give them one, among them **New Space…**, **Fork Conversation** and **Ship…**.

The Keyboard shortcuts reference lists every action with its macOS and Linux key.
