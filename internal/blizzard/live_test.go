//go:build live

// The live probe: real calls to the WoW Forever API, to learn what it returns.
// It is not part of `go test ./...`; run it with
//
//	go test -tags live -run TestLive -v ./internal/blizzard
//
// and these environment variables:
//
//	UGRH_CLIENT_ID             a Blizzard API client's ID
//	UGRH_CLIENT_SECRET_FILE    a file holding only its secret (kept off the
//	                           command line, which shells and tools log)
//	UGRH_REGION                us, eu, kr or tw (default us)
//	UGRH_GUILD                 a Forever guild name (TestLiveForever and
//	                           TestLiveTalents)
//	UGRH_CHARACTER             "First Surname" of a level 10+ member
//	                           (TestLiveForever only)
//
// Unset, each falls back to what the app itself saved: the secret (and the
// client ID, when "Remember Client ID on this PC" was ticked) from the OS
// credential store, and the client ID, region and guild from the app's
// settings file (its first guild). So with the app set up, no variable is
// needed:
//
//	go test -tags live -count=1 -run TestLiveTalents -v ./internal/blizzard
//
// Each reply is saved under testdata/live/ (git-ignored: it holds real
// players' names) so the parsing code can be written and tested against it.
package blizzard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/config"
	"github.com/zalando/go-keyring"
	"golang.org/x/time/rate"
)

func liveEnv(t *testing.T, name string) string {
	t.Helper()
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		t.Fatalf("%s is not set; see the comment at the top of live_test.go", name)
	}
	return v
}

// appConfig is the app's own settings file: the unpackaged app's, or else the
// installed MSIX app's private copy (Windows keeps one per package, under
// %LOCALAPPDATA%\Packages\<package>\LocalCache\Roaming). Zero when neither
// exists.
func appConfig(t *testing.T) config.Config {
	t.Helper()
	paths := []string{}
	if p, err := config.DefaultPath(); err == nil {
		paths = append(paths, p)
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		found, _ := filepath.Glob(filepath.Join(local, "Packages", "*UltimateGuildRosterHelper*", "LocalCache", "Roaming", "UGRHelperApp", "config.json"))
		paths = append(paths, found...)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		cfg, err := config.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("app settings: %s", p)
		return cfg
	}
	return config.Config{}
}

// liveGuild is UGRH_GUILD, or else the first guild in the app's settings.
func liveGuild(t *testing.T) string {
	t.Helper()
	if g := strings.TrimSpace(os.Getenv("UGRH_GUILD")); g != "" {
		return g
	}
	if cfg := appConfig(t); len(cfg.Guilds) > 0 {
		return cfg.Guilds[0].Name
	}
	t.Fatal("UGRH_GUILD is not set and the app has no guild saved; see the comment at the top of live_test.go")
	return ""
}

func liveClient(t *testing.T) (*Client, string) {
	t.Helper()
	cfg := appConfig(t)
	region := strings.TrimSpace(os.Getenv("UGRH_REGION"))
	if region == "" && len(cfg.Guilds) > 0 {
		region = cfg.Guilds[0].Region
	}
	if region == "" {
		region = "us"
	}
	id, secret := strings.TrimSpace(os.Getenv("UGRH_CLIENT_ID")), ""
	if file := strings.TrimSpace(os.Getenv("UGRH_CLIENT_SECRET_FILE")); file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		secret = strings.TrimSpace(string(b))
	}
	// The app's own entries (secrets.go in package main: keyringService and
	// its two user names).
	if id == "" {
		id, _ = keyring.Get("UGRHelperApp", "blizzard-client-id")
	}
	if id == "" {
		id = cfg.ClientID
	}
	if secret == "" {
		secret, _ = keyring.Get("UGRHelperApp", "blizzard-client-secret")
	}
	if id == "" || secret == "" {
		t.Fatal("no client ID and secret: set UGRH_CLIENT_ID and UGRH_CLIENT_SECRET_FILE, or save both in the app (ticking Remember Client ID on this PC)")
	}
	c, err := NewClient(context.Background(), region, id, secret)
	if err != nil {
		t.Fatal(err)
	}
	return c, region
}

// Each call below ends when Blizzard answers or the connection fails.

func TestLiveToken(t *testing.T) {
	c, _ := liveClient(t)
	if err := c.CheckToken(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestLiveForever(t *testing.T) {
	c, region := liveClient(t)
	ctx := context.Background()
	guild := liveEnv(t, "UGRH_GUILD")
	first, surname, ok := strings.Cut(liveEnv(t, "UGRH_CHARACTER"), " ")
	if !ok {
		t.Fatal(`UGRH_CHARACTER must be "First Surname"`)
	}

	dir := filepath.Join("testdata", "live")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ns := c.ProfileNamespace()
	slug := CharacterSlug(first, surname)
	for _, call := range []struct{ name, path string }{
		{"roster", GuildRosterPath(Slug(guild))},
		{"character", CharacterPath(slug)},
		{"professions", ProfessionsPath(slug)},
		{"specializations", CharacterPath(slug) + "/specializations"},
	} {
		body, err := c.GetRaw(ctx, call.path, ns)
		if err != nil {
			t.Errorf("%s (%s, %s): %v", call.name, call.path, ns, err)
			continue
		}
		file := filepath.Join(dir, region+"-"+call.name+".json")
		if err := os.WriteFile(file, body, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d bytes saved to %s", call.name, len(body), file)
	}
}

// TestLiveLevels learns whether the API's missing profiles (404) follow the
// roster level, for the request to skip members below level 10 without asking
// (inbox thread 2f988997). It asks for every member's profile and logs, for
// each level, how many members there are and how many answered 404, with the
// names of any 404 at level 10 or above and any profile found below 10.
func TestLiveLevels(t *testing.T) {
	c, _ := liveClient(t)
	ctx := context.Background()
	members, err := c.GuildRoster(ctx, Slug(liveGuild(t)))
	if err != nil {
		t.Fatal(err)
	}
	limit := rate.NewLimiter(10, 1)
	total, missing := map[int]int{}, map[int]int{}
	for _, m := range members {
		if err := limit.Wait(ctx); err != nil {
			t.Fatal(err)
		}
		_, err := c.Character(ctx, m.Slug)
		total[m.Level]++
		switch {
		case errors.Is(err, ErrNotFound):
			missing[m.Level]++
			if m.Level >= 10 {
				t.Logf("404 at level %d: %s", m.Level, m.FullName())
			}
		case err != nil:
			t.Errorf("%s: %v", m.FullName(), err)
		case m.Level < 10:
			t.Logf("profile found below 10, level %d: %s", m.Level, m.FullName())
		}
	}
	var below, belowMissing, above, aboveMissing int
	for lvl, n := range total {
		t.Logf("level %d: %d members, %d with no profile", lvl, n, missing[lvl])
		if lvl < 10 {
			below, belowMissing = below+n, belowMissing+missing[lvl]
		} else {
			above, aboveMissing = above+n, aboveMissing+missing[lvl]
		}
	}
	t.Logf("SUMMARY below 10: %d members, %d with no profile; 10 and up: %d members, %d with no profile", below, belowMissing, above, aboveMissing)
}

// TestLiveTalents learns what Forever reports about talent trees, for
// Ultimate Guild Roster's per-tree points (inbox thread 3c36c252): whether a
// tree with no points is listed, in what order the trees come, whether a
// second loadout appears, and what the class's tree list in the static data
// says. For every class in the guild it takes up to three members at level 10+
// and logs each loadout's trees with their points; replies are saved under
// testdata/live/talents/.
func TestLiveTalents(t *testing.T) {
	c, region := liveClient(t)
	ctx := context.Background()
	members, err := c.GuildRoster(ctx, Slug(liveGuild(t)))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("testdata", "live", "talents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, body []byte) {
		if err := os.WriteFile(filepath.Join(dir, region+"-"+name+".json"), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The same pace as the app's fetch (fetch.CallsPerSecond), well under
	// Blizzard's limit.
	limit := rate.NewLimiter(10, 1)
	get := func(path, ns string) ([]byte, error) {
		if err := limit.Wait(ctx); err != nil {
			return nil, err
		}
		return c.GetRaw(ctx, path, ns)
	}

	static := c.StaticNamespace()
	perClass := map[int]int{}
	for _, m := range members {
		if m.Level < 10 || perClass[m.ClassID] >= 3 {
			continue
		}
		if perClass[m.ClassID] == 0 {
			body, err := get(fmt.Sprintf("/data/wow/playable-class/%d", m.ClassID), static)
			if err != nil {
				t.Logf("class %d in %s: %v", m.ClassID, static, err)
			} else {
				save(fmt.Sprintf("class-%d", m.ClassID), body)
				var cls struct {
					Name  string  `json:"name"`
					Specs []idRef `json:"specializations"`
				}
				_ = json.Unmarshal(body, &cls)
				t.Logf("class %d %s: static trees %v", m.ClassID, cls.Name, cls.Specs)
			}
		}
		body, err := get(CharacterPath(m.Slug)+"/specializations", c.ProfileNamespace())
		if err != nil {
			t.Logf("%s (class %d, level %d): %v", m.FullName(), m.ClassID, m.Level, err)
			continue
		}
		perClass[m.ClassID]++
		save(fmt.Sprintf("specs-%d-%d", m.ClassID, perClass[m.ClassID]), body)
		var r specializationsReply
		if err := json.Unmarshal(body, &r); err != nil {
			t.Errorf("%s: %v", m.FullName(), err)
			continue
		}
		for gi, g := range r.Groups {
			trees := make([]string, 0, len(g.Trees))
			for _, tr := range g.Trees {
				trees = append(trees, fmt.Sprintf("%s(%d)=%d", tr.Specialization.Name, tr.Specialization.ID, tr.SpentPoints))
			}
			t.Logf("class %d level %d group %d active=%v: %s", m.ClassID, m.Level, gi, g.IsActive, strings.Join(trees, " "))
		}
	}
}

// TestLiveRecipes learns whether Forever's game data gives a known recipe's
// spell id, for Ultimate Profession Master's request to read spell ids
// straight from the app (inbox thread 99b717fa). It takes the first members at
// level 10+ with professions until it has up to five recipes per profession,
// asks /data/wow/recipe/{id} in the static namespace for each, and logs the
// reply's top-level fields and any field naming a spell. Replies are saved
// under testdata/live/recipes/.
func TestLiveRecipes(t *testing.T) {
	c, region := liveClient(t)
	ctx := context.Background()
	members, err := c.GuildRoster(ctx, Slug(liveGuild(t)))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("testdata", "live", "recipes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	limit := rate.NewLimiter(10, 1)
	get := func(path, ns string) ([]byte, error) {
		if err := limit.Wait(ctx); err != nil {
			return nil, err
		}
		return c.GetRaw(ctx, path, ns)
	}

	perProf := map[string][]int{}
	for _, m := range members {
		if m.Level < 10 || len(perProf) >= 8 {
			continue
		}
		if err := limit.Wait(ctx); err != nil {
			t.Fatal(err)
		}
		profs, err := c.Professions(ctx, m.Slug)
		if err != nil {
			continue
		}
		for _, p := range profs {
			for _, id := range p.RecipeIDs {
				if len(perProf[p.Name]) < 5 {
					perProf[p.Name] = append(perProf[p.Name], id)
				}
			}
		}
	}

	static := c.StaticNamespace()
	asked, withSpell := 0, 0
	for prof, ids := range perProf {
		for _, id := range ids {
			body, err := get(fmt.Sprintf("/data/wow/recipe/%d", id), static)
			asked++
			if err != nil {
				t.Logf("%s recipe %d in %s: %v", prof, id, static, err)
				continue
			}
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-recipe-%d.json", region, id)), body, 0o644); err != nil {
				t.Fatal(err)
			}
			var top map[string]json.RawMessage
			_ = json.Unmarshal(body, &top)
			keys := make([]string, 0, len(top))
			spell := ""
			for k, v := range top {
				keys = append(keys, k)
				if strings.Contains(strings.ToLower(k), "spell") {
					spell += " " + k + "=" + truncate(string(v), 120)
				}
			}
			if spell != "" {
				withSpell++
			}
			t.Logf("%s recipe %d: fields %v; spell fields:%s", prof, id, keys, spell)
		}
	}
	t.Logf("SUMMARY %d recipes asked, %d replies name a spell", asked, withSpell)
}
