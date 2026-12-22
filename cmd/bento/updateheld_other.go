//go:build !darwin

package main

import "errors"

func mountAt(string) (mountOf, error) { return mountOf{}, errors.New("not a Mac") }
