package server

import (
	"regexp"
	"strings"
)

const (
	usernameMinLen = 3
	usernameMaxLen = 30
)

// usernameRe allows ASCII letters, digits and underscores anywhere, plus
// single '.' or '-' between them (no leading/trailing or doubled . or -).
// \w is ASCII-only in Go's RE2, so no Unicode lookalikes get through.
var usernameRe = regexp.MustCompile(`^\w(?:\w|[.-]\w)*$`)

// reservedUsernames can't be registered or switched to. "themealdb" is the
// import bot account (see ingest/mealdb.go), "you" is how the UI labels the
// current user in member lists.
var reservedUsernames = map[string]bool{
	"admin": true, "administrator": true, "root": true, "system": true,
	"support": true, "moderator": true, "public": true, "garnish": true,
	"themealdb": true, "me": true, "you": true, "null": true, "undefined": true,
}

// usernameSeparators strips . - _ before the reserved-name check, so variants
// like "the-mealdb", "admin_" or "_admin_" are reserved too.
var usernameSeparators = strings.NewReplacer(".", "", "-", "", "_", "")

// validateUsername trims a requested username and checks it against the
// allowed format. It returns the trimmed username, or a non-empty message
// suitable for a 400 response. Applied only on registration and rename, so
// existing accounts with older names keep working until they change them.
func validateUsername(raw string) (string, string) {
	u := strings.TrimSpace(raw)
	switch {
	case len(u) < usernameMinLen || len(u) > usernameMaxLen:
		return "", "username must be 3–30 characters"
	case !usernameRe.MatchString(u):
		return "", "username may only contain letters, numbers and underscores, with single . or - between them"
	case reservedUsernames[usernameSeparators.Replace(strings.ToLower(u))]:
		return "", "that username is reserved"
	}
	return u, ""
}
