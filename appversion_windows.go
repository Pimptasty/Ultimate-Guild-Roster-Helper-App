//go:build windows

package main

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// exeVersion reads the file version that the build stamps into the program
// (build/windows/info.json, through the .syso resource), or "" without one.
func exeVersion() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	size, err := windows.GetFileVersionInfoSize(exe, nil)
	if err != nil || size == 0 {
		return ""
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(exe, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return ""
	}
	var fixed *windows.VS_FIXEDFILEINFO
	var n uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&fixed), &n); err != nil || fixed == nil {
		return ""
	}
	if fixed.FileVersionMS == 0 && fixed.FileVersionLS == 0 {
		return ""
	}
	return formatVersion(fixed.FileVersionMS, fixed.FileVersionLS)
}

// golang.org/x/sys/windows (v0.48.0) does not wrap the appmodel.h functions,
// and no maintained Go library was found that does, so GetCurrentPackageFullName
// is called directly. It is in kernel32 from Windows 8.
var procGetCurrentPackageFullName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFullName")

// inStorePackage reports whether the process runs with package identity, as
// the MSIX the Store installs does. Microsoft's way to check: call
// GetCurrentPackageFullName with no buffer; ERROR_INSUFFICIENT_BUFFER means
// packaged, APPMODEL_ERROR_NO_PACKAGE means not.
// (learn.microsoft.com, "Detect package identity and runtime context")
func inStorePackage() bool {
	if procGetCurrentPackageFullName.Find() != nil {
		return false
	}
	var length uint32
	r, _, _ := procGetCurrentPackageFullName.Call(uintptr(unsafe.Pointer(&length)), 0)
	return windows.Errno(r) == windows.ERROR_INSUFFICIENT_BUFFER
}
