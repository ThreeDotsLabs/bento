// SPDX-License-Identifier: Unlicense OR MIT

//go:build !darwin || nometal

package app

// Shown are the times the window's frames were shown (bento): only
// Metal says them; elsewhere none.
func Shown(n uint64) ([]float64, uint64) { return nil, n }

// ShownLately is when the last frames were shown (bento): only Metal
// says it; elsewhere none.
func ShownLately(n int) []float64 { return nil }
