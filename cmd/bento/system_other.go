//go:build !darwin

package main

import (
	"time"
)

func processStart() time.Time { return time.Time{} }
