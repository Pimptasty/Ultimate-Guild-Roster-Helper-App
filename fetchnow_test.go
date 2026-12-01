package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/config"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/fetch"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/savedvars"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wowpaths"
)

// fetchService is a set-up service: client, guild Nameless, two folders, WoW
// closed, a fixed clock, and the events it emits collected.
func fetchService(t *testing.T) (*AppService, []string, *[]fetch.Progress) {
	t.Helper()
	s := newTestService(t)
	if err := s.SetClientSecret("secret"); err != nil {
		t.Fatal(err)
	}
	folders := []string{t.TempDir(), t.TempDir()}
	cfg := config.Config{
		ClientID: "id",
		Guilds:   []config.Guild{{Name: "Nameless", Slug: "nameless", Region: "us"}},
		Folders:  folders,
		Backup:   true,
	}
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	var events []fetch.Progress
	s.emitter = func(name string, data any) {
		if name == ProgressEvent {
			events = append(events, data.(fetch.Progress))
		}
	}
	s.gameCheck = func() (string, error) { return "", nil }
	s.clock = func() time.Time { return time.Unix(1795200000, 0) }
	return s, folders, &events
}

func TestFetchNowWritesEveryFolder(t *testing.T) {
	s, folders, events := fetchService(t)
	sum, err := s.FetchNow()
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Guilds) != 1 || sum.Guilds[0].Members != 2 || sum.Guilds[0].Fetched != 1 || len(sum.Guilds[0].Skipped) != 1 {
		t.Fatalf("guild summary %+v", sum.Guilds)
	}
	if len(sum.Writes) != 2 || len(sum.Errors) != 0 {
		t.Fatalf("writes %+v errors %v", sum.Writes, sum.Errors)
	}
	for _, dir := range folders {
		b, err := os.ReadFile(filepath.Join(dir, wowpaths.SavedVariablesFile))
		if err != nil {
			t.Fatal(err)
		}
		db, err := savedvars.Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		c := db.Characters["A B"]
		if c.Class != "MAGE" || c.Level != 60 || len(c.Professions) != 1 || c.Professions[0].ProfID != 197 {
			t.Fatalf("%s holds %+v", dir, c)
		}
		if db.Metadata.Region != "us" || db.Metadata.ExportedAt != 1795200000 {
			t.Fatalf("metadata %+v", db.Metadata)
		}
	}
	if len(*events) != 2 || (*events)[1].Done != 2 {
		t.Fatalf("progress events %+v", *events)
	}
}

// Ultimate Profession Master's request (inbox thread 99b717fa): each known
// recipe's spell id, from the game data table, written beside the recipes.
func TestFetchNowWritesRecipeSpells(t *testing.T) {
	s, folders, _ := fetchService(t)
	s.recipeSpells = func(context.Context) (map[int]int, string, error) {
		return map[int]int{2359: 2963, 6578: 12046}, "1.60.1.70938", nil
	}
	sum, err := s.FetchNow()
	if err != nil {
		t.Fatal(err)
	}
	if sum.SpellsBuild != "1.60.1.70938" || sum.SpellsError != "" {
		t.Fatalf("summary %+v", sum)
	}
	b, err := os.ReadFile(filepath.Join(folders[0], wowpaths.SavedVariablesFile))
	if err != nil {
		t.Fatal(err)
	}
	db, err := savedvars.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	p := db.Characters["A B"].Professions[0]
	if !reflect.DeepEqual(p.Recipes, []int{2359, 9999, 6578}) || !reflect.DeepEqual(p.Spells, []int{2963, 12046}) {
		t.Fatalf("recipes %v spells %v: a recipe the table lacks is left out of spells", p.Recipes, p.Spells)
	}
}

// wago.tools down with nothing cached: the fetch is still written, without
// spells, and the summary says why.
func TestFetchNowWritesWithoutSpellsWhenLookupFails(t *testing.T) {
	s, folders, _ := fetchService(t)
	s.recipeSpells = func(context.Context) (map[int]int, string, error) {
		return nil, "", errors.New("wago down")
	}
	sum, err := s.FetchNow()
	if err != nil {
		t.Fatal(err)
	}
	if sum.SpellsError != "wago down" || sum.SpellsBuild != "" || len(sum.Writes) != 2 {
		t.Fatalf("summary %+v", sum)
	}
	b, err := os.ReadFile(filepath.Join(folders[0], wowpaths.SavedVariablesFile))
	if err != nil {
		t.Fatal(err)
	}
	db, err := savedvars.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if p := db.Characters["A B"].Professions[0]; p.Spells != nil || len(p.Recipes) != 3 {
		t.Fatalf("profession %+v", p)
	}
}

// Stop pressed during the lookup writes nothing, like any other stop.
func TestFetchNowStoppedDuringSpellLookup(t *testing.T) {
	s, folders, _ := fetchService(t)
	s.recipeSpells = func(context.Context) (map[int]int, string, error) {
		return nil, "", context.Canceled
	}
	sum, err := s.FetchNow()
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Stopped || len(sum.Writes) != 0 {
		t.Fatalf("summary %+v", sum)
	}
	if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); !os.IsNotExist(err) {
		t.Fatal("a stopped fetch wrote a file")
	}
}

func TestHasRecipes(t *testing.T) {
	if hasRecipes(map[string]savedvars.Character{"A B": {Professions: []savedvars.Profession{{ProfID: 1}}}}) {
		t.Fatal("no recipes reported as some")
	}
	if !hasRecipes(map[string]savedvars.Character{"A B": {Professions: []savedvars.Profession{{ProfID: 1, Recipes: []int{5}}}}}) {
		t.Fatal("a recipe not seen")
	}
}

func TestFetchNowRefusesWhileWoWRuns(t *testing.T) {
	s, folders, _ := fetchService(t)
	s.gameCheck = func() (string, error) { return "Wow.exe", nil }
	_, err := s.FetchNow()
	if err == nil || !strings.Contains(err.Error(), "Wow.exe") {
		t.Fatalf("got %v, want a refusal naming the game", err)
	}
	if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); !os.IsNotExist(err) {
		t.Fatal("a file was written while WoW was running")
	}
}

func TestFetchNowNeedsSetup(t *testing.T) {
	s := newTestService(t)
	s.gameCheck = func() (string, error) { return "", nil }
	if _, err := s.FetchNow(); err == nil {
		t.Fatal("fetched with no setup")
	}
}

func TestFetchNowReportsUnwritableFolder(t *testing.T) {
	s, folders, _ := fetchService(t)
	// An unreadable existing file in the first folder: that folder is left
	// alone and reported, the second is still written.
	bad := filepath.Join(folders[0], wowpaths.SavedVariablesFile)
	if err := os.WriteFile(bad, []byte("UGRHelperDB = {"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := s.FetchNow()
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Errors) != 1 || len(sum.Writes) != 1 {
		t.Fatalf("errors %v writes %+v", sum.Errors, sum.Writes)
	}
}

func TestStopFetchWritesNothing(t *testing.T) {
	s, folders, _ := fetchService(t)
	// Stop as soon as the first member is reported.
	s.emitter = func(string, any) { s.StopFetch() }
	sum, err := s.FetchNow()
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Stopped || len(sum.Writes) != 0 {
		t.Fatalf("summary %+v", sum)
	}
	if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); !os.IsNotExist(err) {
		t.Fatal("a stopped fetch wrote a file")
	}
	// StopFetch with nothing running is harmless.
	s.StopFetch()
}
