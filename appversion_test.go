package main

import "testing"

func TestFormatVersion(t *testing.T) {
	// 0.1.3.0 as VS_FIXEDFILEINFO stores it: MS = 0<<16|1, LS = 3<<16|0.
	if got := formatVersion(1, 3<<16); got != "0.1.3" {
		t.Fatalf("formatVersion = %q, want 0.1.3", got)
	}
	if got := formatVersion(2<<16|10, 7<<16|9); got != "2.10.7" {
		t.Fatalf("formatVersion = %q, want 2.10.7 (fourth part dropped)", got)
	}
}

func TestStoreURL(t *testing.T) {
	if storeURL != "ms-windows-store://pdp/?ProductId=9P66Q2WN643C" {
		t.Fatalf("storeURL = %q", storeURL)
	}
}

// The test binary is neither a Store package nor stamped with a version, so
// Settings must show it as an unversioned copy the Store does not manage.
func TestGetAppInfoUnpackaged(t *testing.T) {
	info := (&AppService{}).GetAppInfo()
	if info.FromStore {
		t.Fatal("a test binary reported a Store package identity")
	}
	if info.Version != "" {
		t.Fatalf("a test binary reported version %q", info.Version)
	}
}

func TestOpenStorePageRefusesOutsideStore(t *testing.T) {
	if err := (&AppService{}).OpenStorePage(); err == nil {
		t.Fatal("OpenStorePage opened the Store from a copy the Store did not install")
	}
}
