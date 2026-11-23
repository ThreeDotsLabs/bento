# The Linux of a bento release: Go, Zig and the X11, Wayland and EGL -dev
# packages of both arches, to build binaries that need only glibc 2.28
# (zig cc's target) on arm64 and amd64. Wayland's headers are 1.16's:
# newer ones call wl_proxy_marshal_flags, which Wayland before 1.20
# lacks, and the binary would not start on such a system.
FROM golang:1.26-bookworm
RUN dpkg --add-architecture amd64 && dpkg --add-architecture arm64 && apt-get update && apt-get install -y --no-install-recommends \
      pkg-config git xz-utils curl ca-certificates file \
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
