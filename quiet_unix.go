//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func quiet(c *exec.Cmd) {}
func openBrowser(url string) error {
	name := "open"
	if runtime.GOOS != "darwin" {
		name = "xdg-open"
	}
	return exec.Command(name, url).Start()
}

func lockExclusive(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

// Go caches time.Local, but a fresh Tokscale process sees system changes.
func localNow() time.Time {
	now := time.Now()
	if _, explicit := os.LookupEnv("TZ"); explicit {
		return now
	}
	path, err := filepath.EvalSymlinks("/etc/localtime")
	if err != nil {
		return now
	}
	name := "Local"
	if _, zone, ok := strings.Cut(path, "/zoneinfo/"); ok {
		name = zone
	}
	if raw, err := os.ReadFile(path); err == nil {
		if loc, err := time.LoadLocationFromTZData(name, raw); err == nil {
			return now.In(loc)
		}
	}
	return now
}
