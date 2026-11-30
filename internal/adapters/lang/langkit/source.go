package langkit

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type Source struct {
	Fetch    Fetch
	Platform Platform
	Pins     Pins
}

func (s Source) On() Platform {
	if s.Platform != "" {
		return s.Platform
	}
	return ThisPlatform()
}

func (s Source) Pin(def Pins) (Asset, bool) {
	pins := def
	if s.Pins != nil {
		pins = s.Pins
	}
	a, ok := pins[s.On()]
	return a, ok
}

func EnvValue(env server.Env, key string) string {
	for _, kv := range env.CommandEnv() {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

func IsExecutable(env server.Env, path string) bool {
	st, err := env.Files.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

func Exists(env server.Env, path string) bool {
	_, err := env.Files.Stat(path)
	return err == nil
}
