// Package hooks runs commands of a project before and after the engine
// writes a release.
//
// A hook is a list of commands, which run in order without a shell and
// stop at the first that fails. Each argument is a template with the
// values of the release, see [Values]. beforeWrite runs once every check
// of a release passed, right before the engine writes, and must leave the
// working tree as it found it. afterWrite runs after the engine wrote the
// release and frz updated the files of the replacements, and what it
// changes goes into the release commit.
package hooks

import (
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// Hook names a hook, as the configuration spells it.
type Hook string

// The hooks of a release.
const (
	// BeforeWrite runs right before the engine writes the release.
	BeforeWrite Hook = "beforeWrite"
	// AfterWrite runs after the engine wrote the release and frz updated
	// the files of the replacements.
	AfterWrite Hook = "afterWrite"
)

// all lists the hooks in the order in which they run.
var all = []Hook{BeforeWrite, AfterWrite}

// The names of the values that the commands of the hooks see.
const (
	ValueVersion         template.Name = "version"
	ValueTag             template.Name = "tag"
	ValueDate            template.Name = "date"
	ValueBump            template.Name = "bump"
	ValuePreviousVersion template.Name = "previousVersion"
	ValuePreviousTag     template.Name = "previousTag"
	ValueRoot            template.Name = "root"
)

var knownValues = []template.Name{
	ValueVersion, ValueTag, ValueDate, ValueBump, ValuePreviousVersion, ValuePreviousTag, ValueRoot,
}

// Entry is a command of a hook as the configuration spells it.
type Entry struct {
	// Command is the program and its arguments, each a template.
	Command []string
}

// Values describe the release that a hook runs for: the planned release
// for beforeWrite, and the written release for afterWrite.
type Values struct {
	Version engine.Version
	Tag     engine.Tag
	// Date is the release date, or nil when the engine reports none.
	Date *engine.Date
	Bump engine.Bump
	// Previous is nil before the first release.
	Previous *engine.Release
}

// Set is the parsed hooks of a project. The zero value has no hooks.
type Set struct {
	beforeWrite []template.Command
	afterWrite  []template.Command
}

// New parses the hooks of a configuration. Each template may only name
// the values that hooks see.
func New(beforeWrite, afterWrite []Entry) (Set, error) {
	parsedBefore, err := parseHook(BeforeWrite, beforeWrite)
	if err != nil {
		return Set{}, err
	}

	parsedAfter, err := parseHook(AfterWrite, afterWrite)
	if err != nil {
		return Set{}, err
	}

	return Set{beforeWrite: parsedBefore, afterWrite: parsedAfter}, nil
}

func parseHook(hook Hook, entries []Entry) ([]template.Command, error) {
	commands := make([]template.Command, len(entries))
	for index, entry := range entries {
		cmd, err := template.ParseCommand(entry.Command, knownValues)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", setting(hook, index), err)
		}

		commands[index] = cmd
	}

	return commands, nil
}

// setting names the setting of a command, such as
// "hooks.afterWrite[0].command".
func setting(hook Hook, index int) string {
	return fmt.Sprintf("hooks.%s[%d].command", hook, index)
}

// Len returns the number of commands of hook.
func (s Set) Len(hook Hook) int {
	return len(s.commands(hook))
}

func (s Set) commands(hook Hook) []template.Command {
	switch hook {
	case BeforeWrite:
		return s.beforeWrite
	case AfterWrite:
		return s.afterWrite
	default:
		panic(fmt.Sprintf("unknown hook %q", hook))
	}
}

func (v Values) template(root string) template.Values {
	values := template.Values{
		ValueVersion: string(v.Version),
		ValueTag:     string(v.Tag),
		ValueBump:    string(v.Bump),
		ValueRoot:    root,
	}

	if v.Date != nil {
		values[ValueDate] = string(*v.Date)
	}

	if v.Previous != nil {
		values[ValuePreviousVersion] = string(v.Previous.Version)
		values[ValuePreviousTag] = string(v.Previous.Tag)
	}

	return values
}
