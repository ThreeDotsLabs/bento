//go:build !darwin

package videoframe

import "errors"

func read(string) (Frame, error) { return Frame{}, errors.New("no video decoder on this system") }
