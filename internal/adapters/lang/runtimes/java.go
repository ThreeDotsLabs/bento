package runtimes

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type fileInfo = fs.FileInfo

type JDK struct {
	Major  int
	Home   string
	Bentos bool
}

func JDKs(env server.Env) []JDK {
	var out []JDK
	seen := map[string]bool{}
	add := func(dir string, bentos bool) {
		home := javaHomeIn(env.Files, dir)
		if home == "" {
			return
		}
		real := home
		if r, err := env.Files.EvalSymlinks(home); err == nil {
			real = r
		}
		if seen[real] {
			return
		}
		seen[real] = true
		if major := releaseMajor(env.Files, home); major > 0 {
			out = append(out, JDK{Major: major, Home: home, Bentos: bentos})
		}
	}
	if home := langkit.EnvValue(env, "JAVA_HOME"); home != "" {
		add(home, false)
	}
	for _, pattern := range javaPlaces(env) {
		dirs, _ := env.Files.Glob(pattern)
		for _, d := range dirs {
			add(d, false)
		}
	}
	for _, g := range Installed(env.Files, env.DataDir) {
		if g.Kind == server.Java {
			add(dirOf(env.DataDir, g.Runtime), true)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Major > out[j].Major })
	return out
}

func javaPlaces(env server.Env) []string {
	home := func(parts ...string) string { return filepath.Join(append([]string{env.Home}, parts...)...) }
	var out []string
	if runtime.GOOS == "darwin" {
		out = append(out, "/Library/Java/JavaVirtualMachines/*", "/opt/homebrew/opt/openjdk*/libexec/openjdk.jdk", "/usr/local/opt/openjdk*/libexec/openjdk.jdk")
	} else {
		out = append(out, "/usr/lib/jvm/*", "/usr/java/*")
	}
	if env.Home == "" {
		return out
	}
	gradle := langkit.EnvValue(env, "GRADLE_USER_HOME")
	if gradle == "" {
		gradle = home(".gradle")
	}
	return append(out,
		home("Library", "Java", "JavaVirtualMachines", "*"),
		filepath.Join(gradle, "jdks", "*"),
		home(".jdks", "*"),
		home(".sdkman", "candidates", "java", "*"),
		home(".local", "share", "mise", "installs", "java", "*"),
		home(".asdf", "installs", "java", "*"),
	)
}

func javaHomeIn(fsys files.FS, dir string) string {
	for _, p := range []string{"", "Contents/Home", "*", "*/Contents/Home"} {
		homes, _ := fsys.Glob(filepath.Join(dir, p, "bin", "javac"))
		if len(homes) > 0 {
			return filepath.Dir(filepath.Dir(homes[0]))
		}
	}
	return ""
}

var (
	releaseVersion = regexp.MustCompile(`(?m)^JAVA_VERSION="(?:1\.)?(\d+)`)
	releaseArch    = regexp.MustCompile(`(?m)^OS_ARCH="([^"]+)"`)
)

func releaseMajor(fsys files.FS, home string) int {
	b, err := fsys.ReadFile(filepath.Join(home, "release"))
	if err != nil {
		return 0
	}
	m := releaseVersion.FindSubmatch(b)
	if m == nil {
		return 0
	}
	if arch := releaseArch.FindSubmatch(b); arch != nil {
		arm := string(arch[1]) == "aarch64" || string(arch[1]) == "arm64"
		if arm != (runtime.GOARCH == "arm64") {
			return 0
		}
	}
	major, _ := strconv.Atoi(string(m[1]))
	return major
}

var gradleJavas = []struct {
	gradle string
	java   int
}{
	{"9.4", 26}, {"9.1", 25}, {"8.14", 24}, {"8.10", 23}, {"8.8", 22}, {"8.5", 21}, {"8.3", 20}, {"7.6", 19},
	{"7.5", 18}, {"7.3", 17}, {"7.0", 16}, {"6.7", 15}, {"6.3", 14}, {"6.0", 13}, {"5.4", 12}, {"5.0", 11}, {"4.7", 10}, {"4.3", 9}, {"2.0", 8},
}

func GradleJava(version string) (from, to int) {
	from, to = 8, 8
	if langkit.CompareVersions(version, "9.0") >= 0 {
		from = 17
	}
	for _, g := range gradleJavas {
		if langkit.CompareVersions(version, g.gradle) >= 0 {
			return from, g.java
		}
	}
	return from, to
}

var wrapperVersion = regexp.MustCompile(`(?m)^\s*distributionUrl\s*=.*/gradle-([0-9][0-9.]*[0-9])[^/]*\.zip`)

const GradleWrapper = "gradle/wrapper/gradle-wrapper.properties"

func GradleVersion(fsys files.FS, rootDir string) string {
	b, err := fsys.ReadFile(filepath.Join(rootDir, filepath.FromSlash(GradleWrapper)))
	if err != nil {
		return ""
	}
	if m := wrapperVersion.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

func GradleJDK(fsys files.FS, rootDir string, jdks []JDK) (jdk *JDK, need *server.Runtime, why string) {
	v := GradleVersion(fsys, rootDir)
	if v == "" {
		return nil, nil, ""
	}
	from, to := GradleJava(v)
	for i := range jdks {
		if jdks[i].Major >= from && jdks[i].Major <= to {
			return &jdks[i], nil, ""
		}
	}
	lts := 8
	for _, n := range []int{8, 11, 17, 21, 25} {
		if n >= from && n <= to {
			lts = n
		}
	}
	span := "Java " + strconv.Itoa(to)
	if from != to {
		span = "Java " + strconv.Itoa(from) + " to " + strconv.Itoa(to)
	}
	return nil, &server.Runtime{Kind: server.Java, Version: strconv.Itoa(lts)},
		"its Gradle " + strings.TrimSuffix(v, ".") + " runs on " + span + ", and this Mac has none of them"
}
