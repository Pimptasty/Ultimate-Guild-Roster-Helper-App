package savedvars

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var now = time.Unix(1795200000, 0)

func TestWriteFileNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Ultimate Guild Roster Helper.lua")
	res, err := WriteFile(path, map[string]Character{"A B": {Name: "A", UpdatedAt: now.Unix()}}, WriteOptions{Region: "us", Backup: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 1 || res.Updated != 1 || res.Backup != "" {
		t.Fatalf("result %+v (no old file, so no backup)", res)
	}
	db := readBack(t, path)
	if db.Metadata.Region != "us" || db.Metadata.ExportedAt != now.Unix() || db.Characters["A B"].Name != "A" {
		t.Fatalf("file holds %+v", db)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("temporary file left behind")
	}
}

func TestWriteFileMergesKeepsAndDrops(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lua")
	old := DB{Characters: map[string]Character{
		"Kept Recent":   {Name: "Kept", UpdatedAt: now.Add(-24 * time.Hour).Unix()},
		"Stale Old":     {Name: "Stale", UpdatedAt: now.Add(-MaxAge - time.Hour).Unix()},
		"Refreshed One": {Name: "Refreshed", Level: 10, UpdatedAt: now.Add(-48 * time.Hour).Unix()},
	}}
	if err := os.WriteFile(path, Encode(old), 0o644); err != nil {
		t.Fatal(err)
	}
	fetched := map[string]Character{"Refreshed One": {Name: "Refreshed", Level: 20, UpdatedAt: now.Unix()}}
	res, err := WriteFile(path, fetched, WriteOptions{Backup: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 2 || res.Updated != 1 || res.Dropped != 1 {
		t.Fatalf("result %+v", res)
	}
	db := readBack(t, path)
	if _, ok := db.Characters["Stale Old"]; ok {
		t.Error("data older than 30 days was kept")
	}
	if db.Characters["Kept Recent"].Name != "Kept" {
		t.Error("a recent character not fetched this run was lost")
	}
	if db.Characters["Refreshed One"].Level != 20 {
		t.Error("the fetched data did not replace the old")
	}
	backup, err := os.ReadFile(res.Backup)
	if err != nil || string(backup) != string(Encode(old)) {
		t.Fatalf("backup missing or not the old content: %v", err)
	}
}

func TestWriteFileNoBackupWhenOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lua")
	if err := os.WriteFile(path, Encode(DB{}), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := WriteFile(path, nil, WriteOptions{Backup: false}, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Backup != "" {
		t.Fatalf("backup made with backups off: %s", res.Backup)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("a .bak file exists")
	}
}

func TestWriteFileRefusesUnreadableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lua")
	broken := []byte("UGRHelperDB = { -- cut off by a crash")
	if err := os.WriteFile(path, broken, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteFile(path, map[string]Character{"A B": {}}, WriteOptions{}, now); err == nil {
		t.Fatal("an unreadable file must stop the write")
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(broken) {
		t.Fatal("the unreadable file was changed")
	}
}

func TestWriteFileWritesDebug(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lua")
	if _, err := WriteFile(path, nil, WriteOptions{Debug: true}, now); err != nil {
		t.Fatal(err)
	}
	if !readBack(t, path).Debug {
		t.Fatal("debug option not written")
	}
}

func readBack(t *testing.T, path string) DB {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return db
}
