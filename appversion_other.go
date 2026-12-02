//go:build !windows

package main

// Outside Windows there is no stamped file version and no Store package.
func exeVersion() string   { return "" }
func inStorePackage() bool { return false }
