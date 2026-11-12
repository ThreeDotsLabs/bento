//go:build !linux

package main

import "errors"

func applyFirewall(fwPlan) error { return errors.New("the firewall runs on Linux only") }

func watchBlocked(string) error { return errors.New("the firewall runs on Linux only") }
