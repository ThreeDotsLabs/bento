//go:build !darwin

package main

import (
	"log"

	"github.com/ThreeDotsLabs/bento/internal/helper"
)

func newHelperDesk(string, string, *log.Logger) (helper.Desk, <-chan struct{}) { return nil, nil }

func runUI() {}
