package remenv

import (
	"fmt"
	"strconv"
	"strings"
)

func CheckTermEnv(env []string) error {
	for _, kv := range env {
		name, value, ok := strings.Cut(kv, "=")
		switch {
		case !ok:
			if strings.ContainsRune(kv, 0) {
				return fmt.Errorf("a variable's name holds a NUL character, which no program's environment can")
			}
			return fmt.Errorf("%s isn't a variable: it has no \"=\" before its value", strconv.Quote(kv))
		case name == "":
			return fmt.Errorf("a variable has no name before its \"=\"")
		case strings.ContainsRune(name, 0):
			return fmt.Errorf("a variable's name holds a NUL character, which no program's environment can")
		case strings.ContainsRune(value, 0):
			return fmt.Errorf("the variable %s holds a NUL character, which no program's environment can", name)
		}
	}
	return nil
}
