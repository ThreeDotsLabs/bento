# Install Bento and start it for the first time

> How to install Bento on macOS and Linux, how it updates, and how to remove it.

Page: https://bento.threedots.tech/docs/start/install/

On a Mac:

```sh
brew install --cask threedotslabs/tap/bento
```

On Linux:

```sh
curl -fsSL https://bento.threedots.tech/install.sh | sh
```

There are also packages for Debian, Ubuntu, Fedora, openSUSE and Arch, and an AppImage.

## What Bento needs {#what-bento-needs}

* On a Mac: Apple silicon and macOS 12 or newer.
* On Linux: an amd64 or arm64 computer, a graphical desktop (Wayland or X11), and glibc 2.28 or newer, which Debian 10, Ubuntu 20.04, Fedora 29 and later versions have. NixOS and Alpine aren’t supported.
* On both: Claude Code, Codex or OpenCode, the agents Bento runs. You can install one after Bento.

## macOS {#macos}

Homebrew installs `Bento.app` and the `bento` command:

```sh
brew install --cask threedotslabs/tap/bento
```

Without Homebrew, download [Bento-arm64.zip](https://bento.threedots.tech/dl/latest/Bento-arm64.zip), open it and move `Bento.app` to your Applications folder.

The app is signed and notarized by Apple, so it opens without a warning.

## Any Linux, with the install script {#any-linux-with-the-install-script}

The script downloads the latest release, checks its signature, and puts `bento` in `~/.local/bin`. It doesn’t use `sudo` and writes nothing outside your home folder.

```sh
curl -fsSL https://bento.threedots.tech/install.sh | sh
```

The script also works well on immutable systems like Fedora Silverblue and Bazzite, or machines without `sudo`. If you already installed Bento with a package manager, the script tells you how to update it and changes nothing. To install into another folder, set `BENTO_BIN_DIR`:

```sh
curl -fsSL https://bento.threedots.tech/install.sh | BENTO_BIN_DIR=~/bin sh
```

## Debian and Ubuntu {#debian-and-ubuntu}

```sh
arch=$(dpkg --print-architecture) # amd64 or arm64
curl -fsSL --remote-name "https://bento.threedots.tech/dl/latest/bento-linux-$arch.deb" &&
  sudo apt install "./bento-linux-$arch.deb"
```

The Debian package adds Bento’s repository and signing key to apt. Future updates arrive with your regular system updates.

## Fedora {#fedora}

```sh
arch=amd64 # arm64 on an ARM computer
sudo dnf install "https://bento.threedots.tech/dl/latest/bento-linux-$arch.rpm"
```

The Fedora package adds Bento’s repository and signing key to dnf. Future updates arrive with your regular system updates. The same package works on RHEL 9, AlmaLinux 9 and Rocky Linux 9.

## openSUSE {#opensuse}

The Fedora package installs on openSUSE too:

```sh
arch=amd64 # arm64 on an ARM computer
sudo zypper install "https://bento.threedots.tech/dl/latest/bento-linux-$arch.rpm"
```

zypper doesn’t know Bento’s signing key, so it asks before it installs the package. It also doesn’t read the repository the package adds, so new versions don’t come with your system updates. Bento’s **Update** button gives you the command for each one.

## Arch Linux {#arch-linux}

`makepkg` builds the `bento-bin` package from the `PKGBUILD` of the newest release. It needs `base-devel`:

```sh
sudo pacman -S --needed base-devel
cd "$(mktemp -d)" &&
  curl -fsSL --remote-name https://bento.threedots.tech/dl/latest/PKGBUILD &&
  makepkg -si
```

For a new version, use Bento’s **Update** button or run the same commands again.

## AppImage {#appimage}

```sh
arch=amd64 # arm64 on an ARM computer
curl -fsSL --remote-name "https://bento.threedots.tech/dl/latest/bento-linux-$arch.AppImage" &&
  chmod +x "bento-linux-$arch.AppImage" &&
  "./bento-linux-$arch.AppImage"
```

An AppImage’s contents can only be read while it runs, and your agents keep working after you close Bento’s window. Because of that, Bento copies itself to `~/.local/share/bento/appimage/` and runs from there.

## Archive {#archive}

The `.tar.gz` archive contains the `bento` binary and third-party licences. Put `bento` anywhere on your `PATH`:

```sh
arch=amd64 # arm64 on an ARM computer
curl -fsSL "https://bento.threedots.tech/dl/latest/bento-linux-$arch.tar.gz" | tar --extract --gzip --directory ~/.local/bin bento
```

## Download an older version {#download-an-older-version}

Every release has its own URL. Replace `latest` with a version number prefixed with `v`:

```text
https://bento.threedots.tech/dl/v0.2.0/bento-linux-amd64.deb
```

[Verifying a release](/docs/reference/verifying-a-release/) explains how to verify a downloaded file manually.

## Start Bento for the first time {#start-bento-for-the-first-time}

Open Bento from Applications or your desktop’s menu, or run `bento` in a terminal.

The first window offers a short demo of Bento. You can skip it and watch it later from Help›​then Watch the Demo. After it, the **Welcome to Bento!** screen has two ways to set Bento up:

* **Set Up Everything with the Concierge**. The Concierge is an agent that sets up Bento for you. It asks where your project is and what its agents should reach, then puts the project on a list that you approve, so your first agent can start. Once that agent works, it offers notifications, keys and the look, once.
* **Do it yourself**. Pick **New Space…** and choose a folder with a git repository, or paste a repository URL and Bento clones it.

## How Bento updates {#how-bento-updates}

Bento checks for a new version every 30 minutes and shows an **Update** button when one is available. What the button does depends on how you installed Bento:

| Installed with                             | Update                                                                                 |
| ------------------------------------------ | -------------------------------------------------------------------------------------- |
| Homebrew                                   | Runs `brew upgrade`, then offers **Restart to Update**                                 |
| The Mac zip, the script or the archive     | Downloads the new version, checks its signature, then offers **Restart to Update**     |
| AppImage                                   | Does the same and replaces the AppImage file you downloaded                            |
| A Debian, Fedora, openSUSE or Arch package | Opens a terminal tab with the update command prefilled. Run it and enter your password |

If your system updates the package first, Bento notices and offers **Restart to Update**.

## Remove Bento {#remove-bento}

Quit Bento, then remove it the way you installed it:

| Installed with            | Remove                                                            |
| ------------------------- | ----------------------------------------------------------------- |
| Homebrew                  | `brew uninstall --cask bento`                                     |
| The Mac zip               | Move `Bento.app` from Applications to the Trash                   |
| The script or the archive | `rm ~/.local/bin/bento ~/.local/share/applications/bento.desktop` |
| Debian, Ubuntu            | `sudo apt purge bento`                                            |
| Fedora                    | `sudo dnf remove bento`                                           |
| openSUSE                  | `sudo zypper remove bento`                                        |
| Arch                      | `sudo pacman -R bento-bin`                                        |
| AppImage                  | Delete the file and `~/.local/share/bento/appimage/`              |

Your settings, accounts and the conversations Bento keeps stay in `~/.config/bento`. Logs are in `~/Library/Logs/bento` on a Mac and in `~/.local/state/bento` on Linux. Delete those folders too if you don’t plan to come back. Your repositories and worktrees are your own folders, and none of these commands touch them.
