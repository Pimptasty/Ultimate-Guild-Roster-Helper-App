package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wowpaths"
	"github.com/fsnotify/fsnotify"
)

func autoService(t *testing.T) (*AppService, []string, chan AutoFetchResult) {
	t.Helper()
	s, folders, _ := fetchService(t)
	cfg, err := s.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.AutoFetch = true
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	done := make(chan AutoFetchResult, 4)
	s.emitter = func(name string, data any) {
		if name == AutoFetchDoneEvent {
			done <- data.(AutoFetchResult)
		}
	}
	s.gameExit = func(context.Context) error { return nil }
	return s, folders, done
}

func TestGameWrite(t *testing.T) {
	for _, c := range []struct {
		ev   fsnotify.Event
		want bool
	}{
		{fsnotify.Event{Name: `C:\sv\Blizzard_Console.lua`, Op: fsnotify.Write}, true},
		{fsnotify.Event{Name: `C:\sv\Other.lua.bak`, Op: fsnotify.Create}, true},
		{fsnotify.Event{Name: `C:\sv\Other.lua`, Op: fsnotify.Rename}, true},
		{fsnotify.Event{Name: `C:\sv\Other.lua`, Op: fsnotify.Chmod}, false},
		{fsnotify.Event{Name: `C:\sv\Other.lua`, Op: fsnotify.Remove}, false},
		{fsnotify.Event{Name: filepath.Join(`C:\sv`, wowpaths.SavedVariablesFile), Op: fsnotify.Write}, false},
		{fsnotify.Event{Name: filepath.Join(`C:\sv`, wowpaths.SavedVariablesFile+".bak"), Op: fsnotify.Create}, false},
		{fsnotify.Event{Name: filepath.Join(`C:\sv`, strings.ToUpper(wowpaths.SavedVariablesFile)+".tmp"), Op: fsnotify.Create}, false},
	} {
		if got := gameWrite(c.ev); got != c.want {
			t.Errorf("gameWrite(%v) = %v, want %v", c.ev, got, c.want)
		}
	}
}

func TestFetchAfterGameExitsWritesAndReports(t *testing.T) {
	s, folders, done := autoService(t)
	s.fetchAfterGameExits(context.Background())
	res := <-done
	if res.Error != "" || len(res.Summary.Writes) != 2 {
		t.Fatalf("result %+v", res)
	}
	if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); err != nil {
		t.Fatal(err)
	}
}

func TestFetchAfterGameExitsReportsAFailedFetch(t *testing.T) {
	s, _, done := autoService(t)
	if err := s.SetClientSecret(""); err != nil {
		t.Fatal(err)
	}
	s.fetchAfterGameExits(context.Background())
	if len(done) != 0 {
		t.Fatalf("reported %+v with the setup unfinished", <-done)
	}
	if err := s.SetClientSecret("secret"); err != nil {
		t.Fatal(err)
	}
	s.gameCheck = func() (string, error) { return "WowClassic.exe", nil }
	s.fetchAfterGameExits(context.Background())
	if res := <-done; !strings.Contains(res.Error, "WowClassic.exe") {
		t.Fatalf("result %+v, want the refusal naming the game", res)
	}
}

func TestFetchAfterGameExitsSkips(t *testing.T) {
	cases := map[string]func(s *AppService){
		"option turned off": func(s *AppService) {
			cfg, _ := s.GetConfig()
			cfg.AutoFetch = false
			_ = s.SaveConfig(cfg)
		},
		"a fetch is already running": func(s *AppService) {
			s.fetching.cancel = func() {}
		},
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			s, folders, done := autoService(t)
			set(s)
			s.fetchAfterGameExits(context.Background())
			if len(done) != 0 {
				t.Fatalf("fetched: %+v", <-done)
			}
			if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); !os.IsNotExist(err) {
				t.Fatal("a file was written")
			}
		})
	}
}

func TestFetchAfterGameExitsReportsAFailedWait(t *testing.T) {
	s, folders, done := autoService(t)
	s.gameExit = func(context.Context) error { return errors.New("Access is denied.") }
	s.fetchAfterGameExits(context.Background())
	if res := <-done; !strings.Contains(res.Error, "Access is denied.") || !strings.Contains(res.Error, "Fetch now") {
		t.Fatalf("result %+v, want the wait failure and the way round it", res)
	}
	if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); !os.IsNotExist(err) {
		t.Fatal("a file was written")
	}
}

func TestReloadWaitsForTheGameToExit(t *testing.T) {
	s, folders, done := autoService(t)
	var running atomic.Bool
	running.Store(true)
	s.gameCheck = func() (string, error) {
		if running.Load() {
			return "Wow.exe", nil
		}
		return "", nil
	}
	waiting := make(chan struct{})
	exit := make(chan struct{})
	s.gameExit = func(context.Context) error {
		close(waiting)
		<-exit
		running.Store(false)
		return nil
	}
	finished := make(chan struct{})
	go func() {
		s.onFolderEvent(context.Background(), fsnotify.Event{Name: filepath.Join(folders[0], "Details.lua"), Op: fsnotify.Write})
		close(finished)
	}()
	<-waiting
	if len(done) != 0 {
		t.Fatalf("fetched while the game was still running: %+v", <-done)
	}
	if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); !os.IsNotExist(err) {
		t.Fatal("a file was written while the game was still running")
	}
	close(exit)
	<-finished
	if res := <-done; res.Error != "" || len(res.Summary.Writes) != 2 {
		t.Fatalf("result %+v", res)
	}
}

func TestSaveConfigWakesTheWatch(t *testing.T) {
	s, _, _ := autoService(t)
	cfg, _ := s.GetConfig()
	for range 3 {
		if err := s.SaveConfig(cfg); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.configChanged.get()); n != 1 {
		t.Fatalf("%d wakes waiting, want 1", n)
	}
}

func TestWatchGameFetchesWhenTheGameSaves(t *testing.T) {
	s, folders, done := autoService(t)
	running := playing(s)
	<-s.configChanged.get() // the setup's own save
	watching := make(chan struct{}, 1)
	s.watching = func() { watching <- struct{}{} }
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { s.watchGame(ctx); close(stopped) }()
	<-watching
	if err := os.WriteFile(filepath.Join(folders[1], "Blizzard_Console.lua"), []byte("x = 1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := <-done; res.Error != "" || len(res.Summary.Writes) != 2 {
		t.Fatalf("result %+v", res)
	}
	if running.Load() {
		t.Fatal("the fetch ran without waiting for the game to exit")
	}
	cancel()
	<-stopped
}

func playing(s *AppService) *atomic.Bool {
	var running atomic.Bool
	running.Store(true)
	s.gameCheck = func() (string, error) {
		if running.Load() {
			return "Wow.exe", nil
		}
		return "", nil
	}
	s.gameExit = func(context.Context) error {
		running.Store(false)
		return nil
	}
	return &running
}

func TestOneLogoutIsOneFetch(t *testing.T) {
	s, folders, done := autoService(t)
	playing(s)
	write := func(name string) fsnotify.Event {
		return fsnotify.Event{Name: filepath.Join(folders[0], name), Op: fsnotify.Write}
	}
	s.onFolderEvent(context.Background(), write("Blizzard_Console.lua"))
	if res := <-done; res.Error != "" {
		t.Fatalf("result %+v", res)
	}
	for _, name := range []string{"Details.lua", "Questie.lua", "Questie.lua.bak", "WeakAuras.lua"} {
		s.onFolderEvent(context.Background(), write(name))
	}
	if len(done) != 0 {
		t.Fatalf("writes after the game closed fetched again: %+v", <-done)
	}
}

func TestWriteWithGameClosedDoesNotFetch(t *testing.T) {
	s, folders, done := autoService(t)
	exited := false
	s.gameExit = func(context.Context) error { exited = true; return nil }
	s.onFolderEvent(context.Background(), fsnotify.Event{Name: filepath.Join(folders[0], "Other.lua"), Op: fsnotify.Write})
	if len(done) != 0 || exited {
		t.Fatalf("fetched (exit waited: %v) for a write with the game closed", exited)
	}
}

func TestFetchNowRefusesGameStartedDuringFetch(t *testing.T) {
	s, folders, _ := fetchService(t)
	looks := 0
	s.gameCheck = func() (string, error) {
		looks++
		if looks == 1 {
			return "", nil
		}
		return "Wow.exe", nil
	}
	_, err := s.FetchNow()
	if err == nil || !strings.Contains(err.Error(), "started during the fetch") {
		t.Fatalf("got %v, want the second look to refuse", err)
	}
	if _, err := os.Stat(filepath.Join(folders[0], wowpaths.SavedVariablesFile)); !os.IsNotExist(err) {
		t.Fatal("a file was written after the game started")
	}
}
