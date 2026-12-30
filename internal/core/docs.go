package core

import "strings"

const docsSite = "https://bento.threedots.tech/docs/"

const DocsHome = "/docs/"

type OpenDocs struct{ Path string }

func (OpenDocs) isCommand() {}

func DocsURL(path string) string {
	path, section, _ := strings.Cut(path, "#")
	url := docsSite
	if page := strings.Trim(strings.TrimPrefix(path, "/docs"), "/"); page != "" {
		url += page + "/"
	}
	if section != "" {
		url += "#" + section
	}
	return url
}
