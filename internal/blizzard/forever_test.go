package blizzard

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// serveFixtures answers each API path with a file from testdata/.
func serveFixtures(t *testing.T, files map[string]string) *Client {
	t.Helper()
	c, _ := fakeBlizzard(t, func(w http.ResponseWriter, r *http.Request) {
		name, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		// Game data (a class) is static; everything about a character or
		// guild is profile data.
		want := "profile-forever-us"
		if strings.HasPrefix(r.URL.Path, "/data/wow/playable-") {
			want = "static-forever-us"
		}
		if got := r.URL.Query().Get("namespace"); got != want {
			t.Errorf("%s asked in namespace %q, want %q", r.URL.Path, got, want)
		}
		body, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(body)
	})
	return c
}

func TestGuildRoster(t *testing.T) {
	c := serveFixtures(t, map[string]string{"/data/wow/guild/nameless/roster": "roster.json"})
	got, err := c.GuildRoster(context.Background(), "nameless")
	if err != nil {
		t.Fatal(err)
	}
	want := []RosterMember{
		{Name: "Araglas", Surname: "Swiftstrider", Slug: "araglas-swiftstrider", Level: 34, ClassID: 3, RaceID: 1, Rank: 2},
		{Name: "Test", Surname: "Lowbie", Slug: "test-lowbie", Level: 5, ClassID: 8, RaceID: 7, Rank: 5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if got[0].FullName() != "Araglas Swiftstrider" {
		t.Fatalf("FullName = %q", got[0].FullName())
	}
}

func TestGuildRosterUnknownGuild(t *testing.T) {
	c := serveFixtures(t, nil)
	if _, err := c.GuildRoster(context.Background(), "no-such-guild"); err == nil {
		t.Fatal("an unknown guild must be an error")
	}
}

func TestCharacter(t *testing.T) {
	c := serveFixtures(t, map[string]string{"/profile/wow/character/araglas-swiftstrider": "character.json"})
	got, err := c.Character(context.Background(), "araglas-swiftstrider")
	if err != nil {
		t.Fatal(err)
	}
	want := Character{
		Name: "Araglas", Surname: "Swiftstrider", Level: 34, ClassID: 3, ClassName: "Hunter",
		RaceName: "Human", AverageItemLevel: 22, LastLoginMillis: 1795158818000,
	}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestProfessions(t *testing.T) {
	c := serveFixtures(t, map[string]string{"/profile/wow/character/araglas-swiftstrider/professions": "professions.json"})
	got, err := c.Professions(context.Background(), "araglas-swiftstrider")
	if err != nil {
		t.Fatal(err)
	}
	want := []Profession{
		{ID: 165, Name: "Leatherworking", Skill: 133, MaxSkill: 150, Primary: true, RecipeIDs: []int{1353, 1355}},
		{ID: 393, Name: "Skinning", Skill: 223, MaxSkill: 225, Primary: true, RecipeIDs: []int{4768}},
		{ID: 185, Name: "Cooking", Skill: 126, MaxSkill: 150, Primary: false, RecipeIDs: []int{1873}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestSpecializations(t *testing.T) {
	c := serveFixtures(t, map[string]string{"/profile/wow/character/araglas-swiftstrider/specializations": "specializations.json"})
	got, err := c.Specializations(context.Background(), "araglas-swiftstrider")
	if err != nil {
		t.Fatal(err)
	}
	want := []Spec{
		// 25 points beats Beast Mastery's 5; the trees keep the reply's order.
		// Talents tree by tree in the reply's order; the rank-0 Careful Aim
		// entry is left out.
		{ID: 163, Name: "Marksmanship", Active: true, Trees: []Tree{
			{ID: 50, Name: "Beast Mastery", Points: 5}, {ID: 163, Name: "Marksmanship", Points: 25}},
			Talents: []Talent{
				{TalentID: 134422, SpellID: 19552, Rank: 5}, {TalentID: 134476, SpellID: 19426, Rank: 5}}},
		{ID: 51, Name: "Survival", Active: false, Trees: []Tree{{ID: 51, Name: "Survival", Points: 30}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestClassTrees(t *testing.T) {
	c := serveFixtures(t, map[string]string{"/data/wow/playable-class/3": "playable-class.json"})
	got, err := c.ClassTrees(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []Tree{{ID: 50, Name: "Beast Mastery"}, {ID: 163, Name: "Marksmanship"}, {ID: 51, Name: "Survival"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if _, err := c.ClassTrees(context.Background(), 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown class: err %v, want ErrNotFound", err)
	}
}

func TestJoinName(t *testing.T) {
	if JoinName("Araglas", "Swiftstrider") != "Araglas Swiftstrider" {
		t.Error("first and surname must join with a space")
	}
	if JoinName("Solo", "") != "Solo" {
		t.Error("no surname must give the first name alone")
	}
}
