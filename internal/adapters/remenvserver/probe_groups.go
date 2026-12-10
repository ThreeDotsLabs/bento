package remenvserver

import (
	"os"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

type socketPerm struct {
	uid, gid   uint32
	otherWrite bool
}

type procIDs struct {
	uid, egid int
	groups    []int
	account   []string
}

func groupMissing(sock socketPerm, p procIDs) (uint32, bool) {
	if int(sock.uid) == p.uid || sock.otherWrite || int(sock.gid) == p.egid || slices.Contains(p.groups, int(sock.gid)) {
		return 0, false
	}
	return sock.gid, slices.Contains(p.account, strconv.FormatUint(uint64(sock.gid), 10))
}

func machineSocket() string {
	if h, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok && h != "" {
		return h
	}
	return "/var/run/docker.sock"
}

func lacksSocketGroup() string {
	fi, err := os.Stat(machineSocket())
	if err != nil {
		return ""
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	groups, err := os.Getgroups()
	if err != nil {
		return ""
	}
	u, err := user.Current()
	if err != nil {
		return ""
	}
	account, err := u.GroupIds()
	if err != nil {
		return ""
	}
	gid, missing := groupMissing(
		socketPerm{uid: st.Uid, gid: st.Gid, otherWrite: fi.Mode().Perm()&0o002 != 0},
		procIDs{uid: os.Getuid(), egid: os.Getegid(), groups: groups, account: account})
	if !missing {
		return ""
	}
	name := strconv.FormatUint(uint64(gid), 10)
	if g, err := user.LookupGroupId(name); err == nil {
		name = g.Name
	}
	return name
}
