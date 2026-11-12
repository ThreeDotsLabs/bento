package gopls

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/version"
	"regexp"
	"strconv"
	"strings"
)

type Version struct {
	Gopls string
	Go    string
}

func ParseVersion(out []byte) (Version, error) {
	out = bytes.TrimSpace(out)
	if len(out) > 0 && out[0] == '{' {
		var j struct {
			GoVersion string
			Version   string
			Main      struct{ Version string }
		}
		if err := json.Unmarshal(out, &j); err != nil {
			return Version{}, fmt.Errorf("reading gopls version -json: %w", err)
		}
		v := Version{Gopls: j.Main.Version, Go: j.GoVersion}
		if v.Gopls == "" {
			v.Gopls = j.Version
		}
		if v.Gopls == "" || v.Go == "" {
			return Version{}, fmt.Errorf("gopls version -json has no version: %.200s", out)
		}
		return v, nil
	}
	var v Version
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "golang.org/x/tools/gopls "); ok && v.Gopls == "" {
			v.Gopls = strings.Fields(rest)[0]
		}
		if rest, ok := strings.CutPrefix(line, "go: "); ok {
			v.Go = strings.TrimSpace(rest)
		}
	}
	if v.Gopls == "" {
		return Version{}, fmt.Errorf("not gopls version output: %.200s", out)
	}
	return v, nil
}

var semverRE = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+.*)?$`)

func compareSemver(a, b string) (cmp int, ok bool) {
	ma, mb := semverRE.FindStringSubmatch(a), semverRE.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return 0, false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(ma[i])
		y, _ := strconv.Atoi(mb[i])
		if x != y {
			if x < y {
				return -1, true
			}
			return 1, true
		}
	}
	switch pa, pb := ma[4], mb[4]; {
	case pa == pb:
		return 0, true
	case pa == "":
		return 1, true
	case pb == "":
		return -1, true
	case pa < pb:
		return -1, true
	default:
		return 1, true
	}
}

func Check(v Version, goVersion string) string {
	var why []string
	if c, ok := compareSemver(v.Gopls, MinVersion); !ok {
		why = append(why, fmt.Sprintf("gopls %s has no release version", v.Gopls))
	} else if c < 0 {
		why = append(why, fmt.Sprintf("gopls %s is older than %s", v.Gopls, MinVersion))
	}
	if goVersion != "" {
		built, want := version.Lang(v.Go), version.Lang(goVersion)
		if built == "" {
			why = append(why, "the Go it was built with is unknown")
		} else if want != "" && version.Compare(built, want) < 0 {
			why = append(why, fmt.Sprintf("built with %s, this Go is %s", built, strings.TrimPrefix(want, "go")))
		}
	}
	return strings.Join(why, "; ")
}
