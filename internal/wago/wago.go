// Package wago looks up a known recipe's spell id in the game's own data, as
// exported by wago.tools, because Blizzard's Web API never gives one: its
// recipe data carries only id, name, crafted item and reagents (live probe
// TestLiveRecipes, 2026-12-01, 38 recipes, none naming a spell; inbox thread
// 99b717fa).
//
// The armory's recipe id is the SkillLineAbility table's ID, and that table's
// Spell column is the recipe's spell (Ultimate Profession Master's check of 9
// ids, and this app's of 6578 -> 12046 Simple Kilt, both 2026-12-01). The app
// fetches that one table for WoW Forever's newest build and keeps it in the
// user's cache folder, so a player needs nothing but the app (operator,
// 2026-12-01: "real users will need to get that data and they won't have
// access to my code repos, pipelines or tools. we'll need to build the wago
// lookup into you").
//
// Libraries checked (operator directive 3b5a5e3b): no Go client for wago.tools
// exists (web search, 2026-12-01), so this is the standard library's net/http
// and encoding/csv; build numbers are compared with hashicorp/go-version.
// The URLs and the "wowf" product name follow ProfessionDB's own wago tooling
// (tools/pdb_common.py WAGO_BRANCH and wago_text).
package wago

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	version "github.com/hashicorp/go-version"
)

// Product is WoW Forever's live client on wago.tools. Not wow_classic_beta,
// which also carries 1.60.1 builds (ProfessionDB's measurement, 2026-11-14).
const Product = "wowf"

// Table is the DB2 table that maps a recipe id to its spell.
const Table = "SkillLineAbility"

// ShortRatio refuses a table with fewer recipes than this share of the
// previous build's: wago can serve an export cut short that still parses
// (ProfessionDB measured exports at 19% to 56% of their size, 2026-08-20), and
// spells quietly missing would look like recipes nobody knows.
const ShortRatio = 0.95

// utf8BOM is a byte order mark a CSV export may start with.
const utf8BOM = "\xef\xbb\xbf"

// Source fetches and caches the table. A request ends when wago.tools answers,
// the connection fails, or the caller's context is cancelled (the fetch's
// Stop button).
type Source struct {
	BaseURL  string       // https://wago.tools; a test server in tests
	CacheDir string       // where tables are kept between runs
	HTTP     *http.Client // nil: http.DefaultClient
}

// New is the app's Source: wago.tools, cached under the user's cache folder.
func New() (*Source, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return &Source{BaseURL: "https://wago.tools", CacheDir: filepath.Join(dir, "UGRHelperApp", "wago")}, nil
}

func (s *Source) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return http.DefaultClient
}

// get returns the body of a 200 answer. When the server announces a length,
// the body must match it: a cut response is an error, never data.
func (s *Source) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "UGRHelperApp")
	resp, err := s.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	if resp.ContentLength >= 0 && int64(len(body)) != resp.ContentLength {
		return nil, fmt.Errorf("%s: got %d bytes, expected %d", url, len(body), resp.ContentLength)
	}
	return body, nil
}

// LatestBuild is the newest build wago.tools lists for Product.
func (s *Source) LatestBuild(ctx context.Context) (string, error) {
	body, err := s.get(ctx, s.BaseURL+"/api/builds")
	if err != nil {
		return "", err
	}
	var all map[string][]json.RawMessage
	if err := json.Unmarshal(body, &all); err != nil {
		return "", fmt.Errorf("wago builds: %w", err)
	}
	var best *version.Version
	bestText := ""
	for _, raw := range all[Product] {
		// A row is a bare version string or an object carrying one
		// (ProfessionDB tools/check-build-pins.py _version).
		var text string
		if json.Unmarshal(raw, &text) != nil {
			var row struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &row) != nil {
				continue
			}
			text = row.Version
		}
		v, err := version.NewVersion(text)
		if err != nil {
			continue
		}
		if best == nil || v.GreaterThan(best) {
			best, bestText = v, text
		}
	}
	if best == nil {
		return "", fmt.Errorf("wago lists no %s build", Product)
	}
	return bestText, nil
}

// RecipeSpells is recipe id -> spell id for WoW Forever's newest build. The
// table is fetched once per build and cached; when wago.tools cannot be
// reached, the newest cached table is used instead, and only with no cache at
// all is it an error. build is the build the answer came from.
func (s *Source) RecipeSpells(ctx context.Context) (spells map[int]int, build string, err error) {
	build, err = s.LatestBuild(ctx)
	if err == nil {
		spells, err = s.table(ctx, build)
		if err == nil {
			return spells, build, nil
		}
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	cached, cbuild := s.newestCached()
	if cached == "" {
		return nil, "", err
	}
	body, rerr := os.ReadFile(cached)
	if rerr != nil {
		return nil, "", errors.Join(err, rerr)
	}
	spells, perr := Parse(body)
	if perr != nil {
		return nil, "", errors.Join(err, perr)
	}
	return spells, cbuild, nil
}

func (s *Source) cachePath(build string) string {
	return filepath.Join(s.CacheDir, build+"__"+Table+".csv")
}

// table is one build's table, from the cache or else from wago.tools.
func (s *Source) table(ctx context.Context, build string) (map[int]int, error) {
	if body, err := os.ReadFile(s.cachePath(build)); err == nil {
		if spells, err := Parse(body); err == nil {
			return spells, nil
		}
	}
	body, err := s.get(ctx, fmt.Sprintf("%s/db2/%s/csv?build=%s", s.BaseURL, Table, build))
	if err != nil {
		return nil, err
	}
	spells, err := Parse(body)
	if err != nil {
		return nil, fmt.Errorf("wago %s build %s: %w", Table, build, err)
	}
	if prev, pbuild := s.newestCached(); prev != "" {
		if old, err := os.ReadFile(prev); err == nil {
			if oldSpells, err := Parse(old); err == nil && float64(len(spells)) < float64(len(oldSpells))*ShortRatio {
				return nil, fmt.Errorf("wago %s build %s has %d recipes, build %s had %d: refused as cut short", Table, build, len(spells), pbuild, len(oldSpells))
			}
		}
	}
	if err := os.MkdirAll(s.CacheDir, 0o755); err != nil {
		return nil, err
	}
	tmp := s.cachePath(build) + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, s.cachePath(build)); err != nil {
		return nil, err
	}
	return spells, nil
}

// newestCached is the cached table of the highest build, or "".
func (s *Source) newestCached() (path, build string) {
	matches, _ := filepath.Glob(filepath.Join(s.CacheDir, "*__"+Table+".csv"))
	type entry struct {
		path, build string
		v           *version.Version
	}
	var found []entry
	for _, m := range matches {
		b := strings.TrimSuffix(filepath.Base(m), "__"+Table+".csv")
		if v, err := version.NewVersion(b); err == nil {
			found = append(found, entry{m, b, v})
		}
	}
	if len(found) == 0 {
		return "", ""
	}
	sort.Slice(found, func(i, j int) bool { return found[i].v.GreaterThan(found[j].v) })
	return found[0].path, found[0].build
}

// Parse reads a SkillLineAbility CSV into recipe id -> spell id, leaving out
// rows with no spell. A table without the ID and Spell columns, or with no
// rows, is an error rather than an empty answer.
func Parse(body []byte) (map[int]int, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte(utf8BOM))))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("reading header: %w", err)
	}
	idCol, spellCol := -1, -1
	for i, h := range header {
		switch h {
		case "ID":
			idCol = i
		case "Spell":
			spellCol = i
		}
	}
	if idCol < 0 || spellCol < 0 {
		return nil, errors.New("no ID and Spell columns")
	}
	out := map[int]int{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if idCol >= len(rec) || spellCol >= len(rec) {
			continue
		}
		id, err1 := strconv.Atoi(rec[idCol])
		spell, err2 := strconv.Atoi(rec[spellCol])
		if err1 != nil || err2 != nil || spell <= 0 {
			continue
		}
		out[id] = spell
	}
	if len(out) == 0 {
		return nil, errors.New("no recipes in the table")
	}
	return out, nil
}

// Spells maps recipe ids to spell ids in the same order, leaving out a recipe
// the table does not know. nil when none is known.
func Spells(recipes []int, table map[int]int) []int {
	var out []int
	for _, id := range recipes {
		if sp, ok := table[id]; ok {
			out = append(out, sp)
		}
	}
	return out
}
