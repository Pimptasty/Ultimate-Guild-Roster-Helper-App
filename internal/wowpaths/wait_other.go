//go:build !windows

package wowpaths

import "errors"

func WaitExit(pid int32) error {
	return errors.New("waiting for the game to close is only available on Windows")
}
