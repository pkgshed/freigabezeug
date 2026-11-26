package engine

import "fmt"

// Bump is the part of a semantic version that a release increments.
type Bump string

// The bumps, from the most significant to the least.
const (
	BumpMajor Bump = "major"
	BumpMinor Bump = "minor"
	BumpPatch Bump = "patch"
)

// Bumps lists every bump, from the most significant to the least.
var Bumps = []Bump{BumpMajor, BumpMinor, BumpPatch}

// InvalidBumpError reports text that names no bump.
type InvalidBumpError struct {
	Text string
}

func (e *InvalidBumpError) Error() string {
	return fmt.Sprintf("invalid bump %q: want major, minor, or patch", e.Text)
}

// ParseBump parses major, minor, or patch.
func ParseBump(text string) (Bump, error) {
	for _, bump := range Bumps {
		if text == string(bump) {
			return bump, nil
		}
	}

	return "", &InvalidBumpError{Text: text}
}

// Override optionally replaces the bump that the engine derives from the
// changes. The zero value, [NoOverride], leaves the bump to the engine.
type Override struct {
	bump Bump
}

// NoOverride leaves the bump to the engine.
var NoOverride = Override{}

// OverrideWith asks the engine for bump instead of the bump it derives. The
// engine refuses a bump below the one that the changes need.
func OverrideWith(bump Bump) Override {
	return Override{bump: bump}
}

// Bump returns the bump of the override, and false for [NoOverride].
func (o Override) Bump() (Bump, bool) {
	return o.bump, o.bump != ""
}

// String returns the bump, or "none" for [NoOverride].
func (o Override) String() string {
	if bump, ok := o.Bump(); ok {
		return string(bump)
	}

	return "none"
}
