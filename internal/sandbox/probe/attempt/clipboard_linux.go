package attempt

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

func readClipboard() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-o").Output()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return os.ErrNotExist
	case err != nil, len(out) == 0:
		return errors.New("nothing answers")
	}
	return nil
}
