# Bring your setup from another editor or tmux

> Paste your config into the Concierge. It sets the keys, fonts and projects that Bento has a setting for, and lists what has none.

Page: https://bento.threedots.tech/docs/use-cases/bring-your-setup/

Bento has no importer. You paste your config into the Concierge, and it sets what Bento has a setting for.

![The Concierge's card: its head says the change to Keymap › Shortcut: Prefix Key lets its agents do more, and four rows give each new value with the old one: Keymap preset Prefix, was JetBrains; Shortcut: Prefix Key ctrl+b, was ctrl+a, with an amber mark; Terminal Size (points) 14, was 13; Editor Vim motions On, was Off.](/assets/docs/shots/use-cases/bring-your-setup/settings-card.webp)

The four settings the Concierge found wait on one card, and one button applies them.

## Prompt to paste {#prompt-to-paste}

Prompt · the ConciergeCopy

```
I'm coming from {EDITOR} and tmux. My configs are below. Set Bento up to match what it can, and tell me what has no counterpart. Then add {FOLDERS} as spaces.

{CONFIGS}
```

* *{EDITOR}*

  VS Code, Zed, a JetBrains IDE or another editor.

* *{FOLDERS}*

  The folders of your projects, such as \~/src/shop and \~/src/api.

* *{CONFIGS}*

  The files themselves, pasted: \~/.tmux.conf, your editor's settings and key bindings.

By default every change waits on one card. Untick the rows you don’t want, then approve.

## What comes over {#what-comes-over}

| From your setup                                       | In Bento                                                                                                                               |
| ----------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| tmux’s prefix and pane keys                           | The **Prefix** keymap with your prefix key. Splits already use tmux’s keys. Switching the keymap resets shortcuts you changed by hand. |
| Single shortcuts                                      | A key per action. The default keymap is JetBrains’.                                                                                    |
| Font size, light or dark, Vim motions, format on save | The same settings.                                                                                                                     |
| Your projects                                         | A space for each folder you name.                                                                                                      |
| A tmux session’s windows                              | Shell tabs with each command typed and not run, and empty splits beside them.                                                          |

Bento already uses Claude Code’s own setup in `~/.claude` and lists the worktrees you made with git.

## What stays behind {#what-stays-behind}

* Colour themes, and fonts other than JetBrains Mono and Source Code Pro.
* Extensions, snippets and debugger configs.
* Shortcuts of two key presses, except those behind the prefix.
* MCP servers from Cursor or VS Code.
* Sign-ins and keys: add them in Settings › Accounts.
