# Builds bento from this repository's source.
#
#   make            bento for this machine, with the helper and the
#                   server for remote environments embedded
#   make app        Bento.app (macOS; signed when a signing identity is
#                   in the keychain, ad hoc otherwise)
#   make release-linux VERSION=x.y.z
#                   the Linux release archives, built in Docker
#   make packages-linux VERSION=x.y.z
#                   .deb, .rpm and .AppImage from those archives
#
# Releases are built by .github/workflows/release.yml from a tag.

VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null)
SERVER_VERSION ?= $(VERSION)
LDFLAGS ?= -s -w -X main.appVersion=$(VERSION) -X main.appCommit=$(COMMIT)
HELPER_DIR := internal/sandbox/helperbin/bin
SERVER_DIR := internal/remenvapi/serverbin/bin

.PHONY: build helper server app release-linux packages-linux linux-image linux-image-name clean

build: helper server
	go build -trimpath -ldflags "$(LDFLAGS)" -o bento ./cmd/bento

helper:
	@for arch in arm64 amd64; do \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$(COMMIT)" \
			-o $(HELPER_DIR)/bento-agent-linux-$$arch ./cmd/bento-agent || exit 1; \
	done

server:
	@for arch in arm64 amd64; do \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -buildvcs=false -ldflags "-s -w" \
			-o $(SERVER_DIR)/bento-server-linux-$$arch ./cmd/bento-server || exit 1; \
	done
	@go run ./cmd/serversign manifest $(SERVER_DIR) $(SERVER_VERSION)

app: build
	go run ./cmd/notices -o THIRD_PARTY_NOTICES.txt
	NOTICES=THIRD_PARTY_NOTICES.txt VERSION=$(VERSION) REGISTER=no scripts/macos-app.sh bento Bento.app

# ARCHES=arm64 (or amd64) in the environment builds only that one, here
# and in packages-linux. SERVER_RELEASE_KEY (cmd/serversign public) makes
# bento check its server's signature (scripts/linux/build-release.sh).
# The Linux release's image, tagged with the hash of what it is built
# from: built only when that tag is missing, so an unchanged image is
# reused (the release's CI restores it from a cache build.yml saves).
LINUX_IMAGE = bento-linux-release:$(shell cat scripts/linux/release.Dockerfile scripts/linux/nfpm/go.mod scripts/linux/nfpm/go.sum | git hash-object --stdin | cut -c1-12)
release-linux: helper linux-image
	@test "$(VERSION)" != dev || { echo "usage: make release-linux VERSION=x.y.z" >&2; exit 1; }
	@mkdir -p dist
	docker run --rm -e ARCHES -e SERVER_RELEASE_KEY -v "$(CURDIR)":/src:ro -v "$(CURDIR)/dist":/dist \
		$(LINUX_IMAGE) /src/scripts/linux/build-release.sh $(VERSION) $(COMMIT)

packages-linux: linux-image
	@test "$(VERSION)" != dev || { echo "usage: make packages-linux VERSION=x.y.z" >&2; exit 1; }
	docker run --rm -e ARCHES -v "$(CURDIR)":/src:ro -v "$(CURDIR)/dist":/dist \
		$(LINUX_IMAGE) /src/scripts/linux/packages.sh $(VERSION)

linux-image:
	@docker image inspect $(LINUX_IMAGE) >/dev/null 2>&1 || docker build -q -t $(LINUX_IMAGE) -f scripts/linux/release.Dockerfile scripts/linux >/dev/null

linux-image-name:
	@echo $(LINUX_IMAGE)

clean:
	rm -rf bento Bento.app THIRD_PARTY_NOTICES.txt dist $(HELPER_DIR)/bento-agent-* $(SERVER_DIR)/bento-server-* $(SERVER_DIR)/manifest*
