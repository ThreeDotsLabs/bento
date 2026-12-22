# Install Bento on macOS or Linux

> One command installs Bento on macOS or Linux. Then sign in the agent you already use. Linux packages, updates and removal are further down.

Page: https://bento.threedots.tech/docs/start/install/

One command installs Bento. It needs no account of its own: you sign in the agent you already use.

![The start screen: Welcome to Bento, the Agents cards for Claude Code, Codex and OpenCode, and the button Set Up with the Concierge.](/assets/docs/shots/start/install/start-screen.webp)

You end up on the start screen, with your agents found and signed in and a button that asks the Concierge to set up the rest.

## What you need {#what-you-need}

* A Mac with Apple silicon and macOS 12 or later, or Linux on amd64 or arm64 with glibc 2.28 or later.
* Claude Code, Codex or OpenCode. You can install one after Bento.

Bento sends anonymous usage counters, never code, prompts or file paths. Settings › Analytics turns them off.

## Install and open Bento {#install-and-open-bento}

* macOS

  ```sh
  brew install --cask threedotslabs/tap/bento
  ```

  Then open Bento from Applications. Without Homebrew, download [Bento-arm64.dmg](https://bento.threedots.tech/dl/latest/Bento-arm64.dmg), open it and drag Bento to Applications. Open it from there: Bento can’t update itself while it runs from the disk image.

* Linux

  ```sh
  curl -fsSL https://bento.threedots.tech/install.sh | sh
  ```

  Then run `bento`. The script verifies the release’s signature and puts `bento` in `~/.local/bin`, without `sudo`. For apt, dnf, zypper, pacman or an AppImage, see [Linux packages](#linux-packages).

You should see

Bento’s first window offers a demo. Press `Return` to watch it, or `Esc` to skip it.

![Bento's first window: bento runs many coding agents for you, with Watch with Sound, Watch Muted and Skip the Demo.](/assets/docs/shots/start/install/demo-first-window.webp)

Bento's first window offers the demo, and Esc skips it.

## Sign in your agent {#sign-in-your-agent}

The start screen has a card for each agent program. The card’s line says what to do.

| The card says                                       | What you do                                                                   |
| --------------------------------------------------- | ----------------------------------------------------------------------------- |
| A version and an account                            | Nothing. Bento uses the sign-in the program already has.                      |
| `not signed in`                                     | Press **Sign In…** on the card.                                               |
| `Not on this Mac` (`Not on this computer` on Linux) | Run the install line on the card, then press **Check Again** under the cards. |

You should see

The card of the agent you use shows its version and its account.

![The Agents section with the Codex card picked, and under it Let the Concierge set it up for you with the button Set Up with the Concierge.](/assets/docs/shots/start/install/agents-picked.webp)

Two agents found and one picked.

To pay with an API key or a gateway instead, see [Keys and sign-ins](/docs/how-it-works/keys-and-sign-ins/).

## Where to go next {#where-to-go-next}

* [Run your first agent in its own worktree](/docs/start/first-agent/)
* [The Concierge: ask Bento to do it for you](/docs/guides/concierge/)

## Linux packages {#linux-packages}

### Debian and Ubuntu {#debian-and-ubuntu}

```sh
arch=$(dpkg --print-architecture) # amd64 or arm64
curl -fsSL --remote-name "https://bento.threedots.tech/dl/latest/bento-linux-$arch.deb" &&
  sudo apt install "./bento-linux-$arch.deb"
```

New versions come with your system’s updates.

### Fedora {#fedora}

```sh
arch=amd64 # arm64 on an ARM computer
sudo dnf install "https://bento.threedots.tech/dl/latest/bento-linux-$arch.rpm"
```

New versions come with your system’s updates. The same package is for RHEL and AlmaLinux.

### openSUSE {#opensuse}

```sh
arch=amd64 # arm64 on an ARM computer
sudo zypper install "https://bento.threedots.tech/dl/latest/bento-linux-$arch.rpm"
```

New versions don’t come with your system’s updates: Bento’s **Update** button types the command for each one.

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

Replace `latest` in any address with `v` and the version number:

```text
https://bento.threedots.tech/dl/v0.2.1/bento-linux-amd64.deb
```

[Verifying a release](/docs/reference/verifying-a-release/) shows how to verify a file you downloaded yourself.

## Update Bento {#update-bento}

![The dialog Restart to update? names the two agents that are working and says they come back as Interrupted, with Resume. The buttons are Cancel and Restart. Restart to Update is in the title bar above it.](/assets/docs/shots/start/install/restart-to-update.webp)

**Restart to Update** first lists the agents that the restart interrupts.

When a new version is out, **Update** appears in the title bar.

| Installed with             | What Update does                                                                   |
| -------------------------- | ---------------------------------------------------------------------------------- |
| Homebrew                   | Runs `brew upgrade --cask threedotslabs/tap/bento`.                                |
| The Mac disk image         | Downloads the new app, then verifies its checksum and its code signature.          |
| The script or the archive  | Downloads the new program, verifies the release’s signature and replaces the file. |
| AppImage                   | Does what the script’s update does, and replaces the AppImage file you downloaded. |
| A deb, rpm or Arch package | Opens a shell tab with the update command typed. You press Return.                 |

The button then reads **Restart to Update**, and Bento says what the restart does to your agents.

## Remove Bento {#remove-bento}

Quitting Bento leaves your agents running. To stop them too, pick **Quit and Stop All Agents** (`Opt+Cmd+Q`) macOS only, or close their tabs first on Linux.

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

These commands leave your data, and never touch your repositories:

* Settings and accounts: `~/.config/bento`.
* Logs: `~/Library/Logs/bento` on a Mac, `~/.local/state/bento` on Linux.
* Keys: Keychain items whose names start with `bento`, or your desktop’s keyring on Linux.
* Docker: the images `bento/sandbox` and `bento/sandbox-packages`, the volume `claude_config` and volumes whose names start with `bento-`.
* Private VM: the Lima VMs whose names start with `bento-`.
