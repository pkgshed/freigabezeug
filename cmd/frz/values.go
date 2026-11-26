package main

import (
	"fmt"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

// The types below read the text of options and arguments into the types
// of freigabezeug. kong calls their UnmarshalText methods and reports the
// error with the name of the option.

// bumpValue is a bump override: major, minor, or patch.
type bumpValue struct {
	bump engine.Bump
}

func (v *bumpValue) UnmarshalText(text []byte) error {
	bump, err := engine.ParseBump(string(text))
	if err != nil {
		return err
	}

	v.bump = bump

	return nil
}

// override returns the override that the value names, or no override for
// a value that the command line left out.
func (v *bumpValue) override() engine.Override {
	if v == nil {
		return engine.NoOverride
	}

	return engine.OverrideWith(v.bump)
}

// refValue is a git revision that can't pass for an option of the engine.
type refValue struct {
	ref engine.Ref
}

// invalidRefError reports text that is empty or could pass for an option.
type invalidRefError struct {
	text string
}

func (e *invalidRefError) Error() string {
	return fmt.Sprintf("expected a git revision that doesn't start with -, but got %q", e.text)
}

func (v *refValue) UnmarshalText(text []byte) error {
	ref := string(text)
	if ref == "" || strings.HasPrefix(ref, "-") {
		return &invalidRefError{text: ref}
	}

	v.ref = engine.Ref(ref)

	return nil
}
