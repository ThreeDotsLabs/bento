package spacefile

import (
	"encoding/json"
	"fmt"

	"github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const OldSandboxName = "sandbox.toml"

func ReadOldSandbox(b []byte) (core.Sandbox, error) {
	var tree map[string]any
	if err := toml.Unmarshal(b, &tree); err != nil {
		return core.Sandbox{}, fmt.Errorf("%s: %w", OldSandboxName, err)
	}
	j, err := json.Marshal(tree)
	if err != nil {
		return core.Sandbox{}, err
	}
	var r core.Recipe
	if err := json.Unmarshal(j, &r); err != nil {
		return core.Sandbox{}, fmt.Errorf("%s: %w", OldSandboxName, err)
	}
	return r.Sandbox, nil
}
