//go:build !darwin

package soundout

func read() Output { return Output{} }
