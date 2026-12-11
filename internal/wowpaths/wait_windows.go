//go:build windows

package wowpaths

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func WaitExit(pid int32) error {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if !isGame(h) {
		return nil
	}
	_, err = windows.WaitForSingleObject(h, windows.INFINITE)
	return err
}

func isGame(h windows.Handle) bool {
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return false
	}
	return gameExecutables[strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:size])))]
}
