package main

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wowpaths"
	"github.com/fsnotify/fsnotify"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Automatic fetch after WoW closes (Discord feature request, 2026-12-06). The
// game reads the file only when it starts and rewrites it on logout, so the
// time it is closed is the only safe time to write.
//
// Nothing here polls. The game writing its SavedVariables on logout, while it
// is still running, is the sign it was played; Windows then signals the game's own process handle when
// it exits; the fetch runs at once. The request asked for a minute's wait and
// a second look; FetchNow's own look just before it writes covers a game
// started in that time, and a minute is a guess the operator's no-timers rule
// does not allow.

// The events the Dashboard listens on for a fetch it did not start.
const (
	AutoFetchStartEvent = "auto-fetch-start"
	AutoFetchDoneEvent  = "auto-fetch-done"
)

// AutoFetchResult is how an automatic fetch ended: its summary, or why it
// failed.
type AutoFetchResult struct {
	Summary FetchSummary `json:"summary"`
	Error   string       `json:"error"`
}

func init() {
	application.RegisterEvent[AutoFetchResult](AutoFetchDoneEvent)
}

// configSignal is told when the settings are saved, so the watch follows a
// changed option or folder list.
type configSignal struct {
	once sync.Once
	ch   chan struct{}
}

func (c *configSignal) get() chan struct{} {
	c.once.Do(func() { c.ch = make(chan struct{}, 1) })
	return c.ch
}

func (c *configSignal) notify() {
	select {
	case c.get() <- struct{}{}:
	default: // one is already waiting; it will re-read everything
	}
}

// ServiceStartup starts the watch for WoW closing. It runs while the app does.
func (s *AppService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go s.watchGame(ctx)
	return nil
}

// watchGame watches the chosen folders while the option is on, and starts
// again from the settings whenever they are saved.
func (s *AppService) watchGame(ctx context.Context) {
	for {
		if !s.watchOnce(ctx) {
			return
		}
	}
}

// watchOnce runs one watch over the current settings. It returns false when
// the app is closing, true when the settings changed.
func (s *AppService) watchOnce(ctx context.Context) bool {
	changed := s.configChanged.get()
	cfg, err := s.GetConfig()
	if err != nil || !cfg.AutoFetch || len(cfg.Folders) == 0 {
		return waitForChange(ctx, changed)
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return waitForChange(ctx, changed)
	}
	defer w.Close()
	for _, dir := range cfg.Folders {
		_ = w.Add(dir) // a folder that has gone is reported by the fetch itself
	}
	if s.watching != nil {
		s.watching()
	}
	for {
		select {
		case <-ctx.Done():
			return false
		case <-changed:
			return true
		case ev, ok := <-w.Events:
			if !ok {
				return waitForChange(ctx, changed)
			}
			s.onFolderEvent(ctx, ev)
		case _, ok := <-w.Errors:
			if !ok {
				return waitForChange(ctx, changed)
			}
		}
	}
}

func waitForChange(ctx context.Context, changed chan struct{}) bool {
	select {
	case <-ctx.Done():
		return false
	case <-changed:
		return true
	}
}

// onFolderEvent fetches after the game exits when ev is the game saving.
//
// Only a write made while the game is running is the game saving. A logout
// saves one file per addon, and fsnotify hands them over one at a time, so most
// arrive after the game has closed and the fetch has run. Counting those
// started a fetch for each, one after another, even after Stop (Discord bug
// report, 2026-12-07). Clearing the queue after a fetch could not stop it: the
// rest were not queued yet.
func (s *AppService) onFolderEvent(ctx context.Context, ev fsnotify.Event) {
	if !gameWrite(ev) || !s.gameRunning() {
		return
	}
	s.fetchAfterGameExits(ctx)
}

// gameRunning reports whether a WoW client is running now. A failed look
// counts as not running: a missed fetch is better than an unwanted one.
func (s *AppService) gameRunning() bool {
	game, err := s.runningGame()
	return err == nil && game != ""
}

// gameWrite reports whether ev is the game saving a file. The app's own file,
// its backup and its temporary file are left out: the app writes those.
func gameWrite(ev fsnotify.Event) bool {
	if !ev.Has(fsnotify.Write) && !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Rename) {
		return false
	}
	return !strings.HasPrefix(strings.ToLower(filepath.Base(ev.Name)), strings.ToLower(wowpaths.SavedVariablesFile))
}

// fetchAfterGameExits waits for every running WoW client to exit, then fetches
// and tells the Dashboard.
func (s *AppService) fetchAfterGameExits(ctx context.Context) {
	if err := s.waitGameExit(ctx); err != nil {
		return
	}
	cfg, err := s.GetConfig()
	if err != nil || !cfg.AutoFetch {
		return // turned off while the game was open
	}
	if set, err := s.IsSetUp(); err != nil || !set {
		return
	}
	if s.fetchRunning() {
		return // a fetch the user started is already doing it
	}
	s.emit(AutoFetchStartEvent, nil)
	sum, err := s.FetchNow()
	res := AutoFetchResult{Summary: sum}
	if err != nil {
		res.Error = err.Error()
	}
	s.emit(AutoFetchDoneEvent, res)
}

// waitGameExit returns once no WoW client is running.
func (s *AppService) waitGameExit(ctx context.Context) error {
	if s.gameExit != nil {
		return s.gameExit(ctx)
	}
	for ctx.Err() == nil {
		pids, err := wowpaths.RunningGamePIDs()
		if err != nil {
			return err
		}
		if len(pids) == 0 {
			return nil
		}
		for _, pid := range pids {
			if err := wowpaths.WaitExit(pid); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

func (s *AppService) fetchRunning() bool {
	s.fetching.mu.Lock()
	defer s.fetching.mu.Unlock()
	return s.fetching.cancel != nil
}
