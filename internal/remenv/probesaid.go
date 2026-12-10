package remenv

import "strings"

const ProbeStepStart = "start"

var bpfRefused = []string{"BPF_CGROUP_DEVICE", "BPF_PROG_ATTACH"}

func ProbeSaid(printed string, tried DockerAnswer, remEnv string) string {
	known := false
	for _, w := range bpfRefused {
		if strings.Contains(printed, w) {
			known = true
			break
		}
	}
	if !known {
		return ""
	}
	why := " can't start containers on " + remEnv + ": the kernel there refuses a call Docker needs (bpf), as in a container or an isolated OrbStack machine."
	switch tried {
	case AnswerMachine:
		return "The machine's Docker" + why + " Docker in this account doesn't need it."
	case AnswerAccount:
		return "Docker in this account" + why
	}
	return ""
}
