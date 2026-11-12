//go:build !darwin

package mermaid

import "context"

func render(context.Context, string, Options) (string, error) { return "", ErrUnsupported }

func ServeMainQueue() { select {} }
