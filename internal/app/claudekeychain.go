package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

func claudeKeychainItem(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return "Claude Code-credentials-" + hex.EncodeToString(sum[:])[:8]
}

func (a *App) forgetSignInKeychain(dir string) {
	if a.Accounts.ForgetKeychain != nil {
		_ = a.Accounts.ForgetKeychain(claudeKeychainItem(dir))
	}
}

func ForgetKeychainItem(progs Programs, service string) error {
	err := progs.Command(context.Background(), "security", "delete-generic-password", "-s", service).Run()
	if exited(err) {
		return nil
	}
	return err
}
