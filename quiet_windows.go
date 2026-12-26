package main

import (
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
func openBrowser(url string) error {
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	quiet(cmd)
	return cmd.Start()
}

func lockExclusive(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

func localNow() time.Time {
	now := time.Now()
	var zone syscall.Timezoneinformation
	kind, err := syscall.GetTimeZoneInformation(&zone)
	if err != nil {
		return now
	}
	bias := zone.Bias
	switch kind {
	case syscall.TIME_ZONE_ID_STANDARD:
		bias += zone.StandardBias
	case syscall.TIME_ZONE_ID_DAYLIGHT:
		bias += zone.DaylightBias
	}
	return now.In(time.FixedZone(syscall.UTF16ToString(zone.StandardName[:]), -int(bias)*60))
}
