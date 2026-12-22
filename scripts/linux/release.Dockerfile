# The Linux of a bento release: Go, Zig and the X11, Wayland and EGL -dev
# packages of both arches, to build binaries that need only glibc 2.28
# (zig cc's target) on arm64 and amd64. Wayland's headers are 1.16's:
# newer ones call wl_proxy_marshal_flags, which Wayland before 1.20
# lacks, and the binary would not start on such a system.
# Pinned by digest, the multi-arch index of golang:1.26-bookworm on
# 2026-12-16: a tag can be pointed elsewhere, a digest can't.
FROM golang:1.26-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff
RUN dpkg --add-architecture amd64 && dpkg --add-architecture arm64 && apt-get update && apt-get install -y --no-install-recommends \
      pkg-config git xz-utils curl ca-certificates file squashfs-tools pigz \
      libwayland-dev:amd64 libx11-dev:amd64 libx11-xcb-dev:amd64 libxkbcommon-x11-dev:amd64 libxkbcommon-dev:amd64 \
      libgles2-mesa-dev:amd64 libegl1-mesa-dev:amd64 libxcursor-dev:amd64 libvulkan-dev:amd64 \
      libwayland-dev:arm64 libx11-dev:arm64 libx11-xcb-dev:arm64 libxkbcommon-x11-dev:arm64 libxkbcommon-dev:arm64 \
      libgles2-mesa-dev:arm64 libegl1-mesa-dev:arm64 libxcursor-dev:arm64 libvulkan-dev:arm64 \
 && rm -rf /var/lib/apt/lists/*
# Zig 0.16.0, the version libghostty is built with; checksums from
# ziglang.org's index.
RUN arch=$(uname -m) && name=zig-$arch-linux-0.16.0 && \
    case $arch in \
    aarch64) sum=ea4b09bfb22ec6f6c6ceac57ab63efb6b46e17ab08d21f69f3a48b38e1534f17 ;; \
    x86_64) sum=70e49664a74374b48b51e6f3fdfbf437f6395d42509050588bd49abe52ba3d00 ;; \
    esac && \
    curl -fsSL https://ziglang.org/download/0.16.0/$name.tar.xz -o /tmp/zig.tar.xz && \
    echo "$sum  /tmp/zig.tar.xz" | sha256sum -c - && \
    tar -C /opt -xJf /tmp/zig.tar.xz && ln -s /opt/$name/zig /usr/local/bin/zig && rm /tmp/zig.tar.xz
# Wayland 1.16's headers (Debian 10's libwayland-dev).
RUN curl -fsSL http://archive.debian.org/debian/pool/main/w/wayland/libwayland-dev_1.16.0-1_arm64.deb -o /tmp/wl.deb && \
    echo "732b9e74402bcd884bc0535cf9e89df54e8f7a417d2d5e553a82e444f251907b  /tmp/wl.deb" | sha256sum -c - && \
    dpkg-deb -x /tmp/wl.deb /opt/wayland-1.16 && rm /tmp/wl.deb
# The runtime an .AppImage starts with (packages.sh), AppImage's own static
# build of 2025-11-08; checksums from its GitHub release.
RUN mkdir -p /opt/appimage && cd /opt/appimage && \
    base=https://github.com/AppImage/type2-runtime/releases/download/20251108 && \
    curl -fsSL $base/runtime-x86_64 -o runtime-amd64 && \
    curl -fsSL $base/runtime-aarch64 -o runtime-arm64 && \
    echo "2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d  runtime-amd64" | sha256sum -c - && \
    echo "00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444  runtime-arm64" | sha256sum -c -
# nfpm, which packs the .deb and .rpm (packages.sh), at the version
# nfpm/go.mod pins and go.sum verifies: built once with the image instead
# of in every release.
COPY nfpm/go.mod nfpm/go.sum /opt/nfpm/
RUN cd /opt/nfpm && GOFLAGS=-buildvcs=false CGO_ENABLED=0 go build -trimpath -o /usr/local/bin/nfpm github.com/goreleaser/nfpm/v2/cmd/nfpm && \
    go clean -cache -modcache
