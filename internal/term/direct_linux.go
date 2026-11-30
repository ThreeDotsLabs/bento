package term

import "os"

func ttyTakes(fd, n int) bool { return false }

func pollMaster(f *os.File) (*os.File, error) { return pollable(f) }
