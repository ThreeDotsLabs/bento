//go:build !dynamic

package libghostty

// bento: on macOS/arm64 the prebuilt library under
// third_party/libghostty is linked directly, so a plain `go build` needs
// neither PKG_CONFIG_PATH nor a build tag. Other platforms still resolve
// the library through pkg-config, as upstream does.

// #cgo CFLAGS: -DGHOSTTY_STATIC
// #cgo darwin,arm64 CFLAGS: -I${SRCDIR}/../libghostty/darwin-arm64/include
// #cgo darwin,arm64 LDFLAGS: -L${SRCDIR}/../libghostty/darwin-arm64/lib -lghostty-vt
// #cgo !darwin pkg-config: --static libghostty-vt-static
// #cgo darwin,!arm64 pkg-config: --static libghostty-vt-static
import "C"
