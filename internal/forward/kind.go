package forward

import "strings"

type Kind int

const (
	KindOther Kind = iota
	KindPage
	KindDatabase
)

func (k Kind) String() string {
	switch k {
	case KindPage:
		return "page"
	case KindDatabase:
		return "database"
	}
	return "other"
}

var (
	databasePrograms = []string{"postgres", "postmaster", "mysqld", "mariadbd", "mongod", "mongos", "redis-server", "valkey-server", "keydb-server",
		"memcached", "clickhouse", "clickhouse-server", "cockroach", "etcd", "influxd", "cassandra", "elasticsearch", "opensearch", "meilisearch",
		"qdrant", "surreal", "rethinkdb", "couchdb", "neo4j", "dragonfly", "tidb-server", "questdb", "sqld", "pocketbase"}
	pagePrograms = []string{"node", "nodejs", "bun", "deno", "vite", "next-server", "nuxt", "astro", "webpack", "esbuild", "parcel", "remix",
		"python", "uvicorn", "gunicorn", "hypercorn", "flask", "django", "streamlit", "jupyter", "jupyter-lab", "jupyter-notebook",
		"ruby", "puma", "rails", "unicorn", "thin", "jekyll", "php", "php-fpm", "artisan", "nginx", "caddy", "httpd", "apache2", "lighttpd", "traefik",
		"hugo", "mkdocs", "zola", "gatsby", "http-server", "serve", "live-server", "storybook", "trunk", "air", "dotnet", "beam.smp", "mix", "java"}
	otherPrograms = []string{"sshd", "dlv", "gdbserver", "gopls", "dockerd", "containerd", "dnsmasq", "systemd-resolve", "rpcbind", "cupsd"}
)

var (
	databasePorts = []int{1433, 1521, 3306, 5432, 5984, 6379, 6380, 7474, 7687, 8086, 8123, 9042, 9200, 11211, 26257, 27017, 28015}
	pagePorts     = []int{80, 443, 1313, 3000, 3001, 3002, 3003, 4000, 4173, 4200, 4321, 5000, 5173, 5174, 5500, 6006, 8000, 8001, 8008, 8080, 8081, 8443, 8787, 8888, 9000}
)

func KindOf(program string, port int) Kind {
	name := programStem(program)
	switch {
	case inNames(databasePrograms, name):
		return KindDatabase
	case inNames(pagePrograms, name):
		return KindPage
	case inNames(otherPrograms, name):
		return KindOther
	}
	for _, p := range databasePorts {
		if p == port {
			return KindDatabase
		}
	}
	for _, p := range pagePorts {
		if p == port {
			return KindPage
		}
	}
	return KindOther
}

func programStem(program string) string {
	name := strings.ToLower(strings.TrimSpace(program))
	return strings.TrimRight(name, "0123456789.")
}

func inNames(names []string, name string) bool {
	if name == "" {
		return false
	}
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}
