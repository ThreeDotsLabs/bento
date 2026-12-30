# Bring your setup from another editor or tmux

> Paste your editor or tmux config into the Concierge to apply matching shortcuts, fonts, and project spaces in Bento, and see what has no equivalent.

Page: https://bento.threedots.tech/docs/use-cases/bring-your-setup/

Bento doesn’t have a built-in config importer. Instead, paste your config files into the Concierge and it applies every matching Bento setting.

![The Concierge's card: its head says the change to Keymap › Shortcut: Prefix Key lets its agents do more, and four rows give each new value with the old one: Keymap preset Prefix, was JetBrains; Shortcut: Prefix Key ctrl+b, was ctrl+a, with an amber struck-out shield; Terminal Size (points) 14, was 13; Editor Vim motions On, was Off.](/assets/docs/shots/use-cases/bring-your-setup/settings-card.webp)

The four matching settings appear on one approval card so you can apply them together.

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

By default, every proposed change waits on one card. Uncheck any rows you don’t want, then approve.

## What comes over {#what-comes-over}

| From your setup                                            | In Bento                                                                                                                                        |
| ---------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| tmux prefix and pane shortcuts                             | The **Prefix** keymap with your prefix key. Split panes already use tmux shortcuts. Switching keymaps resets custom shortcuts you set manually. |
| Single shortcuts                                           | One shortcut per action. The default keymap is JetBrains.                                                                                       |
| Font size, light or dark mode, Vim motions, format on save | Matching Bento settings.                                                                                                                        |
| Your projects                                              | A space for each folder you list.                                                                                                               |
| Windows from a tmux session                                | Shell tabs with each command pre-filled (not yet run), plus empty splits beside them.                                                           |

Bento automatically uses your existing Claude Code setup in `~/.claude` and detects worktrees you already created with git.

## What stays behind {#what-stays-behind}

* Color themes, and fonts other than JetBrains Mono and Source Code Pro.
* Extensions, snippets, and debugger configurations.
* Multi-key chord shortcuts (except those using the prefix key).
* MCP servers configured in Cursor or VS Code.
* Sign-ins and API keys (add these in Settings › Accounts).
