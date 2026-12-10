package remenv

import "path"

const DockerVersion = "29.10.1"

type DockerArchive struct {
	Name     string
	Size     int64
	SHA256   string
	Unpacked int64
	Programs []string
}

type DockerPin struct {
	Version  string
	Arch     string
	Archives []DockerArchive
}

var dockerPrograms = []string{"docker", "dockerd", "containerd", "containerd-shim-runc-v2", "ctr", "runc", "docker-init", "docker-proxy"}

var rootlessPrograms = []string{"rootlesskit", "dockerd-rootless.sh", "dockerd-rootless-setuptool.sh"}

var DockerPins = map[string]DockerPin{
	"arm64": {Version: DockerVersion, Arch: "arm64", Archives: []DockerArchive{
		{Name: "docker-29.10.1.tgz", Size: 70732729, SHA256: "a38c8a9ef6d17bce07499bfd3a3688542274769dc3b4f75c06ea2705fe65053e", Unpacked: 211590141, Programs: dockerPrograms},
		{Name: "docker-rootless-extras-29.10.1.tgz", Size: 11582895, SHA256: "9b677eb3bb0ce21c4e6aae3e44678309250f1aa6fbc95f66a94de7b88b04e45b", Unpacked: 23076093, Programs: rootlessPrograms},
	}},
	"amd64": {Version: DockerVersion, Arch: "amd64", Archives: []DockerArchive{
		{Name: "docker-29.10.1.tgz", Size: 78759647, SHA256: "061642059fa7f2ed9b2f04a327a951cff4249585cf04b2661c2a6539197c9962", Unpacked: 226769029, Programs: dockerPrograms},
		{Name: "docker-rootless-extras-29.10.1.tgz", Size: 12570296, SHA256: "11eb5fa9a88e5971e71713aa277dbd916b7d368c6625844cacffa1c42b8df60c", Unpacked: 24447069, Programs: rootlessPrograms},
	}},
}

const DockerBase = "https://download.docker.com/linux/static/stable/"

func (p DockerPin) URL(a DockerArchive) string {
	return DockerBase + map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[p.Arch] + "/" + a.Name
}

func (p DockerPin) Download() int64 {
	var n int64
	for _, a := range p.Archives {
		n += a.Size
	}
	return n
}

func (p DockerPin) Unpacked() int64 {
	var n int64
	for _, a := range p.Archives {
		n += a.Unpacked
	}
	return n
}

func (p DockerPin) Programs() []string {
	var out []string
	for _, a := range p.Archives {
		out = append(out, a.Programs...)
	}
	return out
}

const (
	DockerBin  = "bin"
	DockerUnit = ".config/systemd/user/docker.service"
	DockerData = ".local/share/docker"
	DockerConf = ".docker"
)

func DockerProgram() string { return path.Join(DockerBin, "docker") }

const DockerdPath = "/sbin:/usr/sbin:/usr/local/bin:/usr/bin:/bin"

const DockerUnitText = `[Unit]
Description=Docker in this account (rootless), put here by bento
Documentation=https://docs.docker.com/go/rootless/

[Service]
Environment=PATH=%h/bin:` + DockerdPath + `
ExecStart=%h/bin/dockerd-rootless.sh
ExecReload=/bin/kill -s HUP $MAINPID
TimeoutSec=0
RestartSec=2
Restart=always
StartLimitBurst=3
StartLimitInterval=60s
LimitNOFILE=infinity
LimitNPROC=infinity
LimitCORE=infinity
TasksMax=infinity
Delegate=yes
Type=notify
NotifyAccess=all
KillMode=mixed

[Install]
WantedBy=default.target
`
