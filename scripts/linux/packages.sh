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
export GOFLAGS=-buildvcs=false CGO_ENABLED=0
go -C "$src/nfpm" mod verify
go -C "$src/nfpm" build -trimpath -o /tmp/nfpm github.com/goreleaser/nfpm/v2/cmd/nfpm

for arch in ${ARCHES:-amd64 arm64}; do
	dir=/tmp/package-$arch
	rm -rf "$dir" && mkdir -p "$dir"
	tar -C "$dir" -xzf "/dist/bento-linux-$arch.tar.gz"
	cp "$src"/package/* "$dir/"
	cp "$key" "$dir/bento-packages.asc"
	cp /src/internal/appicon/icon.png "$dir/bento.png"
	echo deb >"$dir/marker.deb"
	echo rpm >"$dir/marker.rpm"
	for kind in deb rpm; do
		(cd "$dir" && NFPM_ARCH=$arch NFPM_VERSION=$version \
			/tmp/nfpm package -f nfpm.yaml -p $kind -t "/dist/bento-linux-$arch.$kind")
	done

	# An AppImage is the runtime with the program's folder behind it, as a
	# squashfs. AppRun is bento itself: it carries no libraries, the ones
	# it links are on every desktop.
	app=$dir/AppDir
	mkdir -p "$app/usr/bin" "$app/usr/share/doc/bento"
	install -m 0755 "$dir/bento" "$app/usr/bin/bento"
	ln -s usr/bin/bento "$app/AppRun"
	sed 's|^Exec=.*|Exec=bento|' "$src/package/bento.desktop" >"$app/bento.desktop"
	cp "$dir/bento.png" "$app/bento.png"
	ln -s bento.png "$app/.DirIcon"
	cp "$dir/THIRD_PARTY_NOTICES.txt" "$app/usr/share/doc/bento/"
	mksquashfs "$app" "$dir/app.squashfs" -root-owned -noappend -quiet -no-progress -comp zstd
	cat "/opt/appimage/runtime-$arch" "$dir/app.squashfs" >"/dist/bento-linux-$arch.AppImage"
	chmod 0755 "/dist/bento-linux-$arch.AppImage"
	rm -rf "$dir"
done
ls -l /dist
