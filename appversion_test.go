package main

import (
	"errors"
	"testing"
)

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

func TestCheckForUpdate(t *testing.T) {
	asked := false
	count := func(n int, err error) func() (int, error) {
		return func() (int, error) { asked = true; return n, err }
	}
	yes := func() bool { return true }

	if got, err := (&AppService{packaged: yes, storeUpdates: count(1, nil)}).CheckForUpdate(); !got || err != nil {
		t.Fatalf("one Store update: got %v, %v; want true, nil", got, err)
	}
	if got, err := (&AppService{packaged: yes, storeUpdates: count(0, nil)}).CheckForUpdate(); got || err != nil {
		t.Fatalf("no Store update: got %v, %v; want false, nil", got, err)
	}
	if got, err := (&AppService{packaged: yes, storeUpdates: count(0, errors.New("offline"))}).CheckForUpdate(); got || err == nil {
		t.Fatalf("Store error: got %v, %v; want false and the error", got, err)
	}

	// A copy the Store did not install must not ask the Store at all.
	asked = false
	no := func() bool { return false }
	if got, err := (&AppService{packaged: no, storeUpdates: count(3, nil)}).CheckForUpdate(); got || err != nil || asked {
		t.Fatalf("unpackaged: got %v, %v, asked %v; want false, nil, not asked", got, err, asked)
	}
}

func TestOpenStorePageRefusesOutsideStore(t *testing.T) {
	if err := (&AppService{}).OpenStorePage(); err == nil {
		t.Fatal("OpenStorePage opened the Store from a copy the Store did not install")
	}
}
