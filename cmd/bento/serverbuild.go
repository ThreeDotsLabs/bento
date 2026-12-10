package main

import (
	"fmt"
	"io"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi/serverbin"
)

func serverBuildCommand(w io.Writer, carried func(arch string) (serverbin.Build, error)) int {
	code := 0
	for _, arch := range []string{"arm64", "amd64"} {
		b, err := carried(arch)
		if err != nil {
			fmt.Fprintf(w, "linux/%s refused: %v\n", arch, err)
			code = 1
			continue
		}
		state := "signed"
		if !b.Signed {
			state, code = "development build", 1
		}
		fmt.Fprintf(w, "%s r%d %s\n", b.Platform, b.Revision, state)
	}
	return code
}
