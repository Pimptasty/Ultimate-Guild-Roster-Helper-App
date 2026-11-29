package savedvars

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// MaxAge is how long a character's data may be kept: Blizzard's Developer API
// Terms (section 2.18) cap stored API data at 30 days.
const MaxAge = 30 * 24 * time.Hour

// WriteResult says what one write did.
type WriteResult struct {
	Path    string `json:"path"`
	Written int    `json:"written"` // characters in the file now
	Updated int    `json:"updated"` // of those, fetched this run
	Dropped int    `json:"dropped"` // older than MaxAge, removed
	Backup  string `json:"backup"`  // the backup made, or ""
}

// WriteOptions are the settings a write takes from the user's configuration.
type WriteOptions struct {
	Region string
	Debug  bool
	Backup bool
}

// WriteFile merges fetched characters into the file at path and writes it.
//
// Characters already in the file and not fetched this time are kept, unless
// their data is older than MaxAge. If the existing file cannot be read,
// nothing is written: the saved data is never replaced by a partial set. The
// new content goes to a temporary file first and is renamed over the old one,
// so a crash never leaves half a file.
func WriteFile(path string, fetched map[string]Character, opt WriteOptions, now time.Time) (WriteResult, error) {
	res := WriteResult{Path: path}
	existing := DB{Characters: map[string]Character{}}
	old, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		old = nil
	case err != nil:
		return res, fmt.Errorf("reading %s: %w", path, err)
	default:
		if existing, err = Decode(old); err != nil {
			return res, fmt.Errorf("%s could not be read, so it was left as it is: %w", path, err)
		}
	}

	merged := map[string]Character{}
	cutoff := now.Add(-MaxAge).Unix()
	for k, c := range existing.Characters {
		if c.UpdatedAt < cutoff {
			res.Dropped++
			continue
		}
		merged[k] = c
	}
	for k, c := range fetched {
		merged[k] = c
		res.Updated++
	}
	res.Written = len(merged)

	if old != nil && opt.Backup {
		res.Backup = path + ".bak"
		if err := os.WriteFile(res.Backup, old, 0o644); err != nil {
			return res, fmt.Errorf("backing up %s: %w", path, err)
		}
	}

	content := Encode(DB{
		Metadata:   Metadata{ExportedAt: now.Unix(), Region: opt.Region},
		Debug:      opt.Debug,
		Characters: merged,
	})
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0o644); err != nil {
		return res, fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return res, fmt.Errorf("replacing %s: %w", path, err)
	}
	return res, nil
}
