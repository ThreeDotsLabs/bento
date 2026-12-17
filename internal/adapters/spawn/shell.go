package spawn

import "bytes"

func Shell(shell string, env []string) func(command string, stdin []byte) (stdout, stderr []byte, code int, err error) {
	return func(command string, stdin []byte) ([]byte, []byte, int, error) {
		out, errOut, err := Cmd{Path: shell, Args: []string{"-c", command}, Env: env, Stdin: bytes.NewReader(stdin)}.Output()
		if code, ok := ExitCodeOf(err); ok {
			return out, errOut, code, nil
		}
		return out, errOut, 0, err
	}
}
