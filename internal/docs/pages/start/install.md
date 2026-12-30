# Install Bento on macOS or Linux

> Install Bento on macOS or Linux with one command, then sign in to the agent you already use. Linux packages, updates, and uninstall instructions are below.

Page: https://bento.threedots.tech/docs/start/install/

Install Bento with one command. Bento doesn’t need its own account; you sign in to the agent you already use.

![The screen Which project? with the folders watermill, wild-workouts and three-dots-site, watermill picked, its path in the Folder field over them and the button Create watermill.](/assets/docs/shots/start/install/project-screen.webp)

You end up on **Which project?**, with the folders your agents already worked in.

## What you need {#what-you-need}

* A Mac with Apple silicon and macOS 12 or later, or Linux on amd64 or arm64 with glibc 2.28 or later.
* Claude Code, Codex, or OpenCode. You can install one after Bento.

Bento sends anonymous usage counts, never code, prompts, or file paths. You can turn them off in Settings › Analytics.

## Install and open Bento {#install-and-open-bento}

* macOS

  ```sh
  brew install --cask threedotslabs/tap/bento
  ```

  Then open Bento from Applications. Without Homebrew, download [Bento-arm64.dmg](https://bento.threedots.tech/dl/latest/Bento-arm64.dmg), open it, and drag Bento to Applications. Open it from Applications, because Bento can’t update itself while running from the disk image.

* Linux

  ```sh
  curl -fsSL https://bento.threedots.tech/install.sh | sh
  ```

  Then run `bento`. The script verifies the release’s signature and puts `bento` in `~/.local/bin`, without `sudo`. For apt, dnf, zypper, pacman or an AppImage, see [Linux packages](#linux-packages).

You should see

Bento’s first window offers a 3-minute film. Press `Return` to watch it, or **Start in My Project** (`Esc`) to go on without it.

![Bento's first window: You do the thinking. Stop copying text between tools. Under it are Watch with Sound, Watch Muted and Start in My Project.](/assets/docs/shots/start/install/demo-first-window.webp)

**Start in My Project** goes past the film, and so does Esc.

## Sign in your agent {#sign-in-your-agent}

The screen **Which project?** comes next and asks only for a folder. Bento uses the sign-in your agent program already has.

If the program isn’t signed in, the window for your first task says so once you add a project. Press **Sign In…** there. `Return` presses it too, while the sign-in is missing.

You should see

The red line is gone.

![The end of the first task's window: Claude Code isn't signed in on this Mac, with the button Sign In… and Open claude under it.](/assets/docs/shots/start/install/agent-not-signed-in.webp)

**Sign In…** is in the window your first task starts in.

With several agent programs installed, Bento starts the one that last ran in the folder. If none did, the same window says which one it starts, and its agent menu has the others.

With no agent program on your computer the screen reads **First, an agent**: press **Install Claude Code**, **Install Codex** or **Install OpenCode**.

To pay with an API key or a gateway instead, see [Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/).

## Where to go next {#where-to-go-next}

* [Run your first agent in its own worktree](/docs/start/first-agent/)
* [The Concierge: ask Bento to do it for you](/docs/guides/concierge/)

## Open a project from a terminal {#open-a-project-from-a-terminal}

`bento` with a folder adds that folder to Bento. Bento starts if it isn’t running.

```sh
bento ~/src/watermill
```

| The folder                               | What happens                                         |
| ---------------------------------------- | ---------------------------------------------------- |
| A git repository, or a folder inside one | Bento adds the repository.                           |
| A folder with no git                     | Bento adds it as it is. Its agents get no worktrees. |
| One that is in Bento already             | Bento brings its window to the front.                |

If a Mac’s shell doesn’t find `bento`, pick **Install the bento Command…** in the bento menu. It links the command into a folder on your `PATH`. A Homebrew install and the Linux ones come with the command.

An agent’s sandbox and an ssh session can’t reach Bento, so the command only says so there.

## Linux packages {#linux-packages}

### Debian and Ubuntu {#debian-and-ubuntu}

```sh
arch=$(dpkg --print-architecture) # amd64 or arm64
curl -fsSL --remote-name "https://bento.threedots.tech/dl/latest/bento-linux-$arch.deb" &&
  sudo apt install "./bento-linux-$arch.deb"
```

Updates arrive with your system updates.

### Fedora {#fedora}

```sh
arch=amd64 # arm64 on an ARM computer
sudo dnf install "https://bento.threedots.tech/dl/latest/bento-linux-$arch.rpm"
```

Updates arrive with your system updates. The same package works on RHEL and AlmaLinux.

### openSUSE {#opensuse}

```sh
arch=amd64 # arm64 on an ARM computer
sudo zypper install "https://bento.threedots.tech/dl/latest/bento-linux-$arch.rpm"
```

Updates don’t arrive through system updates automatically. When a new version is out, Bento’s **Update** button types the update command for you.

### Arch Linux {#arch-linux}

```sh
sudo pacman -S --needed base-devel
cd "$(mktemp -d)" &&
  curl -fsSL --remote-name https://bento.threedots.tech/dl/latest/PKGBUILD &&
  makepkg -si
```

### AppImage {#appimage}

```sh
arch=amd64 # arm64 on an ARM computer
curl -fsSL --remote-name "https://bento.threedots.tech/dl/latest/bento-linux-$arch.AppImage" &&
  chmod +x "bento-linux-$arch.AppImage" &&
  "./bento-linux-$arch.AppImage"
```

Bento copies itself to `~/.local/share/bento/appimage/` and runs from there, so your agents keep working after you close the window.

### Archive {#archive}

```sh
arch=amd64 # arm64 on an ARM computer
curl -fsSL "https://bento.threedots.tech/dl/latest/bento-linux-$arch.tar.gz" |
  tar --extract --gzip --directory ~/.local/bin bento
```

Put `bento` anywhere on your `PATH`.

## Older versions {#older-versions}

Replace `latest` in any download URL with `v` followed by the version number:

```text
https://bento.threedots.tech/dl/v0.2.1/bento-linux-amd64.deb
```

[Verifying a release](/docs/reference/verifying-a-release/) shows how to verify a file you downloaded yourself.

## Update Bento {#update-bento}

![The dialog Restart to update? names the two agents that are working and says they come back as Interrupted, with Resume. The buttons are Cancel and Restart. Restart to Update is in the title bar above it.](/assets/docs/shots/start/install/restart-to-update.webp)

**Restart to Update** lists any running agents that will be interrupted.

When a new version is available, **Update** appears in the title bar.

| Installed with              | What Update does                                                                   |
| --------------------------- | ---------------------------------------------------------------------------------- |
| Homebrew                    | Runs `brew upgrade --cask threedotslabs/tap/bento`.                                |
| The Mac disk image          | Downloads the new app, then verifies its checksum and code signature.              |
| The script or the archive   | Downloads the new binary, verifies the release’s signature, and replaces the file. |
| AppImage                    | Does the same as the script update, and replaces the AppImage file you downloaded. |
| A deb, rpm, or Arch package | Opens a shell tab with the update command ready to run. Press Return to run it.    |

The button then changes to **Restart to Update**, and Bento shows which running agents will be affected.

## Remove Bento {#remove-bento}

Quitting Bento leaves your agents running. To stop them too, choose **Quit and Stop All Agents** (`Opt+Cmd+Q`) macOS only, or close their tabs first on Linux.

| Installed with            | Remove it with                                                                                                                                            |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Homebrew                  | `brew uninstall --cask threedotslabs/tap/bento`                                                                                                           |
| The Mac disk image        | Move `Bento.app` from Applications to the Trash.                                                                                                          |
| The script or the archive | `rm ~/.local/bin/bento ~/.local/share/applications/bento.desktop ~/.local/share/icons/hicolor/512x512/apps/bento.png`                                     |
| Debian, Ubuntu            | `sudo apt purge bento`                                                                                                                                    |
| Fedora                    | `sudo dnf remove bento`                                                                                                                                   |
| openSUSE                  | `sudo zypper remove bento`                                                                                                                                |
| Arch                      | `sudo pacman -R bento-bin`                                                                                                                                |
| AppImage                  | Delete the file, `~/.local/share/bento/appimage/`, `~/.local/share/applications/bento.desktop` and `~/.local/share/icons/hicolor/512x512/apps/bento.png`. |

These commands leave your local data intact and never touch your repositories:

* Settings and accounts: `~/.config/bento`.
* Logs: `~/Library/Logs/bento` on a Mac, `~/.local/state/bento` on Linux.
* Keys: Keychain items whose names start with `bento`, or your desktop’s keyring on Linux.
* Docker: the images `bento/sandbox` and `bento/sandbox-packages`, the volume `claude_config` and volumes whose names start with `bento-`.
* Private VM: the Lima VMs whose names start with `bento-`.
