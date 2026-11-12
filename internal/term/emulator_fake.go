//go:build !((darwin && arm64 && !noghostty) || ghostty)

package term

func NewEmulator(cols, rows int) (Emulator, error) {
	return NewFake(cols, rows), nil
}

const Backend = "fake (no libghostty-vt for this platform)"

const BackendIsFake = true
