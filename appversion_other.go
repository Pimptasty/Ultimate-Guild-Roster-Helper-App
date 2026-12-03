//go:build !windows

package main

import "errors"

// Outside Windows there is no stamped file version and no Store package.
func exeVersion() string   { return "" }
func inStorePackage() bool { return false }

func storeUpdateCount() (int, error) {
	return 0, errors.New("the Microsoft Store is Windows only")
}
