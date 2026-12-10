package remenvserver

import (
	"os/user"
	"strings"
)

func dockerDeniedWords(which, out string) (string, bool) {
	if which == "account" || !strings.Contains(strings.ToLower(out), "permission denied") {
		return "", false
	}
	u, err := user.Current()
	if err != nil {
		return "", false
	}
	return deniedWords(u.Username, u.Uid, lacksSocketGroup()), true
}

func deniedWords(account, uid, lacks string) string {
	restart := "sudo systemctl restart user@" + uid + ".service"
	if lacks != "" {
		return "bento's server here started before " + account + " joined " + lacks + ": " + restart + " starts it again in it, and this account's agents here with it"
	}
	return account + " isn't in the docker group of the machine's Docker: sudo usermod -aG docker " + account + ", then " + restart
}
