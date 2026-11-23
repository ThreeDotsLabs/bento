package forge

import (
	"errors"
	"time"
)

type TokenSource string

const (
	SourceNone     TokenSource = ""
	SourceEnv      TokenSource = "environment"
	SourceGH       TokenSource = "gh"
	SourceKeychain TokenSource = "keychain"
)

type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

var ErrPending = errors.New("authorization pending")

var ErrDenied = errors.New("access denied")

var ErrExpired = errors.New("device code expired")

func Interval(seconds int) time.Duration {
	if seconds <= 0 {
		seconds = 5
	}
	return time.Duration(seconds) * time.Second
}
