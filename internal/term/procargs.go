package term

import "github.com/ThreeDotsLabs/bento/internal/procargs"

func ProcessArgs(pid int) ([]string, error) { return processArgs(pid) }

func processArgs(pid int) ([]string, error) { return procargs.Of(pid) }
