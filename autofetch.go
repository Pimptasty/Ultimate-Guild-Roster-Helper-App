package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wowpaths"
	"github.com/fsnotify/fsnotify"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	AutoFetchStartEvent = "auto-fetch-start"
	AutoFetchDoneEvent  = "auto-fetch-done"
)

type AutoFetchResult struct {
	Summary FetchSummary `json:"summary"`
	Error   string       `json:"error"`
}

func init() {
	application.RegisterEvent[AutoFetchResult](AutoFetchDoneEvent)
}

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
	default:
	}
}

func (s *AppService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go s.watchGame(ctx)
	return nil
}

func (s *AppService) watchGame(ctx context.Context) {
	for {
		if !s.watchOnce(ctx) {
			return
		}
	}
}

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
		_ = w.Add(dir)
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

func (s *AppService) onFolderEvent(ctx context.Context, ev fsnotify.Event) {
	if !gameWrite(ev) || !s.gameRunning() {
		return
	}
	s.fetchAfterGameExits(ctx)
}

func (s *AppService) gameRunning() bool {
	game, err := s.runningGame()
	return err == nil && game != ""
}

func gameWrite(ev fsnotify.Event) bool {
	if !ev.Has(fsnotify.Write) && !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Rename) {
		return false
	}
	return !strings.HasPrefix(strings.ToLower(filepath.Base(ev.Name)), strings.ToLower(wowpaths.SavedVariablesFile))
}

func (s *AppService) fetchAfterGameExits(ctx context.Context) {
	if err := s.waitGameExit(ctx); err != nil {
		if ctx.Err() == nil {
			s.emit(AutoFetchDoneEvent, AutoFetchResult{Error: fmt.Sprintf("Automatic fetch could not wait for WoW to close: %v. Use Fetch now.", err)})
		}
		return
	}
	cfg, err := s.GetConfig()
	if err != nil || !cfg.AutoFetch {
		return
	}
	if set, err := s.IsSetUp(); err != nil || !set {
		return
	}
	if s.fetchRunning() {
		return
	}
	s.emit(AutoFetchStartEvent, nil)
	sum, err := s.FetchNow()
	res := AutoFetchResult{Summary: sum}
	if err != nil {
		res.Error = err.Error()
	}
	s.emit(AutoFetchDoneEvent, res)
}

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
