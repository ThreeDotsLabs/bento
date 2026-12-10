package remenvserver

import "github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"

func runChild(path string, argv, env []string) error {
	return agentinit.RunChild(path, argv, env)
}
