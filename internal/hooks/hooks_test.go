package hooks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// recorder records the commands it gets, and exits with the status that
// exitCodes holds for the program, 0 for any other.
type recorder struct {
	exitCodes map[string]int
	startErr  error
	got       [][]string
}

func (r *recorder) Attach(_ context.Context, inv process.Invocation, _ process.Stdio) (int, error) {
	r.got = append(r.got, inv.Argv)
	if r.startErr != nil {
		return -1, r.startErr
	}

	return r.exitCodes[inv.Argv[0]], nil
}

var release = hooks.Values{
	Version:  "1.5.0",
	Tag:      "v1.5.0",
	Date:     new(engine.Date("2026-11-26")),
	Bump:     engine.BumpMinor,
	Previous: &engine.Release{Version: "1.4.2", Tag: "v1.4.2"},
}

var firstRelease = hooks.Values{
	Version: "0.1.0",
	Tag:     "v0.1.0",
	Bump:    engine.BumpMinor,
}

func entries(commands ...[]string) []hooks.Entry {
	parsed := make([]hooks.Entry, len(commands))
	for i, command := range commands {
		parsed[i] = hooks.Entry{Command: command}
	}

	return parsed
}

func newRunner(t *testing.T, beforeWrite, afterWrite []hooks.Entry, attacher hooks.Attacher) hooks.Runner {
	t.Helper()

	set, err := hooks.New(beforeWrite, afterWrite)
	require.NoError(t, err)

	return hooks.Runner{Set: set, Root: "/project", Attacher: attacher}
}

func TestRunRendersEveryValue(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{}
	command := []string{
		"echo", "{{version}}", "{{tag}}", "{{date}}", "{{bump}}",
		"{{previousVersion}}", "{{previousTag}}", "{{root}}",
	}
	hooked := newRunner(t, nil, entries(command), runner)

	// Act
	err := hooked.Run(t.Context(), hooks.AfterWrite, release)

	// Assert
	require.NoError(t, err)
	want := [][]string{{"echo", "1.5.0", "v1.5.0", "2026-11-26", "minor", "1.4.2", "v1.4.2", "/project"}}
	assert.Equal(t, want, runner.got)
}

func TestRunRunsOnlyTheCommandsOfTheHookInOrder(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{}
	var announced [][]string
	hooked := newRunner(t,
		entries([]string{"just", "ci"}),
		entries([]string{"npm", "install"}, []string{"./update-docs", "{{version}}"}),
		runner)
	hooked.Announce = func(hook hooks.Hook, argv []string) {
		announced = append(announced, append([]string{string(hook)}, argv...))
	}

	// Act
	err := hooked.Run(t.Context(), hooks.AfterWrite, release)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"npm", "install"}, {"./update-docs", "1.5.0"}}, runner.got)
	want := [][]string{{"afterWrite", "npm", "install"}, {"afterWrite", "./update-docs", "1.5.0"}}
	assert.Equal(t, want, announced)
}

func TestRunWithoutCommands(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{}
	hooked := hooks.Runner{Root: "/project", Attacher: runner}

	// Act
	err := hooked.Run(t.Context(), hooks.BeforeWrite, release)

	// Assert
	require.NoError(t, err)
	assert.Empty(t, runner.got)
}

func TestRunStopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{exitCodes: map[string]int{"npm": 1}}
	hooked := newRunner(t, nil, entries(
		[]string{"npm", "install"},
		[]string{"./update-docs", "{{version}}"},
		[]string{"git", "add", "docs"},
	), runner)

	// Act
	err := hooked.Run(t.Context(), hooks.AfterWrite, release)

	// Assert
	want := &hooks.CommandError{
		Hook:     hooks.AfterWrite,
		Argv:     []string{"npm", "install"},
		ExitCode: 1,
		Pending:  [][]string{{"./update-docs", "1.5.0"}, {"git", "add", "docs"}},
	}
	assert.Equal(t, want, err)
	assert.EqualError(t, err, "hook afterWrite: exit status 1: npm install")
	assert.Equal(t, [][]string{{"npm", "install"}}, runner.got)
}

func TestRunReportsACommandThatDoesntStart(t *testing.T) {
	t.Parallel()

	// Arrange
	startErr := &process.StartError{
		Argv: []string{"missing"},
		Err:  errors.New("executable file not found in $PATH"),
	}
	runner := &recorder{startErr: startErr}
	hooked := newRunner(t, entries([]string{"missing"}), nil, runner)

	// Act
	err := hooked.Run(t.Context(), hooks.BeforeWrite, release)

	// Assert
	target, ok := errors.AsType[*hooks.CommandError](err)
	require.True(t, ok, "want a CommandError, got %#v", err)
	assert.Equal(t, -1, target.ExitCode)
	require.ErrorIs(t, err, startErr)
	assert.EqualError(t, err, "hook beforeWrite: start missing: executable file not found in $PATH")
}

func TestRunRendersEveryCommandBeforeTheFirstRuns(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{}
	hooked := newRunner(t, nil, entries(
		[]string{"npm", "install"},
		[]string{"./changes-since", "{{previousTag}}"},
	), runner)

	// Act
	err := hooked.Run(t.Context(), hooks.AfterWrite, firstRelease)

	// Assert
	target, ok := errors.AsType[*template.UnsetValueError](err)
	require.True(t, ok, "want an UnsetValueError, got %#v", err)
	assert.Equal(t, template.Name("previousTag"), target.Name)
	assert.EqualError(t, err, "render hooks.afterWrite[1].command: value previousTag is not set")
	assert.Empty(t, runner.got, "nothing runs when a command doesn't render")
}

func TestVerifyRendersBothHooksAndRunsNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		before  []hooks.Entry
		after   []hooks.Entry
		values  hooks.Values
		wantErr string
	}{
		{
			name:   "every value set",
			before: entries([]string{"just", "ci"}),
			after:  entries([]string{"./notes", "{{previousTag}}", "{{date}}"}),
			values: release,
		},
		{
			name:    "no date in beforeWrite",
			before:  entries([]string{"./check", "{{date}}"}),
			values:  firstRelease,
			wantErr: "render hooks.beforeWrite[0].command: value date is not set",
		},
		{
			name:    "no previous release in afterWrite",
			after:   entries([]string{"./notes", "{{previousTag}}"}),
			values:  firstRelease,
			wantErr: "render hooks.afterWrite[0].command: value previousTag is not set",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			runner := &recorder{}
			hooked := newRunner(t, tt.before, tt.after, runner)

			// Act
			err := hooked.Verify(tt.values)

			// Assert
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tt.wantErr)
			}

			assert.Empty(t, runner.got)
		})
	}
}

func TestNewRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		before  []hooks.Entry
		after   []hooks.Entry
		wantErr string
	}{
		{
			name:    "an empty command",
			before:  entries([]string{}),
			wantErr: "hooks.beforeWrite[0].command: want a program and its arguments",
		},
		{
			name:  "an unknown value",
			after: entries([]string{"npm", "install"}, []string{"./publish", "{{commit}}"}),
			wantErr: "hooks.afterWrite[1].command: unknown value commit, " +
				"want one of version, tag, date, bump, previousVersion, previousTag, root",
		},
		{
			name:    "a broken template",
			after:   entries([]string{"./publish", "{{tag"}),
			wantErr: `hooks.afterWrite[0].command: parse template "{{tag" at offset 0: missing }}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			_, err := hooks.New(tt.before, tt.after)

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}
