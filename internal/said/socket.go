package said

import "regexp"

var dockerSocket = regexp.MustCompile(` at (unix|npipe|tcp|ssh)://\S*?(\. |; |: .*$|\.?$)`)

func WithoutSocket(line string) string {
	return dockerSocket.ReplaceAllStringFunc(line, func(m string) string {
		if sub := dockerSocket.FindStringSubmatch(m); sub[2] == ". " || sub[2] == "; " {
			return sub[2]
		}
		return ""
	})
}
