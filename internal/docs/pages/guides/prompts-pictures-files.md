# Prompts, pictures and files

> A screenshot with one question tells an agent more than a paragraph of description. Paste up to 20 pictures at once, hand over files by their paths, and attach pictures and videos to a pull request.

Page: https://bento.threedots.tech/docs/guides/prompts-pictures-files/

Copy a screenshot, click an agent’s tab and press `Cmd+V` (Ctrl+Shift+V on Linux). The prompt shows `[Image #1]`. Type your question beside it and press Return.

![An agent's answer in a terminal tab, with the pointer on \[Image #1\] and the pasted screenshot shown over it.](/assets/docs/shots/guides/prompts-pictures-files/image-hover.webp)

A pasted screenshot is `[Image #1]` in the prompt. Hover it to see the picture again.

The same key works in a Claude Code, Codex or OpenCode tab, in the chat with the Concierge (the assistant that runs Bento for you), and in a shell tab where you started an agent by typing its name. The agent can run on this Mac, in a sandbox or on a remote environment (another machine that Bento runs agents on).

A shell tab with no agent in it takes text only. With a picture on the clipboard, Bento says `Nothing to paste in a shell: the clipboard holds an image.`

## Paste several pictures {#paste-several-pictures}

![An agent's prompt that starts with \[Image #1\] \[Image #2\] \[Image #3\], followed by the words The header's links wrap on a phone.](/assets/docs/shots/guides/prompts-pictures-files/pasted-pictures.webp)

One paste of three pictures puts three `[Image #N]` in the prompt, numbered in the order you copied them.

Select the pictures in Finder or in a Linux file manager and copy them, then press `Cmd+V` in the agent’s tab. Bento attaches each picture in the order you copied it: `[Image #1]`, `[Image #2]` and so on. Finder also puts the files’ names on the clipboard as text, and Bento leaves the names out.

One paste

* Pictures

  20Bento pastes the first 20 and says `20 of 23 pictures pasted: up to 20 paste at once.`

* Wait for the agent program to show a picture attached

  10 secondsBento pastes the pictures one at a time. When one never shows, a balloon names the file and ends `didn't attach in claude: paste it again.`

## Formats and sizes {#formats-and-sizes}

Claude Code, Codex and OpenCode take the same four formats. Bento converts the others before the agent gets them.

* Size of one picture

  32 MBBento leaves a larger one out: `Screenshot 1.png wasn't pasted: 41 MB, up to 32 MB pastes.`

* Long side of a converted picture

  2,400 pxOn a Mac, Bento also turns the picture upright. On Linux, Bento scales down PDF pages only.

| You copy                             | The agent gets                                               |
| ------------------------------------ | ------------------------------------------------------------ |
| PNG, JPEG, GIF, WebP                 | The file as it is                                            |
| HEIC, HEIF, AVIF (a camera’s photos) | A JPEG                                                       |
| TIFF, BMP                            | A PNG                                                        |
| PDF                                  | Its path, or each of its first 20 pages as a PNG. You choose |
| Any other file                       | Its path, as words in the prompt                             |

When files you copied include anything but those four formats, Bento asks first, on a menu at the cursor. The menu’s head says why (`claude doesn't take HEIC`). Return picks the first row, a digit picks any row, and `Esc` is **Paste Nothing**.

| Row                                        | What Bento pastes                                      |
| ------------------------------------------ | ------------------------------------------------------ |
| `Attach 3 Pictures, IMG_0412.HEIC as JPEG` | Two screenshots and the photo, converted               |
| `Type 3 Names`                             | The three file names as text (`Type 3 Paths` on Linux) |
| `Attach 4 Pages of login-notes.pdf`        | The PDF’s pages as four pictures                       |
| `Give login-notes.pdf as a Path`           | The PDF’s path, for the agent to read as a file        |

![The menu under the prompt: claude doesn't take HEIC, then Attach 3 Pictures, IMG_0412.HEIC as JPEG.](/assets/docs/shots/guides/prompts-pictures-files/paste-menu-heic.webp)

With two screenshots and an iPhone photo copied in Finder, Bento asks before it converts the photo, and the menu's first line says why.

On Linux, Bento reads the clipboard with `wl-clipboard` (Wayland) or `xclip` (X11), converts photos with libheif’s `heif-convert`, and draws PDF pages with Poppler’s `pdftoppm` and `pdfinfo`. Without `heif-convert` the menu says that the photo `can't be read here`, and without Poppler a PDF goes as its path.

## See a pasted picture again {#see-a-pasted-picture-again}

![The card of \[Image #1\] over an agent's terminal: the pasted screenshot, and under it Image 1 · 840×600 and ⌘ Editor · ⌥⌘ Default App.](/assets/docs/shots/guides/prompts-pictures-files/image-card.webp)

The card under the picture says its size and what each click opens it in.

Rest the pointer on `[Image #N]` in an agent’s tab. A card shows the picture, its number and size (`Image 1 · 1024×900`), and where a click takes it: `⌘ Editor · ⌥⌘ Preview`. ⌘-click opens the picture in Bento’s editor, and ⌥⌘-click in the application your system uses for it (Ctrl and Ctrl+Alt on Linux).

Which pictures have a card depends on the agent program.

* Claude Code

  Every picture you have sent. Bento reads them from Claude Code’s conversation file, and when that takes more than 3 seconds the card says `reading claude's conversation…`.

  A picture still in the prompt has a card when Bento pasted it as a file: one of several pasted at once, or any picture pasted into a sandbox.

* Codex

  The pictures that Bento delivered with a message, such as the first prompt of a new worktree. A picture that you pasted into the tab and sent yourself has no card.

* OpenCode

  The pictures that Bento delivered with a message, such as the first prompt of a new worktree. A picture that you pasted into the tab and sent yourself has no card.

## Start a worktree with pictures {#start-a-worktree-with-pictures}

`Cmd+N` (Ctrl+7 on Linux) opens a sheet that starts an agent in a new worktree (a separate checkout on its own branch). Its field, **What should claude do?**, takes pictures as an agent’s tab does: `Cmd+V` (Ctrl+V on Linux) puts `[Image #1]` at the cursor, and hovering the token shows the picture. Delete or Backspace beside a token removes it whole.

![The Claude Code in a new worktree sheet with \[Image #1\] in the prompt and its picture shown under the pointer.](/assets/docs/shots/guides/prompts-pictures-files/new-worktree-images.webp)

Each screenshot pasted into a new worktree's first prompt becomes an `[Image #N]`, and hovering one shows the picture.

Bento saves each picture when you paste it, so a draft keeps its pictures after `Esc` and after a restart. The new agent gets them with its first prompt. If the agent program never shows one as attached, a balloon such as `claude in watermill / try-otel-tracing didn't take [Image #1]` offers **Show Tab**. Paste the picture into that tab again.

An agent that starts another agent passes pictures in the `images` argument of `create_worktrees`: PNG, JPEG, GIF or WebP files of its own worktree. You see them on the list of steps you approve, called a card.

## Attach pictures to a pull request {#attach-pictures-to-a-pull-request}

Ask the agent, and it adds the files to the step that opens the pull request, posts a comment or opens an issue.

PromptCopy

```
Fix it, take a screenshot of the fixed view and put it in the pull request description.
```

The agent names files of its worktree, committed or not. The agent’s card draws each file where GitHub or GitLab will show it, a video as a still with its length, and each has an × that leaves it out. Bento uploads nothing before you approve.

![A card where claude wants to post 2 comments on GitHub, with a screenshot drawn in the reply.](/assets/docs/shots/guides/prompts-pictures-files/comment-card-pictures.webp)

An agent's reply with two screenshots and a video attached, on the card you approve.

By hand, press `Cmd+V` in a text that Bento sends to GitHub or GitLab: a pull request’s description, a comment, a review. With a picture on the clipboard, or pictures and videos copied in Finder, Bento types `![pasted-1](pasted-1.png)` at the cursor, or a video’s file name on a line of its own, and **Preview** shows them in place. Bento uploads the files when you send the text, and posts nothing if one upload fails.

Attachments

* Pictures

  PNG, JPEG, GIF, WebP, SVGUp to 10 MB each on GitHub

* Videos

  MP4, MOV, WebMUp to 100 MB each on GitHub, the limit of a paid plan. Bento can't tell your plan, so GitHub refuses a video that is too large for yours.

* Size on GitLab

  Your GitLab's own limitBento checks the type only. GitLab answers HTTP 413 to a file over its limit.

* Who can open them

  People who can read the repositoryOn GitLab, a private project keeps them to the people who can see the project.

* From an agent

  Files inside its worktreeBento never follows a link that leads out of the worktree.

## Pictures in sandboxes and remote environments {#pictures-in-sandboxes-and-remote-environments}

An agent in a sandbox can’t read your clipboard. Bento copies each picture into a folder that the agent’s tab can read and pastes the file’s path there, and the agent program attaches that file as a picture. Bento copies a file that you paste as a path into the same folder.

| Where the agent runs     | Where Bento puts the picture                                                                                        | Pictures kept |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------- | ------------- |
| This Mac with no sandbox | Bento’s folder for prompt pictures. One screenshot alone goes nowhere: the agent program reads the clipboard itself | 100           |
| The Mac sandbox          | The tab’s paste folder on this Mac                                                                                  | 50 per tab    |
| Docker or the Private VM | The tab’s paste folder, read-only inside as `/opt/bento/paste`                                                      | 50 per tab    |
| A remote environment     | A `bento-paste` folder on that machine                                                                              | 50 per tab    |

Past that count, Bento deletes the oldest pictures.

Text that an agent copies inside a sandbox with `pbcopy` or `xclip` lands on your clipboard, up to 32 MB. On a remote environment that happens only if you clicked or typed in the agent’s tab in the 2 seconds before. Otherwise a bar over the terminal says `claude copied 412 characters` and waits for you to press **Copy**.

[The sandbox](/docs/how-it-works/sandbox/) says what else an agent in a sandbox can and can’t reach.

## Drag and drop files {#drag-and-drop-files}

![The Files list of a worktree with the folder docs outlined and the folder inside it tinted, while files from Finder are held over it.](/assets/docs/shots/guides/prompts-pictures-files/finder-drop.webp)

Files that you drag from Finder go into the folder that is outlined.

| You drag            | Onto                             | Bento                                            |
| ------------------- | -------------------------------- | ------------------------------------------------ |
| Files from Finder   | A folder in a file tree          | Copies them into the folder. Hold ⌘ to move them |
| Files from Finder   | A field that takes a file’s path | Fills in the first file’s path                   |
| Rows of a file tree | An agent’s or a shell’s terminal | Types the files’ paths, as Terminal does         |

A drop from Finder on an agent’s tab does nothing. Copy the files in Finder and press `Cmd+V` in the tab instead.

Bento doesn’t put Finder’s files into a worktree on a remote environment: it says `This folder is on` and the environment’s name. Drops from a file manager work on macOS only.

## Open files from their paths {#open-files-from-their-paths}

A path that an agent or a command prints in a terminal is a link. Rest the pointer on the path and a line says where each click goes, such as `⌘ Editor · ⌥⌘ GoLand` (Ctrl and Ctrl+Alt on Linux).

| The path names                                                 | ⌘-click                                                                        | ⌥⌘-click                        |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------ | ------------------------------- |
| One file                                                       | Opens it in Bento’s editor, at the line when the path has one (`router.go:41`) | Opens it in its own application |
| A name that several files have                                 | Opens a list, `Pick of 4 files`. A digit picks                                 |                                 |
| A folder of a worktree                                         | Shows it in Files                                                              | Shows it in Finder              |
| A file your system would run, such as a `.command` or a `.pkg` | Shows it in Finder. Bento never starts it                                      | The same                        |

![An agent's answer with message/router/middleware/retry.go underlined under the pointer, and the hint ⌘ Editor · ⌥⌘ GoLand above it.](/assets/docs/shots/guides/prompts-pictures-files/link-hover.webp)

A path in a terminal, with the line that says where each click opens it.

A path with no file behind it stays plain text.

Rendered Markdown, such as an agent’s report, links a path that names a file of the worktree too: click the path to open the file.

## View picture files {#view-picture-files}

A picture file opens in the editor as the picture, and a diff shows it before and after, **Side by side** or **Onion skin**.

* Largest file shown

  20 MBA larger one says `Too large to preview`.

* On macOS and Linux

  PNG, JPEG, GIF, WebP, BMP, TIFF

* On macOS only

  HEIC, HEIF, AVIF, ICO, SVGAn SVG opens as the picture or as its source.

![An editor tab showing icon.png, with its size, 1024×1024, above the picture.](/assets/docs/shots/guides/prompts-pictures-files/editor-png.webp)

A PNG open in an editor tab, with its size above the picture.
