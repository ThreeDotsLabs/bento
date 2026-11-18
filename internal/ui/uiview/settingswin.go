package uiview

import (
	"encoding/json"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type SpaceSettingsSource interface {
	SpaceSettings(root string) *spacesettings.Space
}

type SpaceJump struct {
	Pending bool
	Space   core.ID
	Tab     SpaceTab
	Key     string
}

type SettingsBalloon struct {
	Text   string
	Until  time.Time
	Undone bool
}

type ApplyState struct {
	Cmds     []core.Command
	Since    time.Time
	Sent     []core.Command
	Undoing  bool
	Seen     *core.State
	Back     []core.Command
	Awaiting bool
}

func SettingsSnapshot(s *core.State) *core.State {
	snap := &core.State{}
	*snap = *s
	snap.Settings, snap.Sandboxing = core.Settings{}, core.SandboxSettings{}
	if b, err := json.Marshal(s.Settings); err == nil {
		_ = json.Unmarshal(b, &snap.Settings)
	}
	if b, err := json.Marshal(s.Sandboxing); err == nil {
		_ = json.Unmarshal(b, &snap.Sandboxing)
	}
	return snap
}

func DefaultSpaceSettings() *spacesettings.Space {
	s := &spacesettings.Space{}
	for _, r := range spacesettings.Rows {
		s.Values = append(s.Values, spacesettings.Value{Key: r.Key, Row: r, Text: r.Default})
	}
	return s
}
