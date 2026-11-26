// Package replace keeps version numbers in other files of a project in step
// with each release, such as the version in package.json.
//
// A replacement finds text in a file with a regular expression and puts a
// rendered template in its place. The semantics follow the replacements of
// wandelzeug: ^ and $ match at line breaks, every match gets replaced, the
// rendered text goes in as it is, and a pattern without a match fails, so
// that no file keeps an old version unnoticed.
package replace

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// The names of the values that the templates of the replacements see.
const (
	ValueVersion         template.Name = "version"
	ValueTag             template.Name = "tag"
	ValueBump            template.Name = "bump"
	ValuePreviousVersion template.Name = "previousVersion"
	ValuePreviousTag     template.Name = "previousTag"
	ValueDate            template.Name = "date"
)

var knownValues = []template.Name{ValueVersion, ValueTag, ValueDate, ValueBump, ValuePreviousVersion, ValuePreviousTag}

// Entry is a replacement as the configuration spells it.
type Entry struct {
	Path    string
	Find    string
	Replace string
}

// Values describe the release that the replacements write.
type Values struct {
	Version engine.Version
	Tag     engine.Tag
	// Date is the release date, or nil when the engine reports none.
	Date *engine.Date
	// Bump is nil for a baseline, which the engine didn't release.
	Bump *engine.Bump
	// Previous is nil before the first release.
	Previous *engine.Release
}

// Set is the parsed replacements of a project, in the order of the
// configuration.
type Set struct {
	replacements []replacement
}

type replacement struct {
	// setting names the setting, such as "replacements[0]".
	setting string
	// path is relative to the project root, as the configuration has it.
	path    string
	source  string
	find    *regexp.Regexp
	replace template.Template
}

// The ways in which an entry can be wrong. They reach the caller wrapped
// with the name of the setting, such as "replacements[0].path".
var (
	errPathOutsideRoot = errors.New("want a relative path inside the project root")
	errEmptyPattern    = errors.New("want a non-empty regular expression")
)

// UnknownValueError reports a template that names a value that
// replacements don't see.
type UnknownValueError struct {
	Setting string
	Name    template.Name
}

func (e *UnknownValueError) Error() string {
	known := make([]string, len(knownValues))
	for i, name := range knownValues {
		known[i] = string(name)
	}

	return fmt.Sprintf("%s.replace: unknown value %s, want one of %s", e.Setting, e.Name, strings.Join(known, ", "))
}

// New parses the replacements of a configuration. Paths must stay inside
// the project root.
func New(entries []Entry) (Set, error) {
	replacements := make([]replacement, 0, len(entries))
	for index, entry := range entries {
		parsed, err := parse(fmt.Sprintf("replacements[%d]", index), entry)
		if err != nil {
			return Set{}, err
		}

		replacements = append(replacements, parsed)
	}

	return Set{replacements: replacements}, nil
}

func parse(setting string, entry Entry) (replacement, error) {
	if !filepath.IsLocal(entry.Path) {
		return replacement{}, fmt.Errorf("%s.path: %w, got %q", setting, errPathOutsideRoot, entry.Path)
	}

	find, err := compilePattern(entry.Find)
	if err != nil {
		return replacement{}, fmt.Errorf("%s.find: %w", setting, err)
	}

	replace, err := template.Parse(entry.Replace)
	if err != nil {
		return replacement{}, fmt.Errorf("%s.replace: %w", setting, err)
	}

	for _, name := range replace.Names() {
		if !slices.Contains(knownValues, name) {
			return replacement{}, &UnknownValueError{Setting: setting, Name: name}
		}
	}

	parsed := replacement{
		setting: setting,
		path:    filepath.Clean(entry.Path),
		source:  entry.Find,
		find:    find,
		replace: replace,
	}

	return parsed, nil
}

// compilePattern compiles the pattern of a replacement. ^ and $ match at
// line breaks, as in wandelzeug and changie, so a pattern can anchor to a
// line.
func compilePattern(source string) (*regexp.Regexp, error) {
	if source == "" {
		return nil, errEmptyPattern
	}

	return regexp.Compile("(?m)" + source)
}

// Paths lists the files that the replacements change, each once, in the
// order of the configuration and relative to the project root.
func (s Set) Paths() []string {
	var paths []string
	for _, r := range s.replacements {
		if !slices.Contains(paths, r.path) {
			paths = append(paths, r.path)
		}
	}

	return paths
}

// byPath groups the replacements by file, in the order of Paths.
func (s Set) byPath() [][]replacement {
	paths := s.Paths()
	groups := make([][]replacement, len(paths))
	for _, r := range s.replacements {
		index := slices.Index(paths, r.path)
		groups[index] = append(groups[index], r)
	}

	return groups
}

func (v Values) template() template.Values {
	values := template.Values{
		ValueVersion: string(v.Version),
		ValueTag:     string(v.Tag),
	}

	if v.Date != nil {
		values[ValueDate] = string(*v.Date)
	}

	if v.Bump != nil {
		values[ValueBump] = string(*v.Bump)
	}

	if v.Previous != nil {
		values[ValuePreviousVersion] = string(v.Previous.Version)
		values[ValuePreviousTag] = string(v.Previous.Tag)
	}

	return values
}
