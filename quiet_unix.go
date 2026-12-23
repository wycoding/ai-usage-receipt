//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func quiet(c *exec.Cmd) {}
func openBrowser(url string) error {
	name := "open"
	if runtime.GOOS != "darwin" {
		name = "xdg-open"
	}
	return exec.Command(name, url).Start()
}
