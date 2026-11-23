package gitlab

import (
	"fmt"
	"strconv"
	"strings"
)

func prID(project string, iid int) string {
	return project + "!" + strconv.Itoa(iid)
}

func parsePRID(id string) (project string, iid int, err error) {
	at := strings.LastIndexByte(id, '!')
	if at <= 0 {
		return "", 0, fmt.Errorf("not a GitLab merge request id: %q", id)
	}
	n, err := strconv.Atoi(id[at+1:])
	if err != nil || n <= 0 {
		return "", 0, fmt.Errorf("not a GitLab merge request id: %q", id)
	}
	return id[:at], n, nil
}

const draftPrefix = "draft-"

func threadID(pr, discussion string) string { return pr + "#" + discussion }

func parseThreadID(id string) (project string, iid int, discussion string, err error) {
	pr, discussion, ok := strings.Cut(id, "#")
	if !ok || discussion == "" {
		return "", 0, "", fmt.Errorf("not a GitLab thread id: %q", id)
	}
	project, iid, err = parsePRID(pr)
	return project, iid, discussion, err
}

func draftID(id int64) string { return draftPrefix + strconv.FormatInt(id, 10) }

func noteID(id int64) string { return strconv.FormatInt(id, 10) }

func gidNumber(gid string) int64 {
	n, err := strconv.ParseInt(gid[strings.LastIndexByte(gid, '/')+1:], 10, 64)
	if err != nil {
		return 0
	}
	return n
}
