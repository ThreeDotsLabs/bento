#!/bin/sh
# Writes PKGBUILD and .SRCINFO of the AUR package bento-bin into a
# folder: it repacks the release's .deb, leaving out apt's files.
# usage: aur.sh <version> <dist> <folder>   (BASE: where the .deb files are)
set -eu
version=$1 dist=$2 out=$3
base=${BASE:-https://bento.threedots.tech/dl/v$version}
sum() { sha256sum "$dist/bento-linux-$1.deb" | cut -d' ' -f1; }
amd64=$(sum amd64) arm64=$(sum arm64)
depends="glibc libglvnd wayland libx11 libxcursor libxfixes libxkbcommon libxkbcommon-x11"
mkdir -p "$out"

quoted() { for w in "$@"; do printf "'%s' " "$w"; done | sed 's/ $//'; }
# shellcheck disable=SC2086 # depends is a list of words
cat >"$out/PKGBUILD" <<PKGBUILD
# Maintainer: Three Dots Labs <contact@threedotslabs.com>
# Written by bento's release (scripts/linux/aur.sh): a change made here
# is replaced at the next one.
pkgname=bento-bin
pkgver=$version
pkgrel=1
pkgdesc='Run coding agents side by side'
arch=('x86_64' 'aarch64')
url='https://bento.threedots.tech'
license=('GPL-3.0-only')
depends=($(quoted $depends))
optdepends=('git: spaces and worktrees' 'libnotify: notifications' 'libsecret: accounts'"'"' tokens in the keyring' 'wl-clipboard: pasting images on Wayland' 'xclip: pasting images on X11')
provides=('bento')
conflicts=('bento')
options=('!strip' '!debug')
source_x86_64=("bento-\$pkgver-x86_64.deb::$base/bento-linux-amd64.deb")
source_aarch64=("bento-\$pkgver-aarch64.deb::$base/bento-linux-arm64.deb")
noextract=("bento-\$pkgver-x86_64.deb" "bento-\$pkgver-aarch64.deb")
sha256sums_x86_64=('$amd64')
sha256sums_aarch64=('$arm64')

package() {
	bsdtar -xOf "bento-\$pkgver-\$CARCH.deb" 'data.tar.*' | bsdtar -xpf - -C "\$pkgdir" ./usr
	rm -r "\$pkgdir/usr/share/keyrings"
	echo aur >"\$pkgdir/usr/lib/bento/package"
}
PKGBUILD

{
	printf 'pkgbase = bento-bin\n'
	printf '\tpkgdesc = Run coding agents side by side\n\tpkgver = %s\n\tpkgrel = 1\n\turl = https://bento.threedots.tech\n' "$version"
	printf '\tarch = x86_64\n\tarch = aarch64\n\tlicense = GPL-3.0-only\n'
	for d in $depends; do printf '\tdepends = %s\n' "$d"; done
	printf '\toptdepends = git: spaces and worktrees\n\toptdepends = libnotify: notifications\n'
	printf "\toptdepends = libsecret: accounts' tokens in the keyring\n"
	printf '\toptdepends = wl-clipboard: pasting images on Wayland\n\toptdepends = xclip: pasting images on X11\n'
	printf '\tprovides = bento\n\tconflicts = bento\n'
	printf '\tnoextract = bento-%s-x86_64.deb\n\tnoextract = bento-%s-aarch64.deb\n' "$version" "$version"
	printf '\toptions = !strip\n\toptions = !debug\n'
	printf '\tsource_x86_64 = bento-%s-x86_64.deb::%s/bento-linux-amd64.deb\n\tsha256sums_x86_64 = %s\n' "$version" "$base" "$amd64"
	printf '\tsource_aarch64 = bento-%s-aarch64.deb::%s/bento-linux-arm64.deb\n\tsha256sums_aarch64 = %s\n' "$version" "$base" "$arm64"
	printf '\npkgname = bento-bin\n'
} >"$out/.SRCINFO"
