# Fix a bug from screenshots

> Copy the screenshots of a bug, press ⌘N (Ctrl+7 on Linux), paste them and say what is wrong in one line. An agent starts on the fix in a worktree of its own, and the files you have open stay as they are.

Page: https://bento.threedots.tech/docs/use-cases/fix-bug-from-screenshots/

![The Claude Code in a new worktree sheet in wild-workouts: a one-line bug report with \[Image #1\] and \[Image #2\], and the first screenshot shown under the prompt: a page whose header links wrap on a phone.](/assets/docs/shots/use-cases/fix-bug-from-screenshots/new-worktree-images.webp)

⌘N with two screenshots pasted, each one an `[Image #N]` in the agent's first prompt.

A screenshot says most of what a bug report needs, so one line beside it is enough. Of 4,917 prompts we typed into Claude Code while building Bento, 559 carried a picture.

## Steps from screenshot to fix {#steps-from-screenshot-to-fix}

![The right-click menu of the worktree fix/header-links-wrap, whose agent is done, with the pointer on Ask claude to Ship….](/assets/docs/shots/use-cases/fix-bug-from-screenshots/ask-to-ship.webp)

When the agent is done, **Ask claude to Ship…** in the worktree's menu asks it for the pull request.

1. Copy the screenshot. For several, select the picture files in Finder or a Linux file manager and copy them: up to 20 paste at once.

2. Press `Cmd+N` (Ctrl+7 on Linux). A sheet named after your agent program opens, such as **Claude Code in a new worktree**. Press `Cmd+V` (Ctrl+V on Linux) in its field, **What should claude do?**, and type what is wrong beside `[Image #1]`, the mark of the pasted picture:

   Prompt · the ⌘N field, after the pasted pictureCopy

   ```
   On a phone the header's links wrap: Calendar is cut off at the top and Sign out hangs over the page title. Keep the links in one row, as on desktop, and check both widths.
   ```

3. Press `Return` for **Start in Background**. Bento makes a worktree (a checkout on its own branch, named from your words) and starts the agent there. `Cmd+Return` (Ctrl+Enter) is **Start and Open**, which also takes you to the agent’s tab.

4. Go on with your own work. When the agent finishes or waits for an answer, the pill **Needs you** at the end of the status bar counts it. Click the pill for the list, and a row to go to that agent.

5. Pick **Ask claude to Ship…** in the worktree’s menu. The agent puts its commit, push and pull request on a card, a list of steps that waits for your approval. [Review and ship an agent’s change](/docs/use-cases/review-and-ship/) goes on from there.

When an agent already works on that part of the code, paste into its tab instead: `Cmd+V` (Ctrl+Shift+V on Linux), then your question and Return.

## Screenshot of the fix {#screenshot-of-the-fix}

![The pull request step of claude's card: the title Keep the header's links in one row on a phone, the description, and in it a screenshot of the Trainer hours page with the header's links in one row.](/assets/docs/shots/use-cases/fix-bug-from-screenshots/fix-picture.webp)

You see the agent's screenshot of the fix in the pull request's description before you approve it.

Ask for a picture of the result and you can compare it with the one you pasted before you run the branch. The agent needs a way to draw your app, such as a screenshot test or a browser tool.

Prompt · the agent's tabCopy

```
Fix it, take a screenshot of the fixed view and put it in the pull request description.
```

The agent adds the file to the step that opens the pull request. The card draws the picture where GitHub or GitLab will show it, and Bento uploads nothing before you approve.

## Limits of a paste {#limits-of-a-paste}

* A picture can be up to 32 MB. Bento leaves a larger one out and says so.
* PNG, JPEG, GIF and WebP go as they are. For a HEIC photo from a phone, Bento asks first on a menu, then converts it to JPEG.
* A shell tab with no agent in it takes text only.
* Hover `[Image #1]` in the agent’s tab to see the picture again. In Codex and OpenCode that works for pictures Bento delivered, such as the first prompt of a new worktree.

![An agent's answer in a terminal tab, with the pointer on \[Image #1\] and the pasted screenshot shown over it.](/assets/docs/shots/use-cases/fix-bug-from-screenshots/image-hover.webp)

Hover `[Image #1]` to see which screenshot the agent answered.

[Prompts, pictures and files](/docs/guides/prompts-pictures-files/) has every format, the paste menu and what differs in a sandbox.
