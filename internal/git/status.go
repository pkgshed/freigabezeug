package git

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// StatusEntry is a changed or untracked path, as "git status --porcelain"
// reports it.
type StatusEntry struct {
	// Code holds the two status letters, such as " M" or "??".
	Code string
	// Path is relative to the root of the working tree.
	Path string
}

// Untracked reports whether git doesn't track the path yet.
func (e StatusEntry) Untracked() bool {
	return e.Code == "??"
}

// String renders the entry as "git status --short" does.
func (e StatusEntry) String() string {
	return e.Code + " " + e.Path
}

var errMalformedStatus = errors.New("want entries of two status letters, a space, and a path")

// parseStatus parses the output of "git status --porcelain=v1 -z". A rename
// or a copy has a second field with the original path, which is skipped.
func parseStatus(out string) ([]StatusEntry, error) {
	var entries []StatusEntry

	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		if field == "" {
			continue
		}

		if len(field) < 4 || field[2] != ' ' {
			return nil, fmt.Errorf("parse status entry %q: %w", field, errMalformedStatus)
		}

		entry := StatusEntry{Code: field[:2], Path: field[3:]}
		entries = append(entries, entry)

		if hasOriginalPath(entry.Code) {
			i++
		}
	}

	slices.SortFunc(entries, compareEntries)

	return entries, nil
}

func hasOriginalPath(code string) bool {
	return strings.ContainsAny(code, "RC")
}

// compareEntries orders by path, then by code, which is a total order.
func compareEntries(a, b StatusEntry) int {
	return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Code, b.Code))
}
