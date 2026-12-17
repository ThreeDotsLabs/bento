#!/bin/sh
# Builds bento for Linux on arm64 and amd64 inside release.Dockerfile's
# image: /src is the tree (read-only), /dist where the archives go.
# usage: build-release.sh <version> <commit>   (ARCHES: only these)
set -eu
version=$1 commit=$2 arches=${ARCHES:-arm64 amd64}
cd /src
export CGO_ENABLED=1 GOFLAGS=-buildvcs=false ZIG_GLOBAL_CACHE_DIR=/tmp/zig ZIG_LOCAL_CACHE_DIR=/tmp/zig
# The modules downloaded are the ones go.sum names, byte for byte.
go mod download && go mod verify
# The licences of what bento is built with, beside it in each archive.
CGO_ENABLED=0 go run ./cmd/notices -o /tmp/THIRD_PARTY_NOTICES.txt
for arch in $arches; do
	case $arch in
	arm64) triple=aarch64-linux-gnu ;;
	amd64) triple=x86_64-linux-gnu ;;
	esac
	out=/tmp/bento-$arch
	mkdir -p "$out"
	GOARCH=$arch CC="zig cc -target $triple.2.28" \
		PKG_CONFIG_LIBDIR=/usr/lib/$triple/pkgconfig:/usr/share/pkgconfig \
		CGO_CFLAGS="-O2 -I/opt/wayland-1.16/usr/include -idirafter /usr/include" \
		CGO_LDFLAGS="-L/usr/lib/$triple -Wl,--allow-shlib-undefined" \
		go build -trimpath -ldflags "-s -w -X main.appVersion=$version -X main.appCommit=$commit" -o "$out/bento" ./cmd/bento
	glibc=$(readelf -W --dyn-syms "$out/bento" | grep -o 'GLIBC_[0-9.]*' | sort -uV | tail -1)
	echo "bento-linux-$arch: needs $glibc"
	cp /tmp/THIRD_PARTY_NOTICES.txt "$out/"
	tar -C "$out" -czf "/dist/bento-$version-linux-$arch.tar.gz" bento THIRD_PARTY_NOTICES.txt
	cp "/dist/bento-$version-linux-$arch.tar.gz" "/dist/bento-linux-$arch.tar.gz"
done
cd /dist
for name in "bento-$version-linux" bento-linux; do
	for arch in $arches; do sha256sum "$name-$arch.tar.gz"; done
done >bento-linux-checksums.txt
