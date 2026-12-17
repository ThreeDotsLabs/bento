#!/bin/sh
# Installs bento on Linux: the newest release for this computer's arch,
# its checksum checked, into ~/.local/bin (BENTO_BIN_DIR elsewhere). No
# sudo, nothing outside your home. On a Mac: brew install --cask
# threedotslabs/tap/bento.
#
#   curl -fsSL https://bento.threedots.tech/install.sh | sh
#
# That address serves this file from the newest release. Debian, Ubuntu,
# Fedora, Arch and AppImage have packages too:
# https://bento.threedots.tech/docs/start/install/
set -eu

dest=${BENTO_BIN_DIR:-$HOME/.local/bin}
# The key every release's checksums are signed with (release.yml). A
# release whose signature doesn't check out is never installed.
signer='ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMMshCwE0b+eP5Q3wf05X7LG58rzUguFoOf+Uo9GDTgc bento release'

if [ "$(uname -s)" != Linux ]; then
	echo "install.sh is for Linux. On a Mac: brew install --cask threedotslabs/tap/bento" >&2
	exit 1
fi
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*)
	echo "bento is built for x86_64 and arm64, not $(uname -m)" >&2
	exit 1
	;;
esac

# A bento from a package is the package manager's: a second one in your
# home would hide it and miss its updates.
if [ -z "${BENTO_BIN_DIR:-}" ] && [ -f /usr/lib/bento/package ]; then
	case $(cat /usr/lib/bento/package) in
	deb) update="sudo apt update && sudo apt install --only-upgrade bento" ;;
	rpm) update="sudo dnf upgrade --refresh bento" ;;
	*) update="the Update button in bento" ;;
	esac
	echo "bento is already installed here from a package (/usr/bin/bento): nothing was installed."
	echo "Update it with: $update"
	echo "To have this script's copy instead, remove the bento package first."
	exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# BENTO_BASE serves the archives from elsewhere (a test: file:///dist).
base=${BENTO_BASE:-https://bento.threedots.tech/dl/latest}
echo "Downloading bento for Linux $arch…"
curl -fsSL "$base/bento-linux-$arch.tar.gz" -o "$tmp/bento-linux-$arch.tar.gz"
curl -fsSL "$base/bento-linux-checksums.txt" -o "$tmp/checksums.txt"
curl -fsSL "$base/bento-linux-checksums.txt.sig" -o "$tmp/checksums.txt.sig" || {
	echo "This release has no signature: nothing was installed" >&2
	exit 1
}
if ! command -v ssh-keygen >/dev/null 2>&1; then
	echo "Checking the release's signature needs ssh-keygen (openssh-client): nothing was installed." >&2
	echo "Install it, or check the files by hand: https://github.com/ThreeDotsLabs/bento/blob/main/VERIFYING.md" >&2
	exit 1
fi
echo "release@bento $signer" >"$tmp/allowed_signers"
if ! out=$(ssh-keygen -Y verify -f "$tmp/allowed_signers" -I release@bento -n bento-release \
	-s "$tmp/checksums.txt.sig" <"$tmp/checksums.txt" 2>&1); then
	case $out in
	*"illegal option"* | *"unknown option"* | *"usage:"*)
		echo "Checking the release's signature needs ssh-keygen from OpenSSH 8.1 or newer: nothing was installed." >&2
		echo "Update openssh-client, or check the files by hand: https://github.com/ThreeDotsLabs/bento/blob/main/VERIFYING.md" >&2
		;;
	*) echo "The release's signature doesn't check out: nothing was installed ($out)" >&2 ;;
	esac
	exit 1
fi
(cd "$tmp" && grep " bento-linux-$arch.tar.gz\$" checksums.txt | sha256sum -c - >/dev/null) || {
	echo "The download doesn't match its checksum: nothing was installed" >&2
	exit 1
}
tar -C "$tmp" -xzf "$tmp/bento-linux-$arch.tar.gz" bento
mkdir -p "$dest"
install -m 0755 "$tmp/bento" "$dest/bento"
echo "Installed $dest/bento"
case ":$PATH:" in
*":$dest:"*) ;;
*) echo "Add $dest to your PATH to run bento from a terminal." ;;
esac

# What bento uses that this computer doesn't have. Nothing is installed:
# each line says what the tool is for.
missing=""
need() {
	command -v "$1" >/dev/null 2>&1 || missing="$missing
  $1: $2"
}
need git "spaces and worktrees"
need claude "Claude Code, the agent bento runs (or codex)"
need docker "Docker sandboxes (or podman)"
need secret-tool "keeping accounts' tokens in your keyring (libsecret-tools)"
need notify-send "notifications (libnotify)"
if [ -n "${WAYLAND_DISPLAY:-}" ]; then
	need wl-paste "pasting images (wl-clipboard)"
else
	need xclip "pasting images"
fi
if [ -n "$missing" ]; then
	echo "Not on this computer yet; bento says where each one is needed:$missing"
fi
echo "Start it with: bento"
