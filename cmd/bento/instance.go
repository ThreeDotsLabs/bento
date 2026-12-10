package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

const instanceHandoverEnv = "BENTO_INSTANCE_HANDOVER"

var (
	instanceHandover string
	claimLine        string
)

func takeInstanceHandover() (string, error) {
	v := macFiles.Getenv(instanceHandoverEnv)
	if err := os.Unsetenv(instanceHandoverEnv); err != nil {
		return "", fmt.Errorf("unsetting %s: %w", instanceHandoverEnv, err)
	}
	return v, nil
}

func handInstanceOver(env []string, line string) []string {
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return strings.HasPrefix(kv, instanceHandoverEnv+"=")
	})
	if line == "" {
		return env
	}
	return append(env, instanceHandoverEnv+"="+strings.TrimSpace(line)+"\n")
}

func refuseStart(silent app.InstanceSilent) {
	_ = notify.NewSystemToaster(macFiles).ToastNow(notify.Toast{Title: "bento didn't start", Body: silent.Error() + "."})
}
