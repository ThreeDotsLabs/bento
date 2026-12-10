package sandbox

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type FullPlace int

const (
	FullEngine FullPlace = iota
	FullMac
	FullMachine
	FullRemote
)

type FullDisk struct {
	Engine     string
	Instance   string
	Place      FullPlace
	Linux      bool
	Host       string
	Root       string
	Used, Size int64
	Summary    DiskSummary
	HasSummary bool
	ImagesOnly bool
	Plan       CleanPlan
	Planned    bool
	Reading    bool
	Cleaning   bool
	Cleaned    bool
	Freed      int64
	Problem    string
}

func (f FullDisk) Read() bool { return f.Size > 0 }

func (f FullDisk) Free() int64 { return max(f.Size-f.Used, 0) }

func (f FullDisk) TooFull() bool {
	return f.Read() && f.Free() < min(f.Size/20, 5e9)
}

type CleanPlan struct {
	Report DiskReport
	Other  string
}

func PlanClean(d Disk, install, current string, spaces map[core.ID]bool, layers map[string]bool) CleanPlan {
	return CleanPlan{Report: Report(d, install, current, spaces, layers), Other: otherProject(d, install)}
}

func (p CleanPlan) Size() int64 { return p.Report.Size(p.Report.OldImages, p.Report.OldVolumes) }

func (p CleanPlan) Empty() bool {
	r := p.Report
	return len(r.OldImages)+len(r.OldVolumes)+len(r.OldContainers) == 0
}

func otherProject(d Disk, install string) string {
	const project = "com.docker.compose.project"
	seen := map[string]bool{}
	add := func(labels map[string]string) {
		if labels[LabelManaged] == "true" || (install != "" && labels[LabelOwner] == install) {
			return
		}
		if p := labels[project]; p != "" {
			seen[p] = true
		}
	}
	for _, c := range d.Containers {
		add(c.Labels)
	}
	for _, v := range d.Volumes {
		add(v.Labels)
	}
	for _, im := range d.Images {
		add(im.Labels)
	}
	var names []string
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

type FullWords struct {
	Title, Note          string
	Open, Command        string
	Cleaned, CleanedNote string
}

func (f FullDisk) Words() FullWords {
	var w FullWords
	disk := f.diskName()
	w.Title = disk + " is full"
	if f.Place != FullRemote {
		w.Title = capFirst(w.Title)
	}
	switch {
	case !f.Read():
	case f.Place == FullMac:
		w.Title += fmt.Sprintf(": %s free of %s", sizeText(f.Free()), sizeText(f.Size))
	default:
		w.Title += fmt.Sprintf(": %s of %s", sizeText(f.Used), sizeText(f.Size))
	}
	switch {
	case f.Read() && f.Root != "" && f.Place == FullRemote:
		w.Title += " (Docker's data, " + f.Root + ")"
	case f.Read() && f.Root != "" && f.Place == FullMachine:
		w.Title += " (" + f.Root + ")"
	}
	w.Title += "."
	computer := map[bool]string{false: "the Mac", true: "this machine"}[f.Linux]
	if f.Place == FullMac {
		w.Title += " " + f.Engine + " keeps its data there."
	}
	if f.Place != FullRemote && f.Place != FullMachine {
		switch f.Engine {
		case "Docker Desktop":
			w.Open = f.Engine
		case "Rancher Desktop":
			if !f.Linux {
				w.Open = f.Engine
			}
		case "Colima":
			w.Command = f.colimaCommand()
		case "Lima":
			w.Command = fmt.Sprintf("limactl edit %s --disk %d", f.instance("default"), f.biggerGB(100))
		}
	}
	switch {
	case f.Place == FullRemote:
		w.Note = "Clean Up runs on " + f.Host + " and removes only what bento made there."
	case f.Place == FullMachine:
		w.Note = "It is this machine's disk: space freed anywhere on it helps."
	case f.Place == FullMac && f.Engine == "OrbStack":
		w.Note = "OrbStack's disk grows with " + possessive(computer) + ": Clean Up frees what bento made; free space on " + computer + " does the rest."
	case f.Place == FullMac:
		w.Note = f.Engine + "'s disk can't grow while " + possessive(computer) + " is full: Clean Up frees what bento made; free space on " + computer + " does the rest."
	case f.Engine == "Docker Desktop":
		w.Note = "Its size is set in Docker Desktop's Settings › Resources › Disk usage limit."
	case f.Engine == "Rancher Desktop":
		w.Note = "Its size is set in Rancher Desktop's Preferences › Virtual Machine."
	case f.Engine == "Colima":
		w.Note = "Colima grows it when it starts with a bigger size: " + w.Command + " (it stops every container in it)."
	case f.Engine == "Lima":
		w.Note = w.Command + " grows it; it stops the VM and every container in it."
	case f.Engine == "OrbStack":
		w.Note = "OrbStack's disk grows with " + possessive(computer) + ": Clean Up frees what bento made; free space on " + computer + " does the rest."
	default:
		w.Note = "Its size is set where Docker's machine was made."
	}
	if f.Read() {
		w.Cleaned = fmt.Sprintf("Freed %s; %s free on %s.", sizeText(f.Freed), sizeText(f.Free()), disk)
	} else {
		w.Cleaned = fmt.Sprintf("Freed %s; %s is still full.", sizeText(f.Freed), disk)
	}
	switch {
	case f.Engine == "Docker Desktop" && f.Place != FullRemote:
		w.CleanedNote = "Docker Desktop's own Clean up (Troubleshoot › Clean / Purge data) frees more, its other projects' data too."
	case f.Place == FullRemote:
		w.CleanedNote = "docker system prune on " + f.Host + " frees more, other projects' unused data too."
	default:
		w.CleanedNote = "docker system prune frees more, other projects' unused data too."
	}
	return w
}

func (f FullDisk) diskName() string {
	switch {
	case f.Place == FullRemote:
		return f.Host + "'s disk"
	case f.Place == FullMachine:
		return "the disk holding Docker's data"
	case f.Place == FullMac && f.Linux:
		return "this machine's disk"
	case f.Place == FullMac:
		return "the Mac's disk"
	case f.Engine == "Lima":
		return "the Lima VM " + f.instance("default") + "'s disk"
	case f.Engine == "" || f.Engine == "Docker":
		return "the disk holding Docker's data"
	}
	return f.Engine + "'s disk"
}

func (f FullDisk) instance(def string) string {
	if f.Instance == "" {
		return def
	}
	return f.Instance
}

func (f FullDisk) colimaCommand() string {
	p := ""
	if f.Instance != "" && f.Instance != "default" {
		p = " -p " + f.Instance
	}
	return fmt.Sprintf("colima stop%s && colima start%s --disk %d", p, p, f.biggerGB(60))
}

func (f FullDisk) biggerGB(def int64) int64 {
	size := f.Size / 1e9
	if !f.Read() {
		size = def
	}
	return (size*3/2 + 49) / 50 * 50
}

func sizeText(n int64) string {
	if n < 10e9 {
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	}
	return fmt.Sprintf("%.0f GB", float64(n)/1e9)
}

func SizeText(n int64) string { return sizeText(n) }

func possessive(s string) string { return s + "'s" }

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
