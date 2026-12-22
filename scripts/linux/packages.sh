#!/bin/sh
# Packs the Linux release archives in /dist as .deb, .rpm and .AppImage,
# inside release.Dockerfile's image after build-release.sh: /src is the
# tree (read-only). The .rpm files and the repositories' indexes are
# signed later, where the key is (repos.sh).
# usage: packages.sh <version>   (ARCHES: only these)
set -eu
version=$1
src=/src/scripts/linux
# The public half of the key the repositories are signed with.
key=${PACKAGES_PUBLIC_KEY:-$src/bento-packages.asc}
[ -f "$key" ] || {
	echo "packages.sh: no public key at $key: give another with PACKAGES_PUBLIC_KEY" >&2
	exit 1
}
# nfpm comes with release.Dockerfile's image.
nfpm=/usr/local/bin/nfpm

# deb <arch> <dir> and rpm <arch> <dir>: nfpm packs dir's files as
# nfpm.yaml names them.
pack() {
	(cd "$3" && NFPM_ARCH=$2 NFPM_VERSION=$version "$nfpm" package -f nfpm.yaml -p "$1" -t "/dist/bento-linux-$2.$1")
}

# appimage <arch> <dir>: the runtime with the program's folder behind
# it, as a squashfs. AppRun is bento itself: it carries no libraries,
# the ones it links are on every desktop.
appimage() {
	app=$2-AppDir
	mkdir -p "$app/usr/bin" "$app/usr/share/doc/bento"
	install -m 0755 "$2/bento" "$app/usr/bin/bento"
	ln -s usr/bin/bento "$app/AppRun"
	sed 's|^Exec=.*|Exec=bento|' "$src/package/bento.desktop" >"$app/bento.desktop"
	cp "$2/bento.png" "$app/bento.png"
	ln -s bento.png "$app/.DirIcon"
	cp "$2/THIRD_PARTY_NOTICES.txt" "$app/usr/share/doc/bento/"
	mksquashfs "$app" "$2-app.squashfs" -root-owned -noappend -quiet -no-progress -comp zstd
	cat "/opt/appimage/runtime-$1" "$2-app.squashfs" >"/dist/bento-linux-$1.AppImage"
	chmod 0755 "/dist/bento-linux-$1.AppImage"
}

for arch in ${ARCHES:-amd64 arm64}; do
	dir=/tmp/package-$arch
	rm -rf "$dir" "$dir-AppDir" "$dir-app.squashfs" && mkdir -p "$dir"
	tar -C "$dir" -xzf "/dist/bento-linux-$arch.tar.gz"
	cp "$src"/package/* "$dir/"
	cp "$key" "$dir/bento-packages.asc"
	cp /src/internal/appicon/icon.png "$dir/bento.png"
	echo deb >"$dir/marker.deb"
	echo rpm >"$dir/marker.rpm"
	# The three read the same files and write their own: side by side,
	# they take as long as the .deb's compression.
	pack deb "$arch" "$dir" &
	deb=$!
	pack rpm "$arch" "$dir" &
	rpm=$!
	appimage "$arch" "$dir" &
	img=$!
	wait $deb
	wait $rpm
	wait $img
	rm -rf "$dir" "$dir-AppDir" "$dir-app.squashfs"
done
ls -l /dist
