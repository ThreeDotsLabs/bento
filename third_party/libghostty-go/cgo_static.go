//go:build !dynamic

package libghostty

// bento: on macOS/arm64 and Linux on arm64 and amd64 the prebuilt library
// under third_party/libghostty is linked directly, so a plain `go build`
// needs neither PKG_CONFIG_PATH nor a build tag. Other platforms still
// resolve the library through pkg-config, as upstream does.

// #cgo CFLAGS: -DGHOSTTY_STATIC
// #cgo darwin,arm64 CFLAGS: -I${SRCDIR}/../libghostty/darwin-arm64/include
// #cgo darwin,arm64 LDFLAGS: -L${SRCDIR}/../libghostty/darwin-arm64/lib -lghostty-vt
// #cgo linux,arm64 CFLAGS: -I${SRCDIR}/../libghostty/linux-arm64/include
// #cgo linux,arm64 LDFLAGS: -L${SRCDIR}/../libghostty/linux-arm64/lib -lghostty-vt
// #cgo linux,amd64 CFLAGS: -I${SRCDIR}/../libghostty/linux-amd64/include
// #cgo linux,amd64 LDFLAGS: -L${SRCDIR}/../libghostty/linux-amd64/lib -lghostty-vt
// #cgo !darwin,!linux pkg-config: --static libghostty-vt-static
// #cgo darwin,!arm64 pkg-config: --static libghostty-vt-static
// #cgo linux,!arm64,!amd64 pkg-config: --static libghostty-vt-static
import "C"
