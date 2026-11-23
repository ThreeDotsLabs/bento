# bento's default sandbox image: the floor every agent needs, nothing
# a project picks. Languages (Node, Python, Go, Java, Rust…) are the
# space's tools:, installed by mise into /opt/bento/tools, a volume
# every space shares; packages: are a layer on this image. Claude Code
# and bento's helper are not in it either: bento mounts them, in the
# version on the Mac. sudo works only where the space allows it
# (sandbox.RootAllowed).
#
# What stays, and why:
#   ca-certificates curl               downloads, mise's included, over TLS
#   git git-lfs gh glab openssh-client the repository, its large files, GitHub, GitLab
#   bash less procps file              what agents' shell commands expect
#   jq ripgrep                         what agents search and read with
#   make gcc g++ libc6-dev             native builds (cgo, node-gyp, wheels)
#   unzip xz-utils tar                 archives, toolchains' among them
#   locales                            UTF-8 for every program
#   sudo                               root where the space allows it
FROM debian:trixie-slim

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates curl git git-lfs gh glab openssh-client bash less procps file \
      jq ripgrep make gcc g++ libc6-dev unzip xz-utils tar locales sudo \
 && sed -i 's/^# *en_US.UTF-8/en_US.UTF-8/' /etc/locale.gen && locale-gen \
 && rm -rf /var/lib/apt/lists/*

ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    LANG=en_US.UTF-8

RUN useradd --create-home --uid 1000 --shell /bin/bash agent \
 && echo 'agent ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/agent && chmod 0440 /etc/sudoers.d/agent
USER agent
WORKDIR /home/agent
