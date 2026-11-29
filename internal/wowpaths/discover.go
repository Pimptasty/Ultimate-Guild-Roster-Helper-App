// Package wowpaths finds the account SavedVariables folders the app can write
// the addon's file into:
//
//	<WoW root>\<game folder>\WTF\Account\<ACCOUNT>\SavedVariables
package wowpaths

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// AddonFolder is the addon's folder under Interface\AddOns.
const AddonFolder = "Ultimate Guild Roster Helper"

// SavedVariablesFile is the file the app writes in each chosen folder; WoW
// names it after the addon's folder.
const SavedVariablesFile = AddonFolder + ".lua"

// ForeverGame is WoW Forever's game folder, the only flavour whose API serves
// profession data.
const ForeverGame = "_forever_"

// Game folders are named like _retail_, _classic_era_, _forever_.
var gameFolder = regexp.MustCompile(`^_[a-z0-9_]+_$`)

// Folder is one account SavedVariables folder found under a WoW root.
type Folder struct {
	Path           string `json:"path"`
	Root           string `json:"root"`
	Game           string `json:"game"`
	Account        string `json:"account"`
	AddonInstalled bool   `json:"addon_installed"`
	// Suggested folders are ticked by default: Forever, with the addon there.
	Suggested bool `json:"suggested"`
}

// DefaultRoots are the install folders tried before any the user adds. On
// Linux WoW lives inside a Wine prefix, so the user browses to it.
func DefaultRoots() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	return []string{
		`C:\Program Files (x86)\World of Warcraft`,
		`C:\Program Files\World of Warcraft`,
	}
}

// Discover lists every account SavedVariables folder under the given roots.
// A root that does not exist or cannot be read is skipped: this is a search,
// and a missing default install is normal. The same folder reached through
// two spellings of a root is listed once.
func Discover(roots []string) []Folder {
	seenRoot := map[string]bool{}
	// Never nil: a nil slice reaches the UI as null, not an empty list.
	out := []Folder{}
	for _, root := range roots {
		if root == "" {
			continue
		}
		clean := filepath.Clean(root)
		key := clean
		if runtime.GOOS == "windows" { // Windows paths ignore case; Linux paths do not.
			key = strings.ToLower(clean)
		}
		if seenRoot[key] {
			continue
		}
		seenRoot[key] = true
		out = append(out, discoverRoot(clean)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Game != out[j].Game {
			return out[i].Game < out[j].Game
		}
		if out[i].Account != out[j].Account {
			return out[i].Account < out[j].Account
		}
		return out[i].Root < out[j].Root
	})
	return out
}

func discoverRoot(root string) []Folder {
	games, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []Folder
	for _, g := range games {
		if !g.IsDir() || !gameFolder.MatchString(g.Name()) {
			continue
		}
		gameDir := filepath.Join(root, g.Name())
		installed := isDir(filepath.Join(gameDir, "Interface", "AddOns", AddonFolder))
		accountsDir := filepath.Join(gameDir, "WTF", "Account")
		accounts, err := os.ReadDir(accountsDir)
		if err != nil {
			continue
		}
		for _, a := range accounts {
			// WTF\Account\SavedVariables holds account-wide data for no
			// account in particular; it is not an account.
			if !a.IsDir() || strings.EqualFold(a.Name(), "SavedVariables") {
				continue
			}
			sv := filepath.Join(accountsDir, a.Name(), "SavedVariables")
			// The client creates it on the account's first login; before
			// that there is nothing for the addon to load from.
			if !isDir(sv) {
				continue
			}
			out = append(out, Folder{
				Path:           sv,
				Root:           root,
				Game:           g.Name(),
				Account:        a.Name(),
				AddonInstalled: installed,
				Suggested:      installed && g.Name() == ForeverGame,
			})
		}
	}
	return out
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
