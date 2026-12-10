package core

import "strings"

func LooksOwn(path string) bool {
	if LooksSecret(path) {
		return true
	}
	p := strings.ToLower(strings.TrimSuffix(path, "/"))
	base := p[strings.LastIndexByte(p, '/')+1:]
	db := strings.TrimSuffix(strings.TrimSuffix(base, "-wal"), "-shm")
	for _, ext := range []string{".sqlite", ".sqlite3", ".db", ".kdbx"} {
		if strings.HasSuffix(db, ext) {
			return true
		}
	}
	switch base {
	case "dump.rdb", ".envrc", ".dev.vars", "docker-compose.override.yml", "docker-compose.override.yaml":
		return true
	}
	if strings.Contains(base, ".tfstate") {
		return true
	}
	for _, ext := range []string{".tfvars", ".keystore", ".jks", ".pfx", ".p12", ".sql", ".dump"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	for _, ext := range []string{".ipynb", ".csv", ".tsv", ".xlsx", ".pdf", ".md", ".txt", ".docx"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	if strings.HasSuffix(base, "~") || strings.HasSuffix(base, ".bak") || strings.HasSuffix(base, ".orig") ||
		(strings.HasPrefix(base, ".") && strings.HasSuffix(base, ".swp")) {
		return true
	}
	return strings.Contains(base, ".local.")
}
