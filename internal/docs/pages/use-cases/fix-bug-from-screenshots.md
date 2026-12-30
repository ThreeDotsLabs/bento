# Fix a bug from screenshots

> Copy screenshots of a bug, press ⌘N (Ctrl+7 on Linux), paste them, and describe what is wrong in one line. An agent starts working on the fix in its own worktree without touching your open files.

Page: https://bento.threedots.tech/docs/use-cases/fix-bug-from-screenshots/

![The Claude Code in a new worktree sheet in wild-workouts: a one-line bug report with \[Image #1\] and \[Image #2\], and the first screenshot shown under the prompt: a page whose header links wrap on a phone.](/assets/docs/shots/use-cases/fix-bug-from-screenshots/new-worktree-images.webp)

Press ⌘N and paste two screenshots; each appears as `[Image #N]` in the agent's first prompt.

A screenshot usually shows most of what’s wrong, so a single line of text beside it is enough. Out of 4,917 prompts we typed into Claude Code while building Bento, 559 included an image.

## Steps from screenshot to fix {#steps-from-screenshot-to-fix}

![The right-click menu of the worktree fix/header-links-wrap, whose agent is done, with the pointer on Ask claude for a Pull Request.](/assets/docs/shots/use-cases/fix-bug-from-screenshots/ask-to-ship.webp)

When the agent finishes, choose **Ask claude for a Pull Request** from the worktree menu to prepare a pull request.

1. Copy the screenshot. For multiple screenshots, select the image files in Finder or a Linux file manager and copy them (up to 20 at once).

2. Press `Cmd+N` (Ctrl+7 on Linux). A sheet opens named after your agent program, such as **Claude Code in a new worktree**. Press `Cmd+V` (Ctrl+V on Linux) in **What should claude do?**, then describe what is wrong next to `[Image #1]`:

   Prompt · the ⌘N field, after the pasted pictureCopy

   ```
   On a phone the header's links wrap: Calendar is cut off at the top and Sign out hangs over the page title. Keep the links in one row, as on desktop, and check both widths.
   ```

3. Press `Return` for **Start in Background**. Bento creates a worktree (a separate checkout on its own branch, named from your prompt) and starts the agent there. Press `Cmd+Return` (Ctrl+Enter) for **Start and Open** to jump straight to the agent’s tab.

4. Continue with your own work. When the agent finishes or needs input, the **Needs you** pill in the status bar counts it. Click the pill to see the list, then click a row to jump to that agent.

5. Choose **Ask claude for a Pull Request** from the worktree’s menu. The agent puts its commit, push, and pull request on an approval card (a list of steps waiting for your approval). See [Review and ship an agent’s change](/docs/use-cases/review-and-ship/) for the next steps.

If an agent is already working on that area of the codebase, paste directly into its tab instead: press `Cmd+V` (Ctrl+Shift+V on Linux), type your question, and press Return.

## Screenshot of the fix {#screenshot-of-the-fix}

![The pull request step of claude's card: the title Keep the header's links in one row on a phone, the description, and in it a screenshot of the Trainer hours page with the header's links in one row.](/assets/docs/shots/use-cases/fix-bug-from-screenshots/fix-picture.webp)

The agent's screenshot of the fix appears in the pull request description before you approve.

Ask the agent for a screenshot of the result so you can compare before and after without running the branch yourself. The agent needs a way to render your app, such as a screenshot test or a browser tool.

Prompt · the agent's tabCopy

```
Fix it, take a screenshot of the fixed view and put it in the pull request description.
```

The agent attaches the image to the pull request step. The approval card previews the image as GitHub or GitLab will display it, and nothing is uploaded until you approve.

## Limits of a paste {#limits-of-a-paste}

* Images can be up to 32 MB each; larger files are skipped with a notice.
* PNG, JPEG, GIF, and WebP are attached as-is. For HEIC photos from a phone, Bento asks first in a menu and converts them to JPEG.
* Plain shell tabs without an agent accept text only.
* Hover over `[Image #1]` in an agent tab to preview the image again. In Codex and OpenCode, previews work for images Bento delivered, such as the first prompt of a new worktree.

![An agent's answer in a terminal tab, with the pointer on \[Image #1\] and the pasted screenshot shown over it.](/assets/docs/shots/use-cases/fix-bug-from-screenshots/image-hover.webp)

Hover over `[Image #1]` to see which screenshot the agent is responding to.

See [Prompts, pictures and files](/docs/guides/prompts-pictures-files/) for all supported formats, the paste menu, and sandbox details.
