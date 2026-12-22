package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/store"
)

func restartCommand(args []string, out, errOut io.Writer) int {
	fl := flag.NewFlagSet("bento restart", flag.ContinueOnError)
	fl.SetOutput(errOut)
	statePath := fl.String("state", "", "path of the running bento's state file (default: ~/.config/bento/state.json)")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() > 0 {
		fmt.Fprintln(errOut, "usage: bento restart [-state path]")
		return 2
	}
	if *statePath == "" {
		p, err := store.DefaultPath(macFiles)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		*statePath = p
	}
	if err := app.AskRestart(macFiles, *statePath); err != nil {
		fmt.Fprintln(errOut, "bento restart:", err)
		return 1
	}
	fmt.Fprintln(out, "asked bento to restart; it asks you first if that would interrupt an agent")
	return 0
}
