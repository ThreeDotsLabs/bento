//go:build !darwin || !cgo

package secureinput

const Supported = false

func Mac(func()) System { return nil }
