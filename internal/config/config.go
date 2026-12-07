// Package config holds the app's settings file. The Blizzard client secret is
// not in it: that lives in the OS credential store (see secrets.go in main).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Guild is one guild the user asked the app to fetch.
type Guild struct {
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Region string `json:"region"`
}

// Config is everything the user sets up in the wizard and Settings tab.
type Config struct {
	ClientID string   `json:"client_id"`
	Guilds   []Guild  `json:"guilds"`
	Folders  []string `json:"folders"`
	WoWRoots []string `json:"wow_roots"`
	Backup   bool     `json:"backup"`
	Debug    bool     `json:"debug"`
	// LevelLimit fetches only members from MinLevel to MaxLevel, both typed in
	// by the user. Off by default, and no default levels: every member is
	// fetched unless the user sets a range.
	LevelLimit bool `json:"level_limit"`
	MinLevel   int  `json:"min_level"`
	MaxLevel   int  `json:"max_level"`
	// AutoFetch fetches by itself a minute after WoW closes, while the app is
	// open (Discord feature request, 2026-12-06). Off by default: it calls
	// Blizzard and writes the file with nobody pressing anything.
	AutoFetch bool `json:"auto_fetch"`
}

// CheckLevels reports a level range that cannot be used. With the limit off
// the levels are not read, so any values pass.
func (c Config) CheckLevels() error {
	if !c.LevelLimit {
		return nil
	}
	if c.MinLevel < 1 || c.MaxLevel < 1 {
		return errors.New("enter both levels of the range, or untick \"Only fetch members in a level range\"")
	}
	if c.MinLevel > c.MaxLevel {
		return fmt.Errorf("the level range %d to %d is backwards: the first level must not be above the second", c.MinLevel, c.MaxLevel)
	}
	return nil
}

// Default is the configuration before the user has set anything.
func Default() Config {
	return Config{Guilds: []Guild{}, Folders: []string{}, WoWRoots: []string{}, Backup: true}
}

// Complete reports whether the settings file has everything a fetch needs. The
// client secret is checked separately, because it is not stored here.
func (c Config) Complete() bool {
	return c.ClientID != "" && len(c.Guilds) > 0 && len(c.Folders) > 0
}

// DefaultPath is the settings file under the user's config folder.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding the user config folder: %w", err)
	}
	return filepath.Join(dir, "UGRHelperApp", "config.json"), nil
}

// Load reads the settings file. A missing file is not an error: it gives the
// defaults, which is the first-run state.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", path, err)
	}
	c := Default()
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", path, err)
	}
	// A file that held "null" for a list would hand the UI a null.
	if c.Guilds == nil {
		c.Guilds = []Guild{}
	}
	if c.Folders == nil {
		c.Folders = []string{}
	}
	if c.WoWRoots == nil {
		c.WoWRoots = []string{}
	}
	return c, nil
}

// Save writes the settings file through a temporary file and a rename, so a
// crash mid-write never leaves a truncated settings file.
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding settings: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	return nil
}
