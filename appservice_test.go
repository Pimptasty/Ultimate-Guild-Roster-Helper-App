package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/blizzard"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/config"
	"github.com/zalando/go-keyring"
)

func newTestService(t *testing.T) *AppService {
	t.Helper()
	keyring.MockInit() // in-memory store: tests never touch the real one
	// A fake Blizzard: client "id" / secret "secret", one guild "nameless"
	// with two members.
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if id, secret, ok := r.BasicAuth(); !ok || id != "id" || secret != "secret" {
			http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
			return
		}
		// Without this the oauth2 package reads the reply as a form, finds no
		// token, and retries with the credentials in the body instead.
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer","expires_in":86399}`))
	})
	mux.HandleFunc("/data/wow/guild/nameless/roster", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"members":[{"character":{"name":"A","surname":"B","slug":"a-b","level":60},"rank":0},{"character":{"name":"C","surname":"D","slug":"c-d","level":5},"rank":1}]}`))
	})
	// A B has a profile and professions; C D is below level 10, so the fetch
	// skips them without a call (and the server has no profile for them).
	mux.HandleFunc("/profile/wow/character/a-b", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"A","surname":"B","level":60,"character_class":{"id":8,"name":"Mage"},"race":{"id":7,"name":"Gnome"},"average_item_level":60,"last_login_timestamp":1795100000000}`))
	})
	mux.HandleFunc("/profile/wow/character/a-b/professions", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"primaries":[{"profession":{"id":197,"name":"Tailoring"},"tiers":[{"skill_points":300,"max_skill_points":300,"known_recipes":[{"id":2359,"name":"Bolt of Linen Cloth"},{"id":9999,"name":"Not in the table"},{"id":6578,"name":"Simple Kilt"}]}]}]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &AppService{
		configPath:   filepath.Join(t.TempDir(), "config.json"),
		secrets:      osKeyring{},
		rememberedID: keyringItem(keyringClientIDUser),
		newClient: func(ctx context.Context, region, id, secret string) (*blizzard.Client, error) {
			return blizzard.NewClientAt(ctx, region, id, secret, srv.URL+"/token", srv.URL)
		},
	}
}

func TestTestConnection(t *testing.T) {
	s := newTestService(t)
	if err := s.TestConnection("id"); err == nil || !strings.Contains(err.Error(), "Secret") {
		t.Fatalf("with no secret saved: got %v, want a 'save the Client Secret' error", err)
	}
	if err := s.SetClientSecret("wrong"); err != nil {
		t.Fatal(err)
	}
	if err := s.TestConnection("id"); err == nil {
		t.Fatal("a wrong secret passed")
	}
	if err := s.SetClientSecret("secret"); err != nil {
		t.Fatal(err)
	}
	if err := s.TestConnection(" id "); err != nil {
		t.Fatalf("good credentials (client ID with spaces pasted round it) failed: %v", err)
	}
}

func TestLookUpGuild(t *testing.T) {
	s := newTestService(t)
	if err := s.SetClientSecret("secret"); err != nil {
		t.Fatal(err)
	}
	got, err := s.LookUpGuild("id", "us", "Nameless")
	if err != nil {
		t.Fatal(err)
	}
	if got != (GuildLookup{Slug: "nameless", Members: 2}) {
		t.Fatalf("got %+v", got)
	}
	_, err = s.LookUpGuild("id", "us", "No Such Guild")
	if err == nil || !strings.Contains(err.Error(), `"No Such Guild"`) || !strings.Contains(err.Error(), "US") {
		t.Fatalf("unknown guild: got %v", err)
	}
}

func TestFirstRunIsNotSetUp(t *testing.T) {
	s := newTestService(t)
	ok, err := s.IsSetUp()
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a fresh install must open the wizard")
	}
}

func TestSetUpNeedsConfigAndSecret(t *testing.T) {
	s := newTestService(t)
	c := config.Config{
		ClientID: "  id-from-page \n",
		Guilds:   []config.Guild{{Name: "G", Slug: "g", Region: "us"}},
		Folders:  []string{"f"},
		Backup:   true,
	}
	if err := s.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.IsSetUp(); ok {
		t.Fatal("set up without a secret")
	}
	if err := s.SetClientSecret(" secret "); err != nil {
		t.Fatal(err)
	}
	ok, err := s.IsSetUp()
	if err != nil || !ok {
		t.Fatalf("IsSetUp = %v, %v; want true", ok, err)
	}
	got, err := s.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got.ClientID != "id-from-page" {
		t.Fatalf("client ID not trimmed: %q", got.ClientID)
	}
	stored, _ := osKeyring{}.Get()
	if stored != "secret" {
		t.Fatalf("secret not trimmed: %q", stored)
	}
}

func TestEmptySecretRemovesIt(t *testing.T) {
	s := newTestService(t)
	if err := s.SetClientSecret("x"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetClientSecret("   "); err != nil {
		t.Fatal(err)
	}
	has, err := s.HasClientSecret()
	if err != nil || has {
		t.Fatalf("HasClientSecret = %v, %v; want false", has, err)
	}
	// Removing a secret that is not there is not an error.
	if err := s.SetClientSecret(""); err != nil {
		t.Fatal(err)
	}
}

// A remembered Client ID lives in the credential store, so it survives the
// settings file being deleted (an MSIX uninstall deletes it), and fills in a
// settings file that has none.
func TestRememberedClientID(t *testing.T) {
	s := newTestService(t)
	if id, err := s.RememberedClientID(); err != nil || id != "" {
		t.Fatalf("fresh install: RememberedClientID = %q, %v; want empty", id, err)
	}
	if err := s.SetRememberedClientID("  id-from-page \n"); err != nil {
		t.Fatal(err)
	}
	if id, _ := s.RememberedClientID(); id != "id-from-page" {
		t.Fatalf("remembered %q, want it trimmed", id)
	}
	// No settings file at all, as after an uninstall: the ID comes back.
	got, err := s.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got.ClientID != "id-from-page" {
		t.Fatalf("GetConfig ClientID = %q, want the remembered one", got.ClientID)
	}
	// A Client ID in the settings file wins over the remembered one.
	if err := s.SaveConfig(config.Config{ClientID: "from-settings"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetConfig(); got.ClientID != "from-settings" {
		t.Fatalf("GetConfig ClientID = %q, want the settings file's", got.ClientID)
	}
	// Unticking forgets it; the secret is a separate entry and is untouched.
	if err := s.SetClientSecret("secret"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRememberedClientID(""); err != nil {
		t.Fatal(err)
	}
	if id, _ := s.RememberedClientID(); id != "" {
		t.Fatalf("after forgetting: %q", id)
	}
	if has, _ := s.HasClientSecret(); !has {
		t.Fatal("forgetting the Client ID removed the secret")
	}
	// Forgetting twice is not an error.
	if err := s.SetRememberedClientID(""); err != nil {
		t.Fatal(err)
	}
}
