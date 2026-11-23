//go:build !((((darwin && arm64) || (linux && (arm64 || amd64))) && cgo && !noghostty) || ghostty)

package term

func NewEmulator(cols, rows int) (Emulator, error) {
	return NewFake(cols, rows), nil
}

const Backend = "fake (no libghostty-vt for this platform)"

const BackendIsFake = true
