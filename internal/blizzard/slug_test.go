package blizzard

import "testing"

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"The Old Guard":         "the-old-guard",
		"  Knights  of   Ni  ":  "knights-of-ni",
		"Mak'gora":              "makgora",
		"Mak’gora":              "makgora",
		"Already-Hyphenated":    "already-hyphenated",
		"Space - Around Hyphen": "space-around-hyphen",
		"Ünïcödé Guild":         "ünïcödé-guild",
		"":                      "",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}
