//go:build !darwin

package trash

import "errors"

type Mac struct{}

func (Mac) Trash(string) (string, error) { return "", errors.New("no Trash on this system") }
