package jdtls

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/runtimes"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedVersion = "1.63.0"
	MinJava       = 25
	JREVersion    = "25.0.5.1+2"
)

var Archive = langkit.Asset{
	URL:    "https://download.eclipse.org/jdtls/milestones/" + PinnedVersion + "/jdt-language-server-" + PinnedVersion + "-202610191322.tar.gz",
	SHA256: "b1f2abe0b3cccb462cf64fb4a5587c7d09df60cf8be7748b152cbd89d018bdc4", Size: 51143565, Format: langkit.TarGz,
}

var Pins = langkit.Pins{langkit.DarwinARM64: Archive, langkit.DarwinAMD64: Archive, langkit.LinuxARM64: Archive, langkit.LinuxAMD64: Archive}

const temurin = "https://github.com/adoptium/temurin25-binaries/releases/download/jdk-25.0.5.1%2B2/OpenJDK25U-jre_"

var JREs = langkit.Pins{
	langkit.DarwinARM64: {URL: temurin + "aarch64_mac_hotspot_25.0.5.1_2.tar.gz", SHA256: "70adbb3ce5cf924c8b60dd84272fdd5fba6d021014aa0c1f5cf66a198bd270c5", Size: 56303568, Format: langkit.TarGz},
	langkit.DarwinAMD64: {URL: temurin + "x64_mac_hotspot_25.0.5.1_2.tar.gz", SHA256: "fac7e81bba96b45cfc3381dbc8bbca6ffd129e3e30aed70493245b61dde7d639", Size: 42215950, Format: langkit.TarGz},
	langkit.LinuxARM64:  {URL: temurin + "aarch64_linux_hotspot_25.0.5.1_2.tar.gz", SHA256: "c6161dcfb365024fbfbcda265343d562d6f821c78dd8e7aeaeaf294893f6ff8b", Size: 60526698, Format: langkit.TarGz},
	langkit.LinuxAMD64:  {URL: temurin + "x64_linux_hotspot_25.0.5.1_2.tar.gz", SHA256: "2edef9e4f81ec5ee426d023336d4cfbd7b4644e99884e7a73a6a867b70b17acf", Size: 61751939, Format: langkit.TarGz},
}

type Adapter struct {
	langkit.Source
	JREPins   langkit.Pins
	JavaHome  string
	MacStub   string
	JDKs      []runtimes.JDK
	GradleJDK string
}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "jdtls" }
func (Adapter) Title() string  { return "Eclipse JDT LS" }
func (Adapter) Pinned() string { return PinnedVersion }

func (a Adapter) InstallNote() string {
	pin, _ := a.Pin(Pins)
	return langkit.DownloadNote(pin, "eclipse.org")
}

var (
	managed    = langkit.Managed{Name: "jdtls", Pinned: PinnedVersion}
	managedJRE = langkit.Managed{Name: "temurin-jre", Pinned: strings.ReplaceAll(JREVersion, "+", "_")}
)

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func JREDir(dataDir string) string { return managedJRE.Dir(dataDir, managedJRE.Pinned) }

func (a Adapter) goos() string {
	if a.Platform != "" {
		goos, _, _ := strings.Cut(string(a.Platform), "-")
		return goos
	}
	return runtime.GOOS
}

func (a Adapter) jreJava(dataDir string) string {
	return a.javaUnder(filepath.Join(JREDir(dataDir), "jdk-"+JREVersion+"-jre"))
}

func (a Adapter) javaUnder(home string) string {
	if a.goos() == "darwin" {
		home = filepath.Join(home, "Contents", "Home")
	}
	return filepath.Join(home, "bin", "java")
}

func (a Adapter) bentoJavas(env server.Env) []string {
	var out []string
	for _, v := range managedJRE.Installed(env.Files, env.DataDir) {
		homes, _ := env.Files.Glob(filepath.Join(managedJRE.Dir(env.DataDir, v), "jdk-*"))
		for _, home := range homes {
			out = append(out, a.javaUnder(home))
		}
	}
	return out
}

func (a Adapter) jre() (langkit.Asset, bool) {
	pins := JREs
	if a.JREPins != nil {
		pins = a.JREPins
	}
	p, ok := pins[a.On()]
	return p, ok
}

var javaRE = regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`)

func JavaMajor(out string) int {
	m := javaRE.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	major, _ := strconv.Atoi(m[1])
	if major == 1 && m[2] != "" {
		major, _ = strconv.Atoi(m[2])
	}
	return major
}

type Java struct {
	Path    string
	Version string
	Major   int
	Bentos  bool
}

func (a Adapter) FindJava(ctx context.Context, env server.Env) (Java, bool) {
	try := func(path string, bentos bool) (Java, bool) {
		if path == "" || !langkit.IsExecutable(env, path) {
			return Java{}, false
		}
		out, _ := langkit.CombinedOutput(ctx, env, path, "-version")
		major := JavaMajor(out)
		if major < MinJava {
			return Java{}, false
		}
		v := ""
		if m := regexp.MustCompile(`version "([^"]+)"`).FindStringSubmatch(out); m != nil {
			v = m[1]
		}
		return Java{Path: path, Version: v, Major: major, Bentos: bentos}, true
	}
	if home := langkit.EnvValue(env, "JAVA_HOME"); home != "" {
		if j, ok := try(filepath.Join(home, "bin", "java"), false); ok {
			return j, true
		}
	}
	javaHome, stub := a.JavaHome, a.MacStub
	if javaHome == "" {
		javaHome = "/usr/libexec/java_home"
	}
	if stub == "" {
		stub = "/usr/bin/java"
	}
	anyJDK := false
	if a.goos() == "darwin" && langkit.IsExecutable(env, javaHome) {
		if out, err := langkit.Output(ctx, env, javaHome, "-v", strconv.Itoa(MinJava)+"+"); err == nil && strings.TrimSpace(out) != "" {
			if j, ok := try(filepath.Join(strings.TrimSpace(out), "bin", "java"), false); ok {
				return j, true
			}
		}
		_, err := langkit.Output(ctx, env, javaHome)
		anyJDK = err == nil
	}
	if p, err := env.LookPath("java"); err == nil {
		real := p
		if r, err := env.Files.EvalSymlinks(p); err == nil {
			real = r
		}
		if a.goos() != "darwin" || (real != stub && p != stub) || anyJDK {
			if j, ok := try(p, false); ok {
				return j, true
			}
		}
	}
	if env.DataDir != "" {
		for _, java := range a.bentoJavas(env) {
			if j, ok := try(java, true); ok {
				return j, true
			}
		}
	}
	return Java{}, false
}

func launcher(env server.Env, dir string) string {
	matches, _ := env.Files.Glob(filepath.Join(dir, "plugins", "org.eclipse.equinox.launcher_*.jar"))
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	java, haveJava := a.FindJava(ctx, env)
	jar, version := "", ""
	if v, dir, ok := managed.Find(env, func(dir, _ string) bool { return launcher(env, dir) != "" }); ok {
		jar, version = launcher(env, dir), v
	}
	if haveJava {
		if jar != "" {
			return server.Binary{Path: jar, Runtime: java.Path, Version: version, Managed: true, Newer: managed.Newer(version), Data: env.DataDir, Env: env.CommandEnv()}, nil
		}
		if p, err := env.LookPath("jdtls"); err == nil {
			environ := append(append([]string{}, env.CommandEnv()...), "JAVA_HOME="+filepath.Dir(filepath.Dir(java.Path)))
			return server.Binary{Path: p, Data: env.DataDir, Env: environ}, nil
		}
		return server.Binary{}, &server.Missing{Note: a.InstallNote() + " · runs on your Java " + java.Version}
	}
	jre, ok := a.jre()
	if !ok {
		return server.Binary{}, &server.Needs{How: "runs on", What: "Java 25 or newer", Short: "Java 25", Found: "no Java 25 on this Mac, and no Java 25 build bento can bring for it (" + a.On().Arch() + ")"}
	}
	if jar != "" {
		return server.Binary{}, &server.Missing{Note: fmt.Sprintf("downloads a Java 25 to run it, %d MB, into bento's data folder; your project's Java stays as it is", langkit.MB(jre.Size))}
	}
	pin, _ := a.Pin(Pins)
	return server.Binary{}, &server.Missing{Note: fmt.Sprintf("downloads it and a Java 25 to run it, %d MB, into bento's data folder; your project's Java stays as it is", langkit.MB(pin.Size+jre.Size))}
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing jdtls: bento's data dir is not set")
	}
	if progress == nil {
		progress = func(string) {}
	}
	if launcher(env, ManagedDir(env.DataDir)) == "" {
		pin, _ := a.Pin(Pins)
		if err := langkit.Install(ctx, env.Files, a.Fetch, pin, ManagedDir(env.DataDir), progress); err != nil {
			return server.Binary{}, err
		}
		if err := env.Files.RemoveAll(configArea(env.DataDir)); err != nil {
			return server.Binary{}, err
		}
	}
	if _, ok := a.FindJava(ctx, env); !ok {
		jre, ok := a.jre()
		if !ok {
			return server.Binary{}, &server.Needs{How: "runs on", What: "Java 25 or newer", Short: "Java 25", Found: "no Java 25 on this Mac"}
		}
		if err := langkit.Install(ctx, env.Files, a.Fetch, jre, JREDir(env.DataDir), func(l string) { progress("Java 25: " + l) }); err != nil {
			return server.Binary{}, err
		}
	}
	java, ok := a.FindJava(ctx, env)
	if !ok {
		return server.Binary{}, errors.New("the downloaded Java 25 does not run")
	}
	jar := launcher(env, ManagedDir(env.DataDir))
	if jar == "" {
		return server.Binary{}, errors.New("the server's archive has no Equinox launcher")
	}
	managed.Prune(env, progress)
	if langkit.Exists(env, JREDir(env.DataDir)) {
		managedJRE.Prune(env, progress)
	}
	return server.Binary{Path: jar, Runtime: java.Path, Version: PinnedVersion, Managed: true, Data: env.DataDir, Env: env.CommandEnv()}, nil
}

func (a Adapter) Fit(_ context.Context, env server.Env, rootDir string) server.Fitted {
	a.JDKs = runtimes.JDKs(env)
	jdk, need, why := runtimes.GradleJDK(env.Files, rootDir, a.JDKs)
	if jdk != nil {
		a.GradleJDK = jdk.Home
	}
	return server.Fitted{Adapter: a, Need: need, Why: why}
}

func (Adapter) StartFiles() []string { return []string{runtimes.GradleWrapper} }

func (a Adapter) configDir() string {
	switch a.On() {
	case langkit.DarwinARM64:
		return "config_mac_arm"
	case langkit.DarwinAMD64:
		return "config_mac"
	case langkit.LinuxARM64:
		return "config_linux_arm"
	}
	return "config_linux"
}

func configArea(dataDir string) string { return filepath.Join(dataDir, "lsp", "jdtls-config") }

func Workspace(dataDir, rootDir string) string {
	sum := sha256.Sum256([]byte(rootDir))
	return filepath.Join(dataDir, "lsp", "jdtls-workspaces", filepath.Base(rootDir)+"-"+hex.EncodeToString(sum[:6]))
}

func (a Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	data := Workspace(bin.Data, rootDir)
	if bin.Runtime == "" {
		return langkit.Command(bin, rootDir, "-data", data)
	}
	install := filepath.Dir(filepath.Dir(bin.Path))
	args := []string{
		"-Declipse.application=org.eclipse.jdt.ls.core.id1",
		"-Dosgi.bundles.defaultStartLevel=4",
		"-Declipse.product=org.eclipse.jdt.ls.core.product",
		"-Dosgi.checkConfiguration=true",
		"-Dosgi.sharedConfiguration.area=" + filepath.Join(install, a.configDir()),
		"-Dosgi.sharedConfiguration.area.readOnly=true",
		"-Dosgi.configuration.cascaded=true",
		"-Xms256m",
		"--add-modules=ALL-SYSTEM",
		"--add-opens", "java.base/java.util=ALL-UNNAMED",
		"--add-opens", "java.base/java.lang=ALL-UNNAMED",
		"-jar", bin.Path,
		"-configuration", configArea(bin.Data),
		"-data", data,
	}
	env := bin.Env
	if len(a.JDKs) > 0 && env != nil {
		homes := make([]string, len(a.JDKs))
		for i, j := range a.JDKs {
			homes[i] = j.Home
		}
		env = append(append([]string{}, env...), "ORG_GRADLE_PROJECT_org.gradle.java.installations.paths="+strings.Join(homes, ","))
	}
	return langkit.Command(server.Binary{Path: bin.Runtime, Env: env}, rootDir, args...)
}

func (a Adapter) InitializationOptions() any {
	out := map[string]any{
		"extendedClientCapabilities": map[string]any{"classFileContentsSupport": true},
	}
	conf := map[string]any{"updateBuildConfiguration": "automatic"}
	java := map[string]any{"configuration": conf}
	if len(a.JDKs) > 0 {
		var list []map[string]any
		for i, j := range a.JDKs {
			if i > 0 && a.JDKs[i-1].Major == j.Major {
				continue
			}
			name := "JavaSE-" + strconv.Itoa(j.Major)
			if j.Major <= 8 {
				name = "JavaSE-1." + strconv.Itoa(j.Major)
			}
			list = append(list, map[string]any{"name": name, "path": j.Home})
		}
		conf["runtimes"] = list
	}
	if a.GradleJDK != "" {
		java["import"] = map[string]any{"gradle": map[string]any{"java": map[string]any{"home": a.GradleJDK}}}
	}
	out["settings"] = map[string]any{"java": java}
	return out
}

func (Adapter) Settings() any { return map[string]any{} }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{TypeHierarchy: true, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.java", "**/pom.xml", "**/*.gradle", "**/*.gradle.kts"}
}

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins, JREs} }

func (Adapter) Formatter() string { return "Eclipse's formatter" }
