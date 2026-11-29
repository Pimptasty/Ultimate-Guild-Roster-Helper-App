package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "absent", "config.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(c, Default()) {
		t.Fatalf("got %+v, want defaults %+v", c, Default())
	}
	if !c.Backup {
		t.Fatal("backups must be on by default")
	}
	if c.LevelLimit || c.MinLevel != 0 || c.MaxLevel != 0 {
		t.Fatalf("the level limit must be off with no levels set by default: %+v", c)
	}
}

func TestCheckLevels(t *testing.T) {
	for name, tc := range map[string]struct {
		c  Config
		ok bool
	}{
		"off, nothing typed":   {Config{}, true},
		"off, backwards range": {Config{MinLevel: 60, MaxLevel: 10}, true}, // not read while off
		"on, a range":          {Config{LevelLimit: true, MinLevel: 10, MaxLevel: 60}, true},
		"on, one level":        {Config{LevelLimit: true, MinLevel: 25, MaxLevel: 25}, true},
		"on, no levels":        {Config{LevelLimit: true}, false},
		"on, no top level":     {Config{LevelLimit: true, MinLevel: 10}, false},
		"on, no bottom level":  {Config{LevelLimit: true, MaxLevel: 60}, false},
		"on, backwards":        {Config{LevelLimit: true, MinLevel: 60, MaxLevel: 10}, false},
	} {
		if err := tc.c.CheckLevels(); (err == nil) != tc.ok {
			t.Errorf("%s: CheckLevels() = %v, want ok=%v", name, err, tc.ok)
		}
	}
}

func TestSaveThenLoadRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	want := Config{
		ClientID: "abc",
		Guilds:   []Guild{{Name: "The Old Guard", Slug: "the-old-guard", Region: "us"}},
		Folders:  []string{`C:\WoW\_forever_\WTF\Account\A\SavedVariables`},
		WoWRoots: []string{`D:\Games\World of Warcraft`},
		Backup:   false,
		Debug:    true,
		// The level range survives a save and a load.
		LevelLimit: true,
		MinLevel:   10,
		MaxLevel:   60,
	}
	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temporary file left behind: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadNullListsBecomeEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"guilds":null,"folders":null,"wow_roots":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Guilds == nil || c.Folders == nil || c.WoWRoots == nil {
		t.Fatalf("a null list reached the caller: %+v", c)
	}
}

func TestLoadRejectsBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("a broken settings file must be an error, not silently replaced by defaults")
	}
}

func TestComplete(t *testing.T) {
	full := Config{ClientID: "id", Guilds: []Guild{{Name: "g"}}, Folders: []string{"f"}}
	if !full.Complete() {
		t.Fatal("a config with client, guild and folder is complete")
	}
	for name, c := range map[string]Config{
		"no client": {Guilds: full.Guilds, Folders: full.Folders},
		"no guild":  {ClientID: "id", Folders: full.Folders},
		"no folder": {ClientID: "id", Guilds: full.Guilds},
	} {
		if c.Complete() {
			t.Errorf("%s: reported complete", name)
		}
	}
}
