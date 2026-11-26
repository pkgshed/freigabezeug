// Package taghelper runs the commands that tag a release.
//
// A tag helper has a create command, which tags the release commit, an
// optional check command, which runs before anything changes, and extra
// environment variables for both. The commands are argv lists that run
// without a shell. Each argument and each variable value is a template
// with the values of the release, see [Values] and [Tagging].
package taghelper

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/template"
)

// Step names a command of the tag helper.
type Step string

// The commands of a tag helper.
const (
	StepCheck  Step = "check"
	StepCreate Step = "create"
)

// The names of the template values.
const (
	ValueVersion         template.Name = "version"
	ValueTag             template.Name = "tag"
	ValueDate            template.Name = "date"
	ValueBump            template.Name = "bump"
	ValuePreviousVersion template.Name = "previousVersion"
	ValuePreviousTag     template.Name = "previousTag"
	ValueRoot            template.Name = "root"
	ValueMessage         template.Name = "message"
	ValueMessageFile     template.Name = "messageFile"
	ValueCommit          template.Name = "commit"
)

// releaseNames are the values that every command and variable sees.
var releaseNames = []template.Name{
	ValueVersion, ValueTag, ValueDate, ValueBump, ValuePreviousVersion, ValuePreviousTag, ValueRoot,
}

// taggingNames are the values that only create sees, because they exist
// only once the release commit exists and its notes render.
var taggingNames = []template.Name{ValueMessage, ValueMessageFile, ValueCommit}

// PresetName names a ready-made tag helper.
type PresetName string

// The ready-made tag helpers.
const (
	// PresetGit creates an annotated git tag. It is the default.
	PresetGit PresetName = "git"
	// PresetSemverkzeug tags through semverkzeug, which also checks that the
	// version follows from the existing tags.
	PresetSemverkzeug PresetName = "semverkzeug"
)

// Preset is a ready-made tag helper, which "frz setup" can write into the
// configuration.
type Preset struct {
	Name PresetName
	// Check is the check command, or nil without one.
	Check  []string
	Create []string
}

// GitPreset creates an annotated tag, which git signs when the git setting
// tag.gpgSign is on. frz uses it without a tagHelper setting.
func GitPreset() Preset {
	return Preset{
		Name:   PresetGit,
		Create: []string{"git", "tag", "--annotate", "--cleanup=whitespace", "--file", "{{messageFile}}", "{{tag}}", "{{commit}}"},
	}
}

// SemverkzeugPreset tags through semverkzeug 0.8.0 or later. Its check
// confirms beforehand that the version follows from the existing tags.
func SemverkzeugPreset() Preset {
	return Preset{
		Name:   PresetSemverkzeug,
		Check:  []string{"semverkzeug", "-C", "{{root}}", "bump", "{{bump}}", "--expect", "{{version}}", "--dry-run"},
		Create: []string{"semverkzeug", "-C", "{{root}}", "bump", "{{bump}}", "--expect", "{{version}}", "--message-file", "{{messageFile}}"},
	}
}

// Helper is a parsed tag helper configuration.
type Helper struct {
	create command
	check  *command
	env    []variable
}

// command is an argv list of templates.
type command struct {
	argv []template.Template
}

// variable is an extra environment variable with a template value.
type variable struct {
	name  string
	value template.Template
}

// MissingCreateError reports a tag helper without a create command.
type MissingCreateError struct{}

func (*MissingCreateError) Error() string {
	return "tag helper: create is required"
}

// EmptyCommandError reports a command without a program.
type EmptyCommandError struct {
	Where string
}

func (e *EmptyCommandError) Error() string {
	return fmt.Sprintf("tag helper %s: want a program and its arguments", e.Where)
}

// UnknownValueError reports a template that names a value that its command
// or variable doesn't see.
type UnknownValueError struct {
	// Where names the command or the variable, such as "check" or "env FOO".
	Where string
	Name  template.Name
	// Known lists the values that Where sees.
	Known []template.Name
}

func (e *UnknownValueError) Error() string {
	known := make([]string, len(e.Known))
	for i, name := range e.Known {
		known[i] = string(name)
	}

	return fmt.Sprintf("tag helper %s: unknown value %s, want one of %s", e.Where, e.Name, strings.Join(known, ", "))
}

// Default returns the default tag helper, which creates an annotated git tag
// and respects the git setting tag.gpgSign.
func Default() Helper {
	helper, err := New(GitPreset().Create, nil, nil)
	if err != nil {
		panic(fmt.Sprintf("parse the default tag helper: %v", err))
	}

	return helper
}

// New parses a tag helper configuration. check may be nil. Each template
// may only name the values that its command or variable sees.
func New(create, check []string, env map[string]string) (Helper, error) {
	if len(create) == 0 {
		return Helper{}, &MissingCreateError{}
	}

	createNames := slices.Concat(releaseNames, taggingNames)
	parsedCreate, err := parseCommand(string(StepCreate), create, createNames)
	if err != nil {
		return Helper{}, err
	}

	helper := Helper{create: parsedCreate}

	if check != nil {
		parsedCheck, checkErr := parseCommand(string(StepCheck), check, releaseNames)
		if checkErr != nil {
			return Helper{}, checkErr
		}

		helper.check = &parsedCheck
	}

	helper.env, err = parseEnv(env)
	if err != nil {
		return Helper{}, err
	}

	return helper, nil
}

func parseCommand(where string, argv []string, known []template.Name) (command, error) {
	if len(argv) == 0 {
		return command{}, &EmptyCommandError{Where: where}
	}

	parsed := make([]template.Template, len(argv))
	for i, arg := range argv {
		tmpl, err := parseTemplate(where, arg, known)
		if err != nil {
			return command{}, err
		}

		parsed[i] = tmpl
	}

	return command{argv: parsed}, nil
}

// parseEnv parses the variables in the order of their names, so that
// nothing depends on the order of a map.
func parseEnv(env map[string]string) ([]variable, error) {
	names := make([]string, 0, len(env))
	for name := range env {
		names = append(names, name)
	}

	slices.Sort(names)

	variables := make([]variable, 0, len(names))
	for _, name := range names {
		value, err := parseTemplate("env "+name, env[name], releaseNames)
		if err != nil {
			return nil, err
		}

		variables = append(variables, variable{name: name, value: value})
	}

	return variables, nil
}

func parseTemplate(where, text string, known []template.Name) (template.Template, error) {
	tmpl, err := template.Parse(text)
	if err != nil {
		return template.Template{}, fmt.Errorf("tag helper %s: %w", where, err)
	}

	for _, name := range tmpl.Names() {
		if !slices.Contains(known, name) {
			return template.Template{}, &UnknownValueError{Where: where, Name: name, Known: known}
		}
	}

	return tmpl, nil
}

// HasCheck reports whether the tag helper has a check command.
func (h Helper) HasCheck() bool {
	return h.check != nil
}
