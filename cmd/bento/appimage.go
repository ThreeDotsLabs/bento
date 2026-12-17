package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

var appImage string

const appImageEnv = "BENTO_APPIMAGE"

func leaveAppImage() error {
	if v := os.Getenv(appImageEnv); v != "" {
		appImage = v
		return os.Unsetenv(appImageEnv)
	}
	image, mount := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	exe, err := os.Executable()
	if err != nil || !fromAppImage(exe, image, mount) {
		return nil
	}
	appImage = image
	env := appImageCopyEnv(os.Environ(), image)
	for _, name := range appImageVars {
		_ = os.Unsetenv(name)
	}
	dest, err := appImageCopyPath()
	if err != nil {
		return err
	}
	if err := copyProgram(exe, dest); err != nil {
		return fmt.Errorf("copying bento out of its AppImage: %w", err)
	}
	return syscall.Exec(dest, append([]string{dest}, os.Args[1:]...), env)
}

func fromAppImage(exe, image, mount string) bool {
	return image != "" && mount != "" && strings.HasPrefix(exe, strings.TrimSuffix(mount, "/")+"/")
}

var appImageVars = []string{"APPIMAGE", "APPDIR", "ARGV0", "OWD"}

func appImageCopyEnv(env []string, image string) []string {
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == appImageEnv || slices.Contains(appImageVars, name)
	})
	return append(env, appImageEnv+"="+image)
}

func restartEnv(env []string, exe string) []string {
	if appImage == "" || exe == appImage {
		return env
	}
	return appImageCopyEnv(env, appImage)
}

func appImageCopyPath() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "bento", "appimage", "bento"), nil
}

func copyProgram(from, dest string) (err error) {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	if have, err := os.Stat(dest); err == nil && have.Size() == info.Size() && have.ModTime().Equal(info.ModTime()) {
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".bento-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err := io.Copy(tmp, src); err != nil {
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(tmp.Name(), info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}
