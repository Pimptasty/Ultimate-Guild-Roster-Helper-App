package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/blizzard"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/config"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wago"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wowpaths"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppService is what the UI calls. Each exported method becomes a TypeScript
// binding under frontend/bindings.
type AppService struct {
	configPath string
	secrets    secretStore
	// rememberedID is the Client ID kept in the credential store when the
	// user ticks "Remember Client ID on this PC".
	rememberedID secretStore
	// newClient makes the Blizzard client; tests swap in a fake server.
	newClient func(ctx context.Context, region, clientID, secret string) (*blizzard.Client, error)
	// recipeSpells gives recipe id -> spell id and the game build it came
	// from (internal/wago). nil writes no spells; tests swap in a fake.
	recipeSpells func(ctx context.Context) (map[int]int, string, error)
	fetching     fetchState
	// configChanged wakes the watch for WoW closing when settings are saved.
	configChanged configSignal

	// Test seams, nil in the app: an event sink, a WoW-running check, a clock,
	// a wait for WoW to exit, and a call once the folders are being watched.
	emitter   func(name string, data any)
	gameCheck func() (string, error)
	clock     func() time.Time
	gameExit  func(ctx context.Context) error
	watching  func()
	// Test seams for the update check, nil in the app: whether this is the
	// Store package, and the Store's count of updates.
	packaged     func() bool
	storeUpdates func() (int, error)
}

// NewAppService uses the settings file in the user's config folder and the
// OS credential store.
func NewAppService() (*AppService, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return nil, err
	}
	src, err := wago.New()
	if err != nil {
		return nil, err
	}
	return &AppService{
		configPath: path, secrets: osKeyring{}, rememberedID: keyringItem(keyringClientIDUser),
		newClient: blizzard.NewClient, recipeSpells: src.RecipeSpells,
	}, nil
}

// client makes a Blizzard client for region from clientID and the stored secret.
func (s *AppService) client(ctx context.Context, region, clientID string) (*blizzard.Client, error) {
	secret, err := s.secrets.Get()
	if err != nil {
		return nil, err
	}
	if secret == "" {
		return nil, errors.New("save the Client Secret first")
	}
	return s.newClient(ctx, region, strings.TrimSpace(clientID), secret)
}

// TestConnection checks that Blizzard accepts clientID with the stored secret.
// The token service is the same for every region, so "us" is asked.
func (s *AppService) TestConnection(clientID string) error {
	ctx := context.Background()
	c, err := s.client(ctx, "us", clientID)
	if err != nil {
		return err
	}
	return c.CheckToken(ctx)
}

// GuildLookup is what Look Up reports for a guild.
type GuildLookup struct {
	Slug    string `json:"slug"`
	Members int    `json:"members"`
}

// LookUpGuild checks that a Forever guild exists in region and counts its
// members.
func (s *AppService) LookUpGuild(clientID, region, name string) (GuildLookup, error) {
	ctx := context.Background()
	c, err := s.client(ctx, region, clientID)
	if err != nil {
		return GuildLookup{}, err
	}
	slug := blizzard.Slug(name)
	members, err := c.GuildRoster(ctx, slug)
	if errors.Is(err, blizzard.ErrNotFound) {
		return GuildLookup{}, fmt.Errorf("no WoW Forever guild named %q in %s", name, strings.ToUpper(region))
	}
	if err != nil {
		return GuildLookup{}, err
	}
	return GuildLookup{Slug: slug, Members: len(members)}, nil
}

// GetConfig returns the saved settings, or the defaults on first run. A
// settings file with no Client ID takes the remembered one, if there is one.
func (s *AppService) GetConfig() (config.Config, error) {
	c, err := config.Load(s.configPath)
	if err != nil || c.ClientID != "" {
		return c, err
	}
	c.ClientID, err = s.RememberedClientID()
	return c, err
}

// RememberedClientID is the Client ID kept in the credential store, or "".
func (s *AppService) RememberedClientID() (string, error) {
	return s.rememberedID.Get()
}

// SetRememberedClientID keeps the Client ID in the credential store, so it
// survives the settings file being deleted. An empty ID forgets it.
func (s *AppService) SetRememberedClientID(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return s.rememberedID.Delete()
	}
	return s.rememberedID.Set(id)
}

// SaveConfig saves the settings. The client ID is trimmed because it is
// pasted from a web page.
func (s *AppService) SaveConfig(c config.Config) error {
	c.ClientID = strings.TrimSpace(c.ClientID)
	if err := c.CheckLevels(); err != nil {
		return err
	}
	if err := config.Save(s.configPath, c); err != nil {
		return err
	}
	s.configChanged.notify()
	return nil
}

// SetClientSecret stores the Blizzard client secret in the credential store.
// An empty secret removes it.
func (s *AppService) SetClientSecret(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return s.secrets.Delete()
	}
	return s.secrets.Set(secret)
}

// HasClientSecret reports whether a secret is stored. The secret itself is
// never handed to the UI.
func (s *AppService) HasClientSecret() (bool, error) {
	secret, err := s.secrets.Get()
	return secret != "", err
}

// IsSetUp reports whether the wizard has been completed: settings with a
// client, a guild and a folder, and a stored secret.
func (s *AppService) IsSetUp() (bool, error) {
	c, err := s.GetConfig()
	if err != nil {
		return false, err
	}
	has, err := s.HasClientSecret()
	if err != nil {
		return false, err
	}
	return c.Complete() && has, nil
}

// GuildSlug is the API slug for a guild name.
func (s *AppService) GuildSlug(name string) string {
	return blizzard.Slug(name)
}

// DiscoverFolders lists the account SavedVariables folders under the default
// WoW install folders and the roots the user added.
func (s *AppService) DiscoverFolders(extraRoots []string) []wowpaths.Folder {
	return wowpaths.Discover(append(wowpaths.DefaultRoots(), extraRoots...))
}

// PickFolder shows the OS folder picker and returns the chosen folder, or ""
// when the user cancels.
func (s *AppService) PickFolder(title string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("the application is not running")
	}
	return app.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(false).
		SetTitle(title).
		PromptForSingleSelection()
}
