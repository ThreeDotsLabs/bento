package secretdest

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
)

func Check(raw string) error {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return errors.New("the address doesn't read as one")
	case u.Opaque != "":
		return errors.New("the address has no host")
	case u.User != nil:
		return errors.New("the address has a user part")
	case u.Fragment != "" || u.RawFragment != "":
		return errors.New("the address has a fragment")
	case u.Hostname() == "":
		return errors.New("the address has no host")
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("the address's port isn't one")
		}
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if Loopback(u.Hostname()) {
			return nil
		}
		return errors.New("the address is plain http off this machine")
	}
	return errors.New("the address isn't https")
}

func Loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" && ip.IsLoopback()
}
