package uiview

import "github.com/ThreeDotsLabs/bento/internal/spaceconfig"

type DraftConfigSource interface {
	DraftConfig(team, mine []byte) (spaceconfig.Config, error)
}

type SpaceTextsSource interface {
	SpaceTexts(root string) (team, mine []byte, err error)
}
