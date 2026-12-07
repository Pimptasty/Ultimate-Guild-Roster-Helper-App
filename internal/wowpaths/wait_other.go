//go:build !windows

package wowpaths

import "errors"

// WaitExit is not available here: only Windows is waited on.
func WaitExit(pid int32) error {
	return errors.New("waiting for the game to close is only available on Windows")
}
