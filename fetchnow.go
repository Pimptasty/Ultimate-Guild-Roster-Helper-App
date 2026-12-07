package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"sync"
	"time"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/fetch"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/savedvars"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wago"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wowpaths"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// ProgressEvent is the event the Dashboard listens on while a fetch runs.
const ProgressEvent = "fetch-progress"

func init() {
	// Registered so the binding generator gives the UI a typed event.
	application.RegisterEvent[fetch.Progress](ProgressEvent)
}

// GuildSummary is one guild's part of a fetch.
type GuildSummary struct {
	Name    string       `json:"name"`
	Members int          `json:"members"`
	Fetched int          `json:"fetched"`
	Skipped []fetch.Skip `json:"skipped"`
	// OutOfRange are members outside the user's level range, not asked for.
	OutOfRange []fetch.Skip    `json:"outOfRange"`
	Failed     []fetch.Failure `json:"failed"`
	Error      string          `json:"error"` // the roster itself could not be read
}

// FetchSummary is what Fetch now reports when it ends.
type FetchSummary struct {
	Guilds  []GuildSummary          `json:"guilds"`
	Writes  []savedvars.WriteResult `json:"writes"`
	Errors  []string                `json:"errors"` // folders that could not be written
	Stopped bool                    `json:"stopped"`
	// SpellsBuild is the game build the recipes' spell ids came from;
	// SpellsError is why none were written (wago.tools unreachable with
	// nothing cached). Both empty when there were no recipes to look up.
	SpellsBuild string `json:"spellsBuild"`
	SpellsError string `json:"spellsError"`
}

// fetchState is the running fetch, so StopFetch can end it.
type fetchState struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

// FetchNow fetches every configured guild and writes the addon's file into
// every chosen folder. It refuses to start while WoW is running, because the
// game would overwrite the file when it logs out.
func (s *AppService) FetchNow() (FetchSummary, error) {
	var sum FetchSummary
	if game, err := s.runningGame(); err != nil {
		return sum, fmt.Errorf("checking whether WoW is running: %w", err)
	} else if game != "" {
		return sum, fmt.Errorf("WoW is running (%s). Exit the game completely, then fetch again: it rewrites the file when you log out", game)
	}
	cfg, err := s.GetConfig()
	if err != nil {
		return sum, err
	}
	if !cfg.Complete() {
		return sum, errors.New("finish the setup first: a client, a guild and a folder are needed")
	}
	if err := cfg.CheckLevels(); err != nil {
		return sum, err
	}
	var levels fetch.Levels
	if cfg.LevelLimit {
		levels = fetch.Levels{Min: cfg.MinLevel, Max: cfg.MaxLevel}
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.fetching.mu.Lock()
	if s.fetching.cancel != nil {
		s.fetching.mu.Unlock()
		cancel()
		return sum, errors.New("a fetch is already running")
	}
	s.fetching.cancel = cancel
	s.fetching.mu.Unlock()
	defer func() {
		s.fetching.mu.Lock()
		s.fetching.cancel = nil
		s.fetching.mu.Unlock()
		cancel()
	}()

	now := s.now()
	characters := map[string]savedvars.Character{}
	for _, g := range cfg.Guilds {
		gs := GuildSummary{Name: g.Name}
		c, err := s.client(ctx, g.Region, cfg.ClientID)
		if err != nil {
			return sum, err
		}
		res, err := fetch.Guild(ctx, c, g.Name, g.Slug, levels, now, func(p fetch.Progress) { s.emit(ProgressEvent, p) })
		if errors.Is(err, context.Canceled) {
			// Stopped: nothing is written, so a half-fetched guild never
			// replaces good data.
			sum.Stopped = true
			sum.Guilds = append(sum.Guilds, gs)
			return sum, nil
		}
		if err != nil {
			gs.Error = err.Error()
		}
		gs.Members, gs.Fetched, gs.Skipped, gs.OutOfRange, gs.Failed = res.Members, len(res.Characters), res.Skipped, res.OutOfRange, res.Failed
		maps.Copy(characters, res.Characters)
		sum.Guilds = append(sum.Guilds, gs)
	}

	// Each known recipe's spell id, from the game's own data (Ultimate
	// Profession Master's request, inbox thread 99b717fa). A failure here
	// costs only the spells: the rest of the fetch is still written.
	if s.recipeSpells != nil && hasRecipes(characters) {
		table, build, err := s.recipeSpells(ctx)
		switch {
		case errors.Is(err, context.Canceled):
			sum.Stopped = true
			return sum, nil
		case err != nil:
			sum.SpellsError = err.Error()
		default:
			sum.SpellsBuild = build
			for k, c := range characters {
				for i := range c.Professions {
					c.Professions[i].Spells = wago.Spells(c.Professions[i].Recipes, table)
				}
				characters[k] = c
			}
		}
	}

	// A game started while the fetch ran would load the file, or overwrite it
	// on logout; look again before writing (the Helper addon's ask, inbox
	// thread 04f1a7b4).
	if game, err := s.runningGame(); err != nil {
		return sum, fmt.Errorf("checking whether WoW is running: %w", err)
	} else if game != "" {
		return sum, fmt.Errorf("WoW was started during the fetch (%s), so nothing was written. Exit the game completely, then fetch again", game)
	}

	// The file has one region; it is the first guild's (a mixed-region setup
	// is still written, with every character in it).
	opt := savedvars.WriteOptions{Region: cfg.Guilds[0].Region, Debug: cfg.Debug, Backup: cfg.Backup}
	for _, dir := range cfg.Folders {
		res, err := savedvars.WriteFile(filepath.Join(dir, wowpaths.SavedVariablesFile), characters, opt, now)
		if err != nil {
			sum.Errors = append(sum.Errors, err.Error())
			continue
		}
		sum.Writes = append(sum.Writes, res)
	}
	return sum, nil
}

// hasRecipes reports whether any fetched profession lists a recipe.
func hasRecipes(characters map[string]savedvars.Character) bool {
	for _, c := range characters {
		for _, p := range c.Professions {
			if len(p.Recipes) > 0 {
				return true
			}
		}
	}
	return false
}

// StopFetch ends a running fetch. Nothing is written for a stopped fetch.
func (s *AppService) StopFetch() {
	s.fetching.mu.Lock()
	defer s.fetching.mu.Unlock()
	if s.fetching.cancel != nil {
		s.fetching.cancel()
	}
}

func (s *AppService) emit(name string, data any) {
	if s.emitter != nil {
		s.emitter(name, data)
		return
	}
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

func (s *AppService) runningGame() (string, error) {
	if s.gameCheck != nil {
		return s.gameCheck()
	}
	return wowpaths.RunningGame()
}

func (s *AppService) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}
