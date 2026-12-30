# The Branch window: what a branch changed, and against which main

> See every change on a branch (committed or uncommitted) and choose what to compare it against: local main, origin/main, or Bento's automatic pick.

Page: https://bento.threedots.tech/docs/guides/branch/

The Branch window lists everything the current worktree branch has changed since diverging from its base. Press `Cmd+3` (Ctrl+3 on Linux) to open it. It reads from local git, so it works offline without GitHub.

## Committed or not {#committed-or-not}

![The Branch window on fix/retry-backoff-regressions, compared with master: All 4, Committed 2 and Not committed 2, then four files, two of them with a dashed commit icon. The foot reads 2 files still not committed, with Commit….](/assets/docs/shots/guides/branch/branch-all.webp)

**All** lists four files here. The two with a dashed icon aren't committed yet.

The filter over the files controls which changes are listed:

* **All** shows every change on the branch, including uncommitted edits, new files, and deletions on disk. Git-ignored files are excluded. Files with uncommitted changes show a dashed commit icon.
* **Committed** shows only committed changes, matching what a pull request would include.
* **Not committed** matches the list shown in the Commit window.

Every worktree opens in **All** mode by default. When uncommitted files exist, the bottom bar shows the count and a **Commit…** button that opens the Commit window. Pull requests still include committed changes only.

Click any file to open its diff. In **All** and **Not committed** modes, the right side is the live file on disk and can be edited directly.

## The base {#the-base}

The base is the branch your changes are compared against. It appears beside the branch name as “compared with **main**” and defaults to the repository’s default branch. Click it to pick a different base; Bento remembers your choice per worktree.

The default branch appears up to three times in the picker:

| Option                | Compared against                                                                                            |
| --------------------- | ----------------------------------------------------------------------------------------------------------- |
| **main · automatic**  | Your local `main` or `origin/main`, whichever your branch diverged from more recently. This is the default. |
| **main · local only** | Your local `main`, even if `origin/main` is ahead.                                                          |
| **origin/main**       | The `main` last fetched from `origin`, even if your local `main` is ahead.                                  |

With **automatic**, a small **local** or **origin** badge beside the name shows which ref Bento chose. If you branched from an unpushed local `main`, it uses **local**; if you rebased onto `origin/main` without updating your local `main`, it uses **origin**.

Using **local only** can show commits that aren’t yours if your local `main` is behind and your branch includes newer commits from `origin`.

## On main itself {#on-main-itself}

On `main`, Bento compares against `origin/main`. **Committed** shows unpushed commits, and **Not committed** shows local edits on disk. If there is no remote, only uncommitted changes are shown.
