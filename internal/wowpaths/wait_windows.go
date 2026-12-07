//go:build windows

package wowpaths

import (
	"errors"

	"golang.org/x/sys/windows"
)

// WaitExit blocks until the process pid has exited. Windows signals a process
// handle when the process ends, so this is told, not polled. A process already
// gone returns at once.
func WaitExit(pid int32) error {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil // no such process: it has already exited
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	_, err = windows.WaitForSingleObject(h, windows.INFINITE)
	return err
}
