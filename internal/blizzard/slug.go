// Package blizzard talks to the Battle.net Web API for WoW Forever.
package blizzard

import (
	"strings"
	"unicode"
)

// Slug turns a guild name into the form the API's guild URLs use: lower case,
// words joined by hyphens, apostrophes dropped. The rule is from community
// reports for Forever (github.com/christofferbraun/wow-forever-tracker), not
// Blizzard docs; Look Up checks the result against the API.
func Slug(name string) string {
	var b strings.Builder
	pendingHyphen := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r == '\'' || r == '’':
			continue
		case unicode.IsSpace(r) || r == '-':
			pendingHyphen = b.Len() > 0
		default:
			if pendingHyphen {
				b.WriteByte('-')
				pendingHyphen = false
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}
