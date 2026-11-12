//go:build !darwin

package pinch

func Watch(view uintptr, invalidate func()) {}

func Take() float32 { return 0 }
