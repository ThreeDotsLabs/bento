package tools

import (
	"strings"
)

var templateMarks = []string{"{{", "{%", "{#"}

func Templated(s string) bool {
	for _, m := range templateMarks {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

func EntryTemplated(name string, e Entry) string {
	fields := [][2]string{{"name", name}, {"version", e.Version}, {"backend", e.Backend}}
	for _, p := range sortedPlatforms(e.Files) {
		f := e.Files[p]
		fields = append(fields, [2]string{"files." + string(p) + ".url", f.URL}, [2]string{"files." + string(p) + ".checksum", f.Checksum})
	}
	if o := e.Own; o != nil {
		fields = append(fields, [2]string{"own.bin", o.Bin}, [2]string{"own.bin-path", o.BinPath}, [2]string{"own.header", o.Header})
	}
	if g := e.Graph; g != nil {
		fields = append(fields, [2]string{"graph.digest", g.Digest})
	}
	for _, f := range fields {
		if Templated(f[1]) {
			return f[0]
		}
	}
	return ""
}
