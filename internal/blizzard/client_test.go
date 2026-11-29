package blizzard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeBlizzard serves a token endpoint and one API handler.
func fakeBlizzard(t *testing.T, api http.HandlerFunc) (*Client, *int) {
	t.Helper()
	tokens := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		if !ok || id != "id" || secret != "secret" {
			http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
			return
		}
		tokens++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer","expires_in":86399}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no token", http.StatusUnauthorized)
			return
		}
		api(w, r)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := newClient(context.Background(), "us", "id", "secret", srv.URL+"/token", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c, &tokens
}

func TestGetSendsTokenNamespaceAndLocale(t *testing.T) {
	var gotPath, gotNS, gotLocale string
	c, tokens := fakeBlizzard(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotNS, gotLocale = r.URL.Path, r.URL.Query().Get("namespace"), r.URL.Query().Get("locale")
		_, _ = w.Write([]byte(`{"name":"x"}`))
	})
	var out struct{ Name string }
	if err := c.Get(context.Background(), GuildRosterPath("the-old-guard"), c.ProfileNamespace(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Name != "x" {
		t.Fatalf("decoded %+v", out)
	}
	if gotPath != "/data/wow/guild/the-old-guard/roster" || gotNS != "profile-forever-us" || gotLocale != "en_US" {
		t.Fatalf("path %q namespace %q locale %q", gotPath, gotNS, gotLocale)
	}
	// A second call reuses the token.
	if err := c.Get(context.Background(), "/x", "n", &out); err != nil {
		t.Fatal(err)
	}
	if *tokens != 1 {
		t.Fatalf("fetched %d tokens, want 1", *tokens)
	}
}

func TestGetNotFound(t *testing.T) {
	c, _ := fakeBlizzard(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	_, err := c.GetRaw(context.Background(), ProfessionsPath(CharacterSlug("Low", "Level")), c.ProfileNamespace())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestGetOtherErrorCarriesStatus(t *testing.T) {
	c, _ := fakeBlizzard(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, strings.Repeat("x", 500), http.StatusForbidden)
	})
	_, err := c.GetRaw(context.Background(), "/p", "n")
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") || errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	if len(err.Error()) > 300 {
		t.Fatalf("error body not truncated: %d chars", len(err.Error()))
	}
}

func TestBadCredentialsFail(t *testing.T) {
	c, _ := fakeBlizzard(t, func(w http.ResponseWriter, r *http.Request) {})
	c2, err := newClient(context.Background(), "us", "id", "wrong", strings.TrimSuffix(c.baseURL, "/")+"/token", c.baseURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c2.GetRaw(context.Background(), "/p", "n"); err == nil {
		t.Fatal("a wrong secret must fail")
	}
	if err := c2.CheckToken(context.Background()); err == nil {
		t.Fatal("CheckToken accepted a wrong secret")
	}
}

func TestCheckTokenAcceptsGoodCredentials(t *testing.T) {
	c, tokens := fakeBlizzard(t, func(w http.ResponseWriter, r *http.Request) {})
	if err := c.CheckToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	if *tokens != 1 {
		t.Fatalf("fetched %d tokens, want 1", *tokens)
	}
}

func TestNewClientValidates(t *testing.T) {
	if _, err := NewClient(context.Background(), "xx", "id", "s"); err == nil {
		t.Error("unknown region accepted")
	}
	if _, err := NewClient(context.Background(), "us", "", "s"); err == nil {
		t.Error("missing client ID accepted")
	}
	if _, err := NewClient(context.Background(), "us", "id", ""); err == nil {
		t.Error("missing secret accepted")
	}
}

func TestCharacterPaths(t *testing.T) {
	slug := CharacterSlug("Psyence", "Spiritbound")
	if slug != "psyence-spiritbound" {
		t.Errorf("CharacterSlug = %q", slug)
	}
	if got := CharacterPath(slug); got != "/profile/wow/character/psyence-spiritbound" {
		t.Errorf("CharacterPath = %q", got)
	}
	if got := ProfessionsPath(slug); got != "/profile/wow/character/psyence-spiritbound/professions" {
		t.Errorf("ProfessionsPath = %q", got)
	}
}
