package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/blizzard"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/savedvars"
)

const roster = `{"members":[
 {"character":{"name":"Araglas","surname":"Swiftstrider","slug":"araglas-swiftstrider","level":34},"rank":2},
 {"character":{"name":"Low","surname":"Bie","slug":"low-bie","level":5},"rank":5},
 {"character":{"name":"Bro","surname":"Ken","slug":"bro-ken","level":40},"rank":5}]}`

const character = `{"name":"Araglas","surname":"Swiftstrider","level":34,
 "character_class":{"id":3,"name":"Hunter"},"race":{"id":1,"name":"Human"},
 "average_item_level":22,"last_login_timestamp":1795158818000}`

const professions = `{"primaries":[{"profession":{"id":165,"name":"Leatherworking"},
 "tiers":[{"skill_points":133,"max_skill_points":150,"known_recipes":[{"id":1353},{"id":1355}]}]}],
 "secondaries":[{"profession":{"id":185,"name":"Cooking"},"tiers":[{"skill_points":126,"max_skill_points":150}]}]}`

// hunterTrees is the Hunter class in the static data, in the game's order.
const hunterTrees = `{"id":3,"name":"Hunter","specializations":[
 {"id":50,"name":"Beast Mastery"},{"id":163,"name":"Marksmanship"},{"id":51,"name":"Survival"}]}`

// fakeClient serves the guild below. Passing noClassList makes the class
// list call answer 404, as when it cannot be read.
func fakeClient(t *testing.T, noClassList ...bool) *blizzard.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer","expires_in":86399}`))
	})
	reply := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }
	}
	mux.HandleFunc("/data/wow/guild/nameless/roster", reply(roster))
	mux.HandleFunc("/profile/wow/character/araglas-swiftstrider", reply(character))
	mux.HandleFunc("/profile/wow/character/araglas-swiftstrider/professions", reply(professions))
	mux.HandleFunc("/profile/wow/character/araglas-swiftstrider/specializations", reply(
		`{"specialization_groups":[{"is_active":true,"specializations":[{"specialization":{"id":163,"name":"Marksmanship"},"spent_points":25}]}]}`))
	if len(noClassList) == 0 || !noClassList[0] {
		mux.HandleFunc("/data/wow/playable-class/3", reply(hunterTrees))
	}
	mux.HandleFunc("/profile/wow/character/bro-ken", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	// low-bie (level 5) has no profile: the mux answers 404 for them.
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := blizzard.NewClientAt(context.Background(), "us", "id", "secret", srv.URL+"/token", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGuild(t *testing.T) {
	now := time.Unix(1795200000, 0)
	var seen []Progress
	res, err := Guild(context.Background(), fakeClient(t), "Nameless", "nameless", Levels{}, now, func(p Progress) { seen = append(seen, p) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Members != 3 || len(res.Characters) != 1 {
		t.Fatalf("members %d, characters %d", res.Members, len(res.Characters))
	}
	want := savedvars.Character{
		Name: "Araglas", Level: 34, Class: "HUNTER", Race: "Human", ItemLevel: 22,
		LastLogin: 1795158818, UpdatedAt: 1795200000,
		Professions: []savedvars.Profession{
			{ProfID: 165, Name: "Leatherworking", SkillRank: 133, SkillMax: 150, Recipes: []int{1353, 1355}},
			{ProfID: 185, Name: "Cooking", SkillRank: 126, SkillMax: 150},
		},
		Spec: savedvars.Spec{
			Active: "Marksmanship", ActiveID: 163,
			// The armory listed Marksmanship alone; the class's list fills
			// in the empty trees, in the game's order.
			Trees: []savedvars.Tree{st("Beast Mastery", 0), st("Marksmanship", 25), st("Survival", 0)},
		},
	}
	if got := res.Characters["Araglas Swiftstrider"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	// With no level range, the level 5 member is asked for like any other; the
	// API's 404 lists them with the roster's level and no reason is guessed.
	if !reflect.DeepEqual(res.Skipped, []Skip{{Name: "Low Bie", Level: 5}}) || len(res.OutOfRange) != 0 {
		t.Fatalf("skipped %v, out of range %v", res.Skipped, res.OutOfRange)
	}
	if len(res.Failed) != 1 || res.Failed[0].Name != "Bro Ken" || !strings.Contains(res.Failed[0].Reason, "500") {
		t.Fatalf("failed %+v: want Bro Ken with the server's error as the reason", res.Failed)
	}
	if len(seen) != 3 || seen[2] != (Progress{Guild: "Nameless", Done: 3, Total: 3, Skipped: 1, Failed: 1}) {
		t.Fatalf("progress %+v", seen)
	}
}

// The user's level range: members outside it are listed as out of range and
// never asked for; members inside it are fetched.
func TestGuildLevelRange(t *testing.T) {
	asked := map[string]bool{}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer","expires_in":86399}`))
	})
	mux.HandleFunc("/data/wow/guild/nameless/roster", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"members":[
		 {"character":{"name":"Too","surname":"Low","slug":"too-low","level":4},"rank":5},
		 {"character":{"name":"In","surname":"Range","slug":"in-range","level":20},"rank":5},
		 {"character":{"name":"Too","surname":"High","slug":"too-high","level":60},"rank":5}]}`))
	})
	mux.HandleFunc("/profile/wow/character/", func(w http.ResponseWriter, r *http.Request) {
		asked[strings.Split(strings.TrimPrefix(r.URL.Path, "/profile/wow/character/"), "/")[0]] = true
		http.NotFound(w, r)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := blizzard.NewClientAt(context.Background(), "us", "id", "secret", srv.URL+"/token", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	var last Progress
	res, err := Guild(context.Background(), c, "Nameless", "nameless", Levels{Min: 5, Max: 59}, time.Now(), func(p Progress) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asked, map[string]bool{"in-range": true}) {
		t.Fatalf("asked for %v: only the member inside 5 to 59 may be asked for", asked)
	}
	if want := []Skip{{Name: "Too Low", Level: 4}, {Name: "Too High", Level: 60}}; !reflect.DeepEqual(res.OutOfRange, want) {
		t.Fatalf("out of range %+v, want %+v", res.OutOfRange, want)
	}
	if !reflect.DeepEqual(res.Skipped, []Skip{{Name: "In Range", Level: 20}}) {
		t.Fatalf("skipped %+v: the member in range had no profile", res.Skipped)
	}
	if last != (Progress{Guild: "Nameless", Done: 3, Total: 3, Skipped: 3}) {
		t.Fatalf("progress %+v: out-of-range members count as skipped", last)
	}
}

func TestLevelsSkips(t *testing.T) {
	for _, tc := range []struct {
		levels Levels
		level  int
		want   bool
	}{
		{Levels{}, 1, false}, // off: every level is fetched
		{Levels{}, 80, false},
		{Levels{Min: 10, Max: 60}, 9, true},
		{Levels{Min: 10, Max: 60}, 10, false}, // both ends are inside
		{Levels{Min: 10, Max: 60}, 60, false},
		{Levels{Min: 10, Max: 60}, 61, true},
	} {
		if got := tc.levels.Skips(tc.level); got != tc.want {
			t.Errorf("%+v.Skips(%d) = %v, want %v", tc.levels, tc.level, got, tc.want)
		}
	}
}

// A member the API has no profile for is listed as skipped with the roster's
// level. 3 of 259 members at level 10 and up answered 404 in the live probe of
// 2026-11-26.
func TestGuildSkipsMissingProfile(t *testing.T) {
	asked := false
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer","expires_in":86399}`))
	})
	mux.HandleFunc("/data/wow/guild/nameless/roster", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"members":[{"character":{"name":"Gone","surname":"Dark","slug":"gone-dark","level":57},"rank":5}]}`))
	})
	mux.HandleFunc("/profile/wow/character/gone-dark", func(w http.ResponseWriter, r *http.Request) {
		asked = true
		http.NotFound(w, r)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := blizzard.NewClientAt(context.Background(), "us", "id", "secret", srv.URL+"/token", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	var last Progress
	res, err := Guild(context.Background(), c, "Nameless", "nameless", Levels{}, time.Now(), func(p Progress) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if !asked {
		t.Fatal("a level 57 member was not asked for")
	}
	if !reflect.DeepEqual(res.Skipped, []Skip{{Name: "Gone Dark", Level: 57}}) || len(res.Failed) != 0 || len(res.Characters) != 0 {
		t.Fatalf("skipped %+v failed %+v characters %d", res.Skipped, res.Failed, len(res.Characters))
	}
	if last != (Progress{Guild: "Nameless", Done: 1, Total: 1, Skipped: 1}) {
		t.Fatalf("progress %+v: the skip must be counted", last)
	}
}

func TestGuildWithoutClassList(t *testing.T) {
	// The class list could not be read: the member is still fetched, with the
	// trees the armory listed and nothing invented.
	res, err := Guild(context.Background(), fakeClient(t, true), "Nameless", "nameless", Levels{}, time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := res.Characters["Araglas Swiftstrider"].Spec.Trees
	if want := []savedvars.Tree{st("Marksmanship", 25)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("trees %+v, want %+v", got, want)
	}
	if len(res.Failed) != 1 {
		t.Fatalf("failed %v: a missing class list must not fail the member", res.Failed)
	}
}

// bt is a tree as the API reports it; st is one as the file stores it.
func bt(id int, name string, points int) blizzard.Tree {
	return blizzard.Tree{ID: id, Name: name, Points: points}
}

func st(name string, points int) savedvars.Tree {
	return savedvars.Tree{Name: name, Points: points}
}

func TestTrees(t *testing.T) {
	class := []blizzard.Tree{{ID: 50, Name: "Beast Mastery"}, {ID: 163, Name: "Marksmanship"}, {ID: 51, Name: "Survival"}}
	for _, tc := range []struct {
		name   string
		listed []blizzard.Tree
		class  []blizzard.Tree
		want   []savedvars.Tree
	}{
		{"all three listed", []blizzard.Tree{bt(50, "Beast Mastery", 9), bt(163, "Marksmanship", 37), bt(51, "Survival", 5)}, class,
			[]savedvars.Tree{st("Beast Mastery", 9), st("Marksmanship", 37), st("Survival", 5)}},
		{"empty trees filled, class order kept", []blizzard.Tree{bt(51, "Survival", 31), bt(50, "Beast Mastery", 2)}, class,
			[]savedvars.Tree{st("Beast Mastery", 2), st("Marksmanship", 0), st("Survival", 31)}},
		{"no class list", []blizzard.Tree{bt(163, "Marksmanship", 25)}, nil,
			[]savedvars.Tree{st("Marksmanship", 25)}},
		{"a tree the class list lacks", []blizzard.Tree{bt(163, "Marksmanship", 20), bt(999, "Unknown", 11)}, class,
			[]savedvars.Tree{st("Marksmanship", 20), st("Unknown", 11)}},
	} {
		if got := Trees(tc.listed, tc.class); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestConvertSecondLoadoutTrees(t *testing.T) {
	class := []blizzard.Tree{{ID: 50, Name: "Beast Mastery"}, {ID: 163, Name: "Marksmanship"}, {ID: 51, Name: "Survival"}}
	specs := []blizzard.Spec{
		{ID: 50, Name: "Beast Mastery", Active: true, Trees: []blizzard.Tree{bt(50, "Beast Mastery", 31), bt(163, "Marksmanship", 11)}},
		{ID: 163, Name: "Marksmanship", Active: false, Trees: []blizzard.Tree{bt(50, "Beast Mastery", 7), bt(163, "Marksmanship", 33), bt(51, "Survival", 1)}},
	}
	got := Convert(blizzard.Character{Name: "A"}, nil, specs, class, time.Unix(1, 0)).Spec
	want := savedvars.Spec{
		Active: "Beast Mastery", ActiveID: 50, Other: "Marksmanship", OtherID: 163,
		Trees:      []savedvars.Tree{st("Beast Mastery", 31), st("Marksmanship", 11), st("Survival", 0)},
		OtherTrees: []savedvars.Tree{st("Beast Mastery", 7), st("Marksmanship", 33), st("Survival", 1)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestConvertTalents(t *testing.T) {
	specs := []blizzard.Spec{
		{ID: 163, Name: "Marksmanship", Active: true, Talents: []blizzard.Talent{{TalentID: 134476, SpellID: 19426, Rank: 5}}},
		{ID: 51, Name: "Survival", Active: false, Talents: []blizzard.Talent{{TalentID: 134461, SpellID: 24293, Rank: 1}}},
	}
	got := Convert(blizzard.Character{Name: "A"}, nil, specs, nil, time.Unix(1795200000, 0))
	if want := []savedvars.Talent{{SpellID: 19426, TalentID: 134476, Rank: 5}}; !reflect.DeepEqual(got.Spec.Talents, want) {
		t.Fatalf("talents %+v, want %+v", got.Spec.Talents, want)
	}
	if want := []savedvars.Talent{{SpellID: 24293, TalentID: 134461, Rank: 1}}; !reflect.DeepEqual(got.Spec.OtherTalents, want) {
		t.Fatalf("other talents %+v, want %+v", got.Spec.OtherTalents, want)
	}
	// Dibs uses updated_at as the talents' fetch time: it must be the fetch's
	// start time, not the file's write time.
	if got.UpdatedAt != 1795200000 {
		t.Fatalf("updated_at %d, want the fetch time", got.UpdatedAt)
	}
}

func TestGuildUnknown(t *testing.T) {
	if _, err := Guild(context.Background(), fakeClient(t), "Nobody", "nobody", Levels{}, time.Now(), nil); err == nil {
		t.Fatal("an unknown guild must be an error")
	}
}

func TestGuildStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	res, err := Guild(ctx, fakeClient(t), "Nameless", "nameless", Levels{}, time.Now(), func(Progress) {
		calls++
		cancel() // the user pressed Stop after the first member
	})
	if err == nil {
		t.Fatal("a cancelled fetch must report it")
	}
	if calls != 1 || len(res.Characters) != 1 {
		t.Fatalf("progress calls %d, characters %d: it kept going after Stop", calls, len(res.Characters))
	}
}

func TestClassToken(t *testing.T) {
	for in, want := range map[string]string{"Hunter": "HUNTER", "Death Knight": "DEATHKNIGHT", "Demon Hunter": "DEMONHUNTER", "": ""} {
		if got := ClassToken(in); got != want {
			t.Errorf("ClassToken(%q) = %q, want %q", in, got, want)
		}
	}
}
