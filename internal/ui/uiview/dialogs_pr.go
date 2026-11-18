package uiview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type PrText struct {
	Title, Body string
	At          time.Time
}

type PrTextKey struct {
	Wt     core.ID
	Branch string
}
