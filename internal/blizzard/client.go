package blizzard

// Built on golang.org/x/oauth2/clientcredentials and net/http rather than a
// Blizzard API library: github.com/FuzzyStatic/blizzard/v3 (v3.1.2, the
// maintained one) has a fixed set of namespaces with no Forever one, and its
// character and guild calls all take a realm, which Forever does not have.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2/clientcredentials"
)

// TokenURL is Blizzard's OAuth token endpoint for every region but China.
const TokenURL = "https://oauth.battle.net/token"

// Regions the app supports, by their API host prefix.
var Regions = map[string]bool{"us": true, "eu": true, "kr": true, "tw": true}

// ErrNotFound is a 404: on Forever, a character below level 10 or not seen
// since logging out, or a guild slug that matches no guild.
var ErrNotFound = errors.New("not found")

// Client calls the Battle.net Web API for one region with a client-credentials
// token, which it fetches and refreshes on its own.
type Client struct {
	region  string
	baseURL string
	creds   clientcredentials.Config
	http    *http.Client
}

// NewClient makes a client for region ("us", "eu", "kr" or "tw").
func NewClient(ctx context.Context, region, clientID, clientSecret string) (*Client, error) {
	return NewClientAt(ctx, region, clientID, clientSecret, TokenURL, "https://"+region+".api.blizzard.com")
}

// NewClientAt is NewClient against other token and API addresses; tests point
// it at a local fake server.
func NewClientAt(ctx context.Context, region, clientID, clientSecret, tokenURL, baseURL string) (*Client, error) {
	return newClient(ctx, region, clientID, clientSecret, tokenURL, baseURL)
}

func newClient(ctx context.Context, region, clientID, clientSecret, tokenURL, baseURL string) (*Client, error) {
	if !Regions[region] {
		return nil, fmt.Errorf("unknown region %q", region)
	}
	if clientID == "" || clientSecret == "" {
		return nil, errors.New("the Blizzard client ID and secret are both needed")
	}
	cfg := clientcredentials.Config{ClientID: clientID, ClientSecret: clientSecret, TokenURL: tokenURL}
	return &Client{region: region, baseURL: strings.TrimRight(baseURL, "/"), creds: cfg, http: cfg.Client(ctx)}, nil
}

// CheckToken asks Blizzard for a token, which proves the client ID and secret
// are accepted. It is what the UI's Test button runs.
func (c *Client) CheckToken(ctx context.Context) error {
	if _, err := c.creds.Token(ctx); err != nil {
		return fmt.Errorf("the client ID and secret were not accepted: %w", err)
	}
	return nil
}

// ProfileNamespace is the Forever profile namespace for the client's region
// (community-reported; not in Blizzard's docs).
func (c *Client) ProfileNamespace() string {
	return "profile-forever-" + c.region
}

// StaticNamespace is the Forever game data namespace for the client's region.
// The API's own links name a build-pinned one (static-1.60.1_70399-forever-us);
// the unpinned name answered the live probe on 2026-11-24.
func (c *Client) StaticNamespace() string {
	return "static-forever-" + c.region
}

// GetRaw fetches path in namespace and returns the response body unparsed.
func (c *Client) GetRaw(ctx context.Context, path, namespace string) ([]byte, error) {
	q := url.Values{"namespace": {namespace}, "locale": {"en_US"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w", path, ErrNotFound)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: HTTP %d: %s", path, resp.StatusCode, truncate(string(body), 200))
	}
	return body, nil
}

// Get fetches path in namespace and decodes the JSON body into out.
func (c *Client) Get(ctx context.Context, path, namespace string, out any) error {
	body, err := c.GetRaw(ctx, path, namespace)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

// GuildRosterPath is the Forever guild roster path (no realm segment).
func GuildRosterPath(guildSlug string) string {
	return "/data/wow/guild/" + url.PathEscape(guildSlug) + "/roster"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
