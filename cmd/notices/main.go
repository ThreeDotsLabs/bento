package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	switch {
	case len(args) == 2 && args[0] == "npm":
		var b bytes.Buffer
		if err := writeNPM(&b, "."); err != nil {
			return err
		}
		return os.WriteFile(args[1], b.Bytes(), 0o644)
	case len(args) == 0, len(args) == 2 && args[0] == "-o":
		var b bytes.Buffer
		if err := writeNotices(ctx, &b, ".", goList{}, sources); err != nil {
			return err
		}
		if len(args) == 0 {
			_, err := os.Stdout.Write(b.Bytes())
			return err
		}
		return os.WriteFile(args[1], b.Bytes(), 0o644)
	}
	return errors.New("usage: notices [-o FILE] | npm OUT")
}
