# Prompts, pictures and files

> Paste up to 20 images at once into a prompt, pass files by path, open clickable file paths from terminal output, and attach images or videos to pull requests.

Page: https://bento.threedots.tech/docs/guides/prompts-pictures-files/

Copy a screenshot, click an agent’s tab, and press `Cmd+V` (Ctrl+Shift+V on Linux). The prompt shows `[Image #1]`. Type your question next to it and press Return.

![An agent's answer in a terminal tab, with the pointer on \[Image #1\] and the pasted screenshot shown over it.](/assets/docs/shots/guides/prompts-pictures-files/image-hover.webp)

A pasted screenshot appears as `[Image #1]` in the prompt. Hover over it to preview the image.

The same shortcut works in Claude Code, Codex, and OpenCode tabs, in chat with the Concierge (the assistant that runs Bento for you), and in shell tabs where you launched an agent by typing its command. It works whether the agent runs on this Mac, in a sandbox, or on a remote environment (another machine where Bento runs agents).

A plain shell tab with no agent accepts text only. If your clipboard holds an image, Bento displays `Nothing to paste in a shell: the clipboard holds an image.`

## Paste several pictures {#paste-several-pictures}

![An agent's prompt that starts with \[Image #1\] \[Image #2\] \[Image #3\], followed by the words The header's links wrap on a phone.](/assets/docs/shots/guides/prompts-pictures-files/pasted-pictures.webp)

Pasting three images inserts three `[Image #N]` tokens in the order you copied them.

Select multiple images in Finder or a Linux file manager, copy them, and press `Cmd+V` in the agent’s tab. Bento attaches them in the order you copied them: `[Image #1]`, `[Image #2]`, and so on. Finder also places the file names on the clipboard as text, which Bento ignores.

One paste

* Pictures

  20Bento pastes the first 20 and reports `20 of 23 pictures pasted: up to 20 paste at once.`

* Wait for the agent program to show a picture attached

  10 secondsBento pastes images one at a time. If one doesn't appear, a notification names the file and ends with `didn't attach in claude: paste it again.`

## Formats and sizes {#formats-and-sizes}

Claude Code, Codex, and OpenCode accept the same four image formats. Bento converts other formats automatically before passing them to the agent.

* Size of one picture

  32 MBLarger files are skipped: `Screenshot 1.png wasn't pasted: 41 MB, up to 32 MB pastes.`

* Long side of a converted picture

  2,400 pxOn macOS, Bento also fixes image orientation. On Linux, Bento scales down PDF pages only.

| You copy                         | The agent gets                                             |
| -------------------------------- | ---------------------------------------------------------- |
| PNG, JPEG, GIF, WebP             | The file as-is                                             |
| HEIC, HEIF, AVIF (camera photos) | Converted to JPEG                                          |
| TIFF, BMP                        | Converted to PNG                                           |
| PDF                              | Its path, or up to its first 20 pages as PNGs (you choose) |
| Any other file                   | Its path, inserted as text in the prompt                   |

When copied files include formats other than PNG, JPEG, GIF, or WebP, Bento opens a menu at the cursor explaining why (for example, `claude doesn't take HEIC`). Press Return for the first option, a number key for any option, or `Esc` for **Paste Nothing**.

| Row                                        | What Bento pastes                                      |
| ------------------------------------------ | ------------------------------------------------------ |
| `Attach 3 Pictures, IMG_0412.HEIC as JPEG` | Two screenshots and the converted photo                |
| `Type 3 Names`                             | The three file names as text (`Type 3 Paths` on Linux) |
| `Attach 4 Pages of login-notes.pdf`        | The PDF pages as four images                           |
| `Give login-notes.pdf as a Path`           | The PDF path so the agent can read it as a file        |

![The menu under the prompt: claude doesn't take HEIC, then Attach 3 Pictures, IMG_0412.HEIC as JPEG.](/assets/docs/shots/guides/prompts-pictures-files/paste-menu-heic.webp)

When you copy two screenshots and an iPhone photo in Finder, Bento asks before converting the photo and explains why in the header.

On Linux, Bento reads the clipboard with `wl-clipboard` (Wayland) or `xclip` (X11), converts photos with libheif’s `heif-convert`, and renders PDF pages with Poppler’s `pdftoppm` and `pdfinfo`. Without `heif-convert`, the menu reports that the photo `can't be read here`; without Poppler, PDFs are pasted as paths.

## See a pasted picture again {#see-a-pasted-picture-again}

![The card of \[Image #1\] over an agent's terminal: the pasted screenshot, and under it Image 1 · 840×600 and Cmd Editor · Opt+Cmd Default App.](/assets/docs/shots/guides/prompts-pictures-files/image-card.webp)

The preview popup shows the image dimensions and click shortcuts.

Hover over `[Image #N]` in an agent’s tab to preview the image, its number and dimensions (`Image 1 · 1024×900`), and click shortcuts (`Cmd Editor · Opt+Cmd Preview`). ⌘-click opens the image in Bento’s editor, and ⌥⌘-click opens it in your default system app (Ctrl and Ctrl+Alt on Linux).

Which images have previews depends on the agent program.

* Claude Code

  Every image you have sent. Bento reads them from Claude Code’s conversation file; if that takes more than 3 seconds, the preview shows `reading claude's conversation…`.

  An image still in the prompt has a preview when Bento pasted it as a file (for example, when pasting multiple images at once or pasting into a sandbox).

* Codex

  Images that Bento attached to a message, such as the first prompt of a new worktree. Images you pasted directly into the tab yourself don’t have previews.

* OpenCode

  Images that Bento attached to a message, such as the first prompt of a new worktree. Images you pasted directly into the tab yourself don’t have previews.

## Start a worktree with pictures {#start-a-worktree-with-pictures}

`Cmd+N` (Ctrl+7 on Linux) opens a sheet to start an agent in a new worktree (a separate checkout on its own branch). Its **What should claude do?** field supports pasted images just like an agent tab: `Cmd+V` (Ctrl+V on Linux) inserts `[Image #1]` at the cursor, hovering shows a preview, and Delete or Backspace next to a token removes it.

![The Claude Code in a new worktree sheet with \[Image #1\] in the prompt and its picture shown under the pointer.](/assets/docs/shots/guides/prompts-pictures-files/new-worktree-images.webp)

Each screenshot pasted into a new worktree prompt appears as `[Image #N]` with a hover preview.

Bento saves pasted images immediately, so drafts keep their images if you press `Esc` or restart Bento. The new agent receives them with its first prompt. If the agent program doesn’t attach one, a notification such as `claude in watermill / try-otel-tracing didn't take [Image #1]` appears with a **Show Tab** button so you can paste it again.

An agent starting another agent can pass PNG, JPEG, GIF, or WebP files from its own worktree via the `images` argument of `create_worktrees`. Those images appear on the approval card (the list of steps you approve).

## Attach pictures to a pull request {#attach-pictures-to-a-pull-request}

Ask the agent to include files when opening a pull request, posting a comment, or creating an issue:

PromptCopy

```
Fix it, take a screenshot of the fixed view and put it in the pull request description.
```

The agent can reference any file in its worktree, committed or not. On the approval card, Bento renders each image as GitHub or GitLab will display it (and videos as a still frame with duration), with an × button to remove any attachment. Nothing is uploaded until you approve.

![A card where claude wants to post 2 comments on GitHub, with a screenshot drawn in the reply.](/assets/docs/shots/guides/prompts-pictures-files/comment-card-pictures.webp)

An agent's reply with two screenshots and a video attached, ready for approval.

You can also press `Cmd+V` directly in any text field Bento sends to GitHub or GitLab (pull request descriptions, comments, or reviews). With an image on the clipboard, or images and videos copied in Finder, Bento inserts `![pasted-1](pasted-1.png)` at the cursor (or a video file name on its own line), and **Preview** shows them inline. Bento uploads the files when you submit and won’t post if an upload fails.

Attachments

* Pictures

  PNG, JPEG, GIF, WebP, SVGUp to 10 MB each on GitHub

* Videos

  MP4, MOV, WebMUp to 100 MB each on GitHub (the paid plan limit). Bento can't detect your plan, so GitHub will reject videos larger than your plan allows.

* Size on GitLab

  Your GitLab's own limitBento checks the file type only. GitLab returns HTTP 413 if a file exceeds its limit.

* Who can open them

  People who can read the repositoryOn GitLab, private projects restrict attachments to people with project access.

* From an agent

  Files inside its worktreeBento never follows symlinks outside the worktree.

## Pictures in sandboxes and remote environments {#pictures-in-sandboxes-and-remote-environments}

An agent inside a sandbox can’t read your clipboard directly. Bento copies each image into a folder the agent’s tab can read and pastes that file path, which the agent program then attaches as an image. Files pasted as paths are copied into the same folder.

| Where the agent runs     | Where Bento stores the image                                                   | Images kept |
| ------------------------ | ------------------------------------------------------------------------------ | ----------- |
| This Mac with no sandbox | Bento’s prompt-images folder (a single screenshot uses the clipboard directly) | 100         |
| The Mac sandbox          | The tab’s paste folder on this Mac                                             | 50 per tab  |
| Docker or the Private VM | The tab’s paste folder, mounted read-only at `/opt/bento/paste`                | 50 per tab  |
| A remote environment     | A `bento-paste` folder on that machine                                         | 50 per tab  |

Once the limit is reached, Bento deletes the oldest images.

Text that an agent copies inside a sandbox with `pbcopy` or `xclip` goes to your clipboard, up to 32 MB. On a remote environment, this happens automatically only if you clicked or typed in the agent’s tab within the previous 2 seconds; otherwise a bar above the terminal says `claude copied 412 characters` and waits for you to click **Copy**.

See [The sandbox](/docs/how-it-works/sandbox/) for what else a sandboxed agent can and can’t access.

## Drag and drop files {#drag-and-drop-files}

![The Files list of a worktree with the folder docs outlined and the folder inside it tinted, while files from Finder are held over it.](/assets/docs/shots/guides/prompts-pictures-files/finder-drop.webp)

Files dragged from Finder are copied into the outlined folder.

| Drag                 | Onto                        | Result                                                   |
| -------------------- | --------------------------- | -------------------------------------------------------- |
| Files from Finder    | A folder in a file tree     | Copies them into the folder. Hold ⌘ to move them instead |
| Files from Finder    | A file path input field     | Fills in the first file’s path                           |
| A folder from Finder | Anywhere else on the window | Adds it as a space                                       |
| Rows in a file tree  | An agent or shell terminal  | Types the file paths, just like Terminal                 |

Dropping files from Finder onto an agent tab does nothing. Copy them in Finder and press `Cmd+V` in the tab instead. A folder dropped there is added as a space.

Bento doesn’t copy Finder files into a worktree on a remote environment; it shows `This folder is on` followed by the environment’s name. Drag-and-drop from a file manager is supported on macOS only.

## Open files from their paths {#open-files-from-their-paths}

File paths printed by an agent or command in a terminal are clickable links. Hover over a path to see where each click opens it, such as `Cmd Editor · Opt+Cmd GoLand` (Ctrl and Ctrl+Alt on Linux).

| Path target                                      | ⌘-click                                                                            | ⌥⌘-click                    |
| ------------------------------------------------ | ---------------------------------------------------------------------------------- | --------------------------- |
| A single file                                    | Opens it in Bento’s editor, jumping to the line number if present (`router.go:41`) | Opens it in its default app |
| A name matching several files                    | Opens a picker (`Pick of 4 files`); press a number key to choose                   |                             |
| A folder in a worktree                           | Reveals it in Files                                                                | Reveals it in Finder        |
| An executable file, such as `.command` or `.pkg` | Reveals it in Finder (Bento never runs it)                                         | Same                        |

![An agent's answer with message/router/middleware/retry.go underlined under the pointer, and the hint Cmd Editor · Opt+Cmd GoLand above it.](/assets/docs/shots/guides/prompts-pictures-files/link-hover.webp)

Hovering a path in a terminal shows where each click will open it.

Paths that match no file stay plain text. Paths in rendered Markdown, such as an agent’s report, are links too.

## Read and edit Markdown files {#read-and-edit-markdown-files}

A Markdown file opens in the editor in one of four layouts. The switch at the right end of the bar above the file changes the layout of that tab.

| Layout       | What you see                                           |
| ------------ | ------------------------------------------------------ |
| **Source**   | The file’s text                                        |
| **Split**    | The source, with the rendered text beside it           |
| **Live**     | The rendered text with a caret in it. You type into it |
| **Rendered** | The rendered text, read-only                           |

In Rendered, `Shift+Cmd+V` (Ctrl+Shift+V on Linux) goes to the layout you last edited in, Source at first. Pressed there, it goes back to Rendered. A new tab opens in Rendered until you pick another layout in Settings › Editor › Opens in. A tab with no caret gets one in Live, at the first text on screen.

![RETRY.md in the Live layout: a rendered heading, list and table, and the caret in the bold word Multiplier, whose two asterisks show on each side.](/assets/docs/shots/guides/prompts-pictures-files/live-markdown.webp)

In **Live**, a bold word shows its marks while the caret is in it.

Live hides Markdown’s marks except where you work:

* With the caret in a heading, or in or next to a bold word or a link, its marks show.
* With the caret in a table, a code block or a diagram, its source shows in its place.
* A selection shows the source of every block it touches.

`Cmd+C` in Live copies the Markdown, and **Copy as Plain Text** in the right-click menu leaves the marks out. A click places the caret, so a link takes a ⌘-click (Ctrl-click on Linux).

Several carets, Replace… and Vim keys work in Source. To comment on lines, use Source or Rendered.

## View picture files {#view-picture-files}

Opening an image file displays it in the editor, and diffs compare images before and after in **Side by side** or **Onion skin** mode.

* Largest file shown

  20 MBLarger files display `Too large to preview`.

* On macOS and Linux

  PNG, JPEG, GIF, WebP, BMP, TIFF

* On macOS only

  HEIC, HEIF, AVIF, ICO, SVGSVGs can be viewed as rendered images or as source code.

![An editor tab showing icon.png, with its size, 1024×1024, above the picture.](/assets/docs/shots/guides/prompts-pictures-files/editor-png.webp)

A PNG open in an editor tab, with its dimensions shown above the image.
