package appsettings

import (
	"fmt"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pageRemEnvs = "Remote Environments"

const remEnvNoKeysKey = "remote_environments.never_send_keys.*"

var remEnvWrites = []core.Command{core.SetRemEnvNoKeys{}}

func remEnvRows() []Row { return []Row{remEnvNoKeysRow()} }

func remEnvNoKeysRow() Row {
	return Row{Key: remEnvNoKeysKey, Page: pageRemEnvs, Label: "Keys and tokens",
		Help: "A remote environment's switch Never send files that hold keys or tokens here (remote_environments.never_send_keys.<name>, by its name in list_remote_environments): on, a move or any other copy of a worktree's files to it leaves files that look like keys or tokens (.env, credentials, private keys) where they are and says so; files committed to git and the agent's sign-in still go.",
		Type: Switch, Effect: AtOnce, change: onTighter,
		get: func(s *core.State, key string) string {
			n := name(remEnvNoKeysKey, key)
			if n == "*" {
				for _, h := range s.Settings.RemEnvs {
					if h.NoKeys {
						return "true"
					}
				}
				return "false"
			}
			h, _ := s.RemEnvByName(n)
			return strconv.FormatBool(h.NoKeys)
		},
		set: func(s *core.State, key, v string) (core.Command, error) {
			n := name(remEnvNoKeysKey, key)
			h, ok := s.RemEnvByName(n)
			if !ok {
				var names []string
				for _, r := range s.Settings.RemEnvs {
					names = append(names, r.Name)
				}
				return nil, fmt.Errorf("no remote environment %s: %s", n, wordList(names))
			}
			b, err := parseBool(v)
			if err != nil {
				return nil, err
			}
			return core.SetRemEnvNoKeys{ID: h.ID, On: b}, nil
		},
		each: func(s *core.State) map[string]string {
			out := map[string]string{}
			for _, h := range s.Settings.RemEnvs {
				out["remote_environments.never_send_keys."+h.Name] = strconv.FormatBool(h.NoKeys)
			}
			return out
		},
	}
}

func RemEnvNoKeysKey(name string) string { return "remote_environments.never_send_keys." + name }
