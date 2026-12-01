package wago

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The header and three rows of the real table (1.60.1.70938, read 2026-12-01
// from ProfessionDB/tools/wago_cache), plus a row with no spell.
const tableCSV = `AbilityVerb_lang,AbilityAllVerb_lang,ID,SkillLine,Spell,MinSkillLineRank
,,1535,185,2538,1
,,2359,197,2963,1
,,6578,197,12046,1
,,7000,197,0,1
`

type fake struct {
	builds   string
	tables   map[string]string // build -> CSV
	asked    []string
	buildErr bool
}

func (f *fake) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r.URL.RequestURI())
		if r.Header.Get("User-Agent") != "UGRHelperApp" {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}
		switch {
		case r.URL.Path == "/api/builds":
			if f.buildErr {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			w.Write([]byte(f.builds))
		case r.URL.Path == "/db2/SkillLineAbility/csv":
			body, ok := f.tables[r.URL.Query().Get("build")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func source(t *testing.T, f *fake) *Source {
	return &Source{BaseURL: f.server(t).URL, CacheDir: t.TempDir()}
}

func TestParse(t *testing.T) {
	got, err := Parse([]byte(utf8BOM + tableCSV))
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]int{1535: 2538, 2359: 2963, 6578: 12046}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v (a row with spell 0 is left out)", got, want)
	}
}

func TestParseRefusesWrongTable(t *testing.T) {
	for name, body := range map[string]string{
		"empty":      "",
		"no Spell":   "ID,SkillLine\n1,2\n",
		"no rows":    "ID,Spell\n",
		"only zeros": "ID,Spell\n1,0\n",
		"bad quote":  "ID,Spell\n1,\"2\n",
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestParseSkipsShortAndNonNumericRows(t *testing.T) {
	got, err := Parse([]byte("ID,Spell\n1,10\nx,11\n3\n4,y\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[int]int{1: 10}) {
		t.Fatalf("got %v", got)
	}
}

func TestSpellsKeepsOrderAndLeavesOutUnknown(t *testing.T) {
	table := map[int]int{1: 10, 3: 30}
	if got := Spells([]int{3, 2, 1}, table); !reflect.DeepEqual(got, []int{30, 10}) {
		t.Fatalf("got %v", got)
	}
	if got := Spells([]int{2}, table); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestLatestBuildPicksNewestOfProduct(t *testing.T) {
	f := &fake{builds: `{
		"wowf": [{"version":"1.60.1.70399"}, "1.60.1.70938", {"version":"1.60.1.9999"}, {"version":"junk"}, 5],
		"wow_classic_beta": [{"version":"1.60.1.99999"}]
	}`}
	got, err := source(t, f).LatestBuild(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.60.1.70938" {
		t.Fatalf("got %s: must compare numerically and ignore other products", got)
	}
}

func TestLatestBuildErrors(t *testing.T) {
	for name, body := range map[string]string{
		"no product": `{"wow":["12.1.0.1"]}`,
		"not json":   `nope`,
	} {
		if _, err := source(t, &fake{builds: body}).LatestBuild(context.Background()); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := source(t, &fake{buildErr: true}).LatestBuild(context.Background()); err == nil {
		t.Error("HTTP 502: no error")
	}
}

func TestRecipeSpellsFetchesThenCaches(t *testing.T) {
	f := &fake{builds: `{"wowf":["1.60.1.70938"]}`, tables: map[string]string{"1.60.1.70938": tableCSV}}
	s := source(t, f)
	got, build, err := s.RecipeSpells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if build != "1.60.1.70938" || got[6578] != 12046 {
		t.Fatalf("build %s, spells %v", build, got)
	}
	if _, err := os.Stat(filepath.Join(s.CacheDir, "1.60.1.70938__SkillLineAbility.csv")); err != nil {
		t.Fatalf("not cached: %v", err)
	}
	f.asked = nil
	if _, _, err := s.RecipeSpells(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.asked) != 1 || f.asked[0] != "/api/builds" {
		t.Fatalf("second run asked %v; the table must come from the cache", f.asked)
	}
}

func TestRecipeSpellsFallsBackToCacheWhenWagoIsDown(t *testing.T) {
	f := &fake{buildErr: true}
	s := source(t, f)
	if err := os.WriteFile(filepath.Join(s.CacheDir, "1.60.1.70399__SkillLineAbility.csv"), []byte("ID,Spell\n1,10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.CacheDir, "1.60.1.70938__SkillLineAbility.csv"), []byte(tableCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	got, build, err := s.RecipeSpells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if build != "1.60.1.70938" || got[2359] != 2963 {
		t.Fatalf("build %s, spells %v: must use the newest cached build", build, got)
	}
}

func TestRecipeSpellsWithNoCacheAndWagoDownIsAnError(t *testing.T) {
	if _, _, err := source(t, &fake{buildErr: true}).RecipeSpells(context.Background()); err == nil {
		t.Fatal("no error")
	}
}

func TestRecipeSpellsCachedTableUnreadable(t *testing.T) {
	s := source(t, &fake{buildErr: true})
	if err := os.WriteFile(filepath.Join(s.CacheDir, "1.60.1.70938__SkillLineAbility.csv"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RecipeSpells(context.Background()); err == nil {
		t.Fatal("no error for a damaged cache")
	}
}

func TestRecipeSpellsRefusesShortExport(t *testing.T) {
	var big strings.Builder
	big.WriteString("ID,Spell\n")
	for i := 1; i <= 100; i++ {
		big.WriteString(strconv.Itoa(i) + "," + strconv.Itoa(i+1000) + "\n")
	}
	f := &fake{builds: `{"wowf":["1.60.1.80000"]}`, tables: map[string]string{"1.60.1.80000": "ID,Spell\n1,1001\n"}}
	s := source(t, f)
	if err := os.WriteFile(filepath.Join(s.CacheDir, "1.60.1.70938__SkillLineAbility.csv"), []byte(big.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	got, build, err := s.RecipeSpells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if build != "1.60.1.70938" || len(got) != 100 {
		t.Fatalf("build %s with %d recipes: a 1%% export must be refused and the cache used", build, len(got))
	}
	if _, err := os.Stat(filepath.Join(s.CacheDir, "1.60.1.80000__SkillLineAbility.csv")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the short export was cached: %v", err)
	}
}

func TestRecipeSpellsRefusesDamagedDownload(t *testing.T) {
	f := &fake{builds: `{"wowf":["1.60.1.70938"]}`, tables: map[string]string{"1.60.1.70938": "not,a,table\n"}}
	if _, _, err := source(t, f).RecipeSpells(context.Background()); err == nil {
		t.Fatal("no error")
	}
}

func TestRecipeSpellsMissingBuildTable(t *testing.T) {
	f := &fake{builds: `{"wowf":["1.60.1.70938"]}`, tables: map[string]string{}}
	if _, _, err := source(t, f).RecipeSpells(context.Background()); err == nil {
		t.Fatal("no error for HTTP 404")
	}
}

func TestRecipeSpellsStopped(t *testing.T) {
	f := &fake{builds: `{"wowf":["1.60.1.70938"]}`, tables: map[string]string{"1.60.1.70938": tableCSV}}
	s := source(t, f)
	if err := os.WriteFile(filepath.Join(s.CacheDir, "1.60.1.70399__SkillLineAbility.csv"), []byte(tableCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.RecipeSpells(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v; a stopped fetch must not fall back to the cache", err)
	}
}

func TestRecipeSpellsCacheDirUnwritable(t *testing.T) {
	f := &fake{builds: `{"wowf":["1.60.1.70938"]}`, tables: map[string]string{"1.60.1.70938": tableCSV}}
	s := source(t, f)
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s.CacheDir = filepath.Join(file, "sub")
	if _, _, err := s.RecipeSpells(context.Background()); err == nil {
		t.Fatal("no error when the cache cannot be written")
	}
}

func TestGetRefusesCutBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("short"))
	}))
	defer srv.Close()
	s := &Source{BaseURL: srv.URL, CacheDir: t.TempDir()}
	if _, err := s.get(context.Background(), srv.URL); err == nil {
		t.Fatal("no error for a body shorter than its Content-Length")
	}
}

func TestGetBadURL(t *testing.T) {
	s := &Source{}
	if _, err := s.get(context.Background(), "://bad"); err == nil {
		t.Fatal("no error")
	}
}

func TestNew(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if s.BaseURL != "https://wago.tools" || !strings.HasSuffix(s.CacheDir, filepath.Join("UGRHelperApp", "wago")) {
		t.Fatalf("%+v", s)
	}
	if s.client() != http.DefaultClient {
		t.Fatal("nil HTTP must use the default client")
	}
}
