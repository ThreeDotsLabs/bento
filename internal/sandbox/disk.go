package sandbox

import (
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type DiskState struct {
	Report      DiskReport
	At          time.Time
	Doing       string
	Problem     string
	Log         string
	BuildFailed bool
	Who         string
	Since       time.Time
	Typical     time.Duration
	Forecast    time.Duration
	Step, Steps int
}

func (st DiskState) Wait() core.StepWait {
	w := core.StepWait{What: st.Who, Since: st.Since, Typical: st.Typical, Forecast: st.Forecast}
	if st.Steps > 0 {
		w.What += ", step"
		w.Done, w.Total, w.Unit = int64(st.Step), int64(st.Steps), core.WaitItems
	}
	return w
}

type CacheState struct {
	Bytes   int64
	At      time.Time
	Doing   string
	Problem string
}

type DiskReport struct {
	Image          DiskImage
	Built          bool
	Images         []DiskImage
	Volumes        []DiskVolume
	Containers     []Container
	OldImages      []DiskImage
	OldVolumes     []DiskVolume
	OldContainers  []Container
	OldTools       []string
	OldEngineTools []string
}

func (r DiskReport) Unused() int {
	return len(r.OldImages) + len(r.OldVolumes) + len(r.OldContainers) + len(r.OldTools) + len(r.OldEngineTools)
}

func (r DiskReport) Size(images []DiskImage, volumes []DiskVolume) int64 {
	var n int64
	for _, im := range images {
		n += im.Size
	}
	for _, v := range volumes {
		if v.Size > 0 {
			n += v.Size
		}
	}
	return n
}

func Report(d Disk, install, current string, spaces map[core.ID]bool, layers map[string]bool) DiskReport {
	var r DiskReport
	live := map[string]bool{}
	for id := range spaces {
		live[strings.ToLower(string(id))] = true
	}
	used := map[string]bool{}
	for t := range layers {
		used[t] = true
	}
	for _, c := range d.Containers {
		if c.Running && install != "" && c.Labels[LabelOwner] == install {
			used[c.Image] = true
		}
	}
	for _, im := range d.Images {
		for _, t := range im.Tags {
			if t == current {
				r.Image, r.Built = im, true
			}
		}
		if im.Labels[LabelManaged] != "true" {
			continue
		}
		r.Images = append(r.Images, im)
		if oldImage(im, current, live, used) {
			r.OldImages = append(r.OldImages, im)
		}
	}
	for _, v := range d.Volumes {
		if install == "" || v.Labels[LabelOwner] != install {
			continue
		}
		r.Volumes = append(r.Volumes, v)
		if sp := v.Labels[LabelSpace]; sp != "" && !spaces[core.ID(sp)] {
			r.OldVolumes = append(r.OldVolumes, v)
		}
	}
	for _, c := range d.Containers {
		if install == "" || c.Labels[LabelOwner] != install {
			continue
		}
		r.Containers = append(r.Containers, c)
		if !c.Running {
			r.OldContainers = append(r.OldContainers, c)
		}
	}
	sort.Slice(r.Volumes, func(i, j int) bool { return r.Volumes[i].Name < r.Volumes[j].Name })
	sort.Slice(r.OldVolumes, func(i, j int) bool { return r.OldVolumes[i].Name < r.OldVolumes[j].Name })
	return r
}

func oldImage(im DiskImage, current string, live, used map[string]bool) bool {
	if len(im.Tags) == 0 {
		return !used[im.ID]
	}
	for _, t := range im.Tags {
		switch {
		case t == current || used[t]:
			return false
		case strings.HasPrefix(t, "bento/sandbox-packages:"):
			continue
		case strings.HasPrefix(t, "bento/sandbox:"):
			continue
		case strings.HasPrefix(t, "bento/space-"):
			id := strings.TrimPrefix(t, "bento/space-")
			id, _, _ = strings.Cut(id, ":")
			if live[id] {
				return false
			}
		default:
			return false
		}
	}
	return true
}

type ImageRun struct {
	Tag  string
	At   time.Time
	Took time.Duration
	Log  string
	Err  string
}

type SpaceImage struct {
	Base, Tag string
	Last      ImageRun
	Good      string
	Doing     string
	Wait      core.StepWait
}
