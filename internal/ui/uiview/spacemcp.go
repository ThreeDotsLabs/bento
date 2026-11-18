package uiview

import "github.com/ThreeDotsLabs/bento/internal/ui/kit"

type McpStatus struct {
	Group         int
	Words, Detail string
	Ink           kit.Colour
	Action        string
	How           string
	SignIn        *SignInView
	Checking      bool
}
