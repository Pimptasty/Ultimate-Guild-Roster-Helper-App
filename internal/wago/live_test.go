//go:build live

// The live check: the real wago.tools, to confirm the build list and the
// table still answer as the app expects. Not part of `go test ./...`; run it
// with
//
//	go test -tags live -count=1 -run TestLiveWago -v ./internal/wago
package wago

import (
	"context"
	"testing"
)

func TestLiveWago(t *testing.T) {
	s := &Source{BaseURL: "https://wago.tools", CacheDir: t.TempDir()}
	ctx := context.Background()
	build, err := s.LatestBuild(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("newest %s build: %s", Product, build)
	spells, got, err := s.RecipeSpells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("build %s: %d recipes with a spell", got, len(spells))
	// Checked against ProfessionDB's cached 1.60.1.70938 table on 2026-12-01:
	// Charred Wolf Meat, Bolt of Linen Cloth, Simple Kilt.
	for id, want := range map[int]int{1535: 2538, 2359: 2963, 6578: 12046} {
		if spells[id] != want {
			t.Errorf("recipe %d: spell %d, want %d", id, spells[id], want)
		}
	}
}
