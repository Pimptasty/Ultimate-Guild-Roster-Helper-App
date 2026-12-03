package main

import (
	"errors"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The app's Microsoft Store ID, from its listing
// (apps.microsoft.com/detail/9p66q2wn643c). Microsoft recommends the ProductId
// form of the Store link; the package family name form is deprecated
// (learn.microsoft.com, "Using ms-windows-store URIs").
const (
	storeProductID = "9P66Q2WN643C"
	storeURL       = "ms-windows-store://pdp/?ProductId=" + storeProductID
)

// AppInfo is what Settings shows about this copy of the app.
type AppInfo struct {
	// Version is the version stamped into the program file, or "" when it
	// cannot be read (a development build, or not Windows).
	Version string `json:"version"`
	// FromStore is true when this copy was installed as the Store package, so
	// the Store can update it.
	FromStore bool `json:"from_store"`
}

// GetAppInfo reports this copy's version and whether the Store installed it.
func (s *AppService) GetAppInfo() AppInfo {
	return AppInfo{Version: exeVersion(), FromStore: s.isPackaged()}
}

func (s *AppService) isPackaged() bool {
	if s.packaged != nil {
		return s.packaged()
	}
	return inStorePackage()
}

// CheckForUpdate asks the Microsoft Store whether it has an update for this
// app; the UI shows a notice with an Update button when it does. A copy the
// Store did not install has nothing to ask, so it reports none. It returns
// once the Store answers.
func (s *AppService) CheckForUpdate() (bool, error) {
	if !s.isPackaged() {
		return false, nil
	}
	count := storeUpdateCount
	if s.storeUpdates != nil {
		count = s.storeUpdates
	}
	n, err := count()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// OpenStorePage opens the app's page in the Microsoft Store app, which offers
// the update when a newer version is out.
func (s *AppService) OpenStorePage() error {
	if !s.isPackaged() {
		return errors.New("this copy was not installed from the Microsoft Store")
	}
	app := application.Get()
	if app == nil {
		return errors.New("the application is not running")
	}
	return app.Browser.OpenURL(storeURL)
}

// formatVersion turns a VS_FIXEDFILEINFO file version (two 32-bit halves of
// four 16-bit parts) into "major.minor.patch". The build stamps the fourth part
// as 0 (build/windows/info.json), so it is left out.
func formatVersion(ms, ls uint32) string {
	return fmt.Sprintf("%d.%d.%d", ms>>16, ms&0xffff, ls>>16)
}
