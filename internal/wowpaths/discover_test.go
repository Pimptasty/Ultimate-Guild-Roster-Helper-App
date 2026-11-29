package wowpaths

import (
	"os"
	"path/filepath"
	"testing"
)

func mkdirs(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDiscoverFindsAccountsAndSuggestsForeverWithAddon(t *testing.T) {
	root := t.TempDir()
	forever := filepath.Join(root, "_forever_")
	era := filepath.Join(root, "_classic_era_")
	mkdirs(t,
		filepath.Join(forever, "Interface", "AddOns", AddonFolder),
		filepath.Join(forever, "WTF", "Account", "ACCOUNT1", "SavedVariables"),
		filepath.Join(forever, "WTF", "Account", "ACCOUNT2", "SavedVariables"),
		// Account-wide folder beside the accounts: not an account.
		filepath.Join(forever, "WTF", "Account", "SavedVariables"),
		// An account that never logged in has no SavedVariables yet.
		filepath.Join(forever, "WTF", "Account", "NEWACCOUNT"),
		filepath.Join(era, "WTF", "Account", "ACCOUNT1", "SavedVariables"),
		// Not a game folder.
		filepath.Join(root, "Data", "WTF", "Account", "X", "SavedVariables"),
	)

	got := Discover([]string{root})
	if len(got) != 3 {
		t.Fatalf("got %d folders, want 3: %+v", len(got), got)
	}
	want := []Folder{
		{Path: filepath.Join(era, "WTF", "Account", "ACCOUNT1", "SavedVariables"), Root: root, Game: "_classic_era_", Account: "ACCOUNT1"},
		{Path: filepath.Join(forever, "WTF", "Account", "ACCOUNT1", "SavedVariables"), Root: root, Game: "_forever_", Account: "ACCOUNT1", AddonInstalled: true, Suggested: true},
		{Path: filepath.Join(forever, "WTF", "Account", "ACCOUNT2", "SavedVariables"), Root: root, Game: "_forever_", Account: "ACCOUNT2", AddonInstalled: true, Suggested: true},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("folder %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestDiscoverDoesNotSuggestForeverWithoutAddon(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "_forever_", "WTF", "Account", "A", "SavedVariables"))
	got := Discover([]string{root})
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	if got[0].AddonInstalled || got[0].Suggested {
		t.Fatalf("addon is not installed, so the folder must not be suggested: %+v", got[0])
	}
}

func TestDiscoverSkipsMissingRootsAndDuplicates(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "_forever_", "WTF", "Account", "A", "SavedVariables"))
	got := Discover([]string{"", filepath.Join(root, "missing"), root, root + string(filepath.Separator)})
	if len(got) != 1 {
		t.Fatalf("got %d folders, want 1 (missing root skipped, duplicate root listed once): %+v", len(got), got)
	}
}

func TestSavedVariablesFileNamedAfterAddonFolder(t *testing.T) {
	if SavedVariablesFile != "Ultimate Guild Roster Helper.lua" {
		t.Fatalf("got %q", SavedVariablesFile)
	}
}

func TestDiscoverNothingIsEmptyNotNil(t *testing.T) {
	if got := Discover([]string{filepath.Join(t.TempDir(), "missing")}); got == nil {
		t.Fatal("no folders found must be an empty list, not nil (the UI gets null)")
	}
}
