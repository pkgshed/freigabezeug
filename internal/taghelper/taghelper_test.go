package taghelper_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// recorder records the commands it gets and exits with a fixed status.
type recorder struct {
	exitCode int
	got      []process.Invocation
}

func (r *recorder) Attach(_ context.Context, inv process.Invocation, _ process.Stdio) (int, error) {
	r.got = append(r.got, inv)

	return r.exitCode, nil
}

func newTagger(helper taghelper.Helper, runner *recorder) taghelper.Tagger {
	return taghelper.Tagger{Helper: helper, Root: "/project", Runner: runner}
}

var release = taghelper.Values{
	Version:  "1.5.0",
	Tag:      "v1.5.0",
	Date:     new(engine.Date("2026-11-26")),
	Bump:     new(engine.BumpMinor),
	Previous: &engine.Release{Version: "1.4.2", Tag: "v1.4.2"},
}

var tagging = taghelper.Tagging{
	Message:     "release v1.5.0\n",
	MessageFile: "/project/.git/FRZ_TAG_MESSAGE",
	Commit:      "0123abcd",
}

func TestDefaultCreate(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{}
	tagger := newTagger(taghelper.Default(), runner)

	// Act
	err := tagger.Create(t.Context(), release, tagging)

	// Assert
	require.NoError(t, err)
	want := []process.Invocation{{
		Dir: "/project",
		Argv: []string{
			"git", "tag", "--annotate", "--cleanup=whitespace",
			"--file", "/project/.git/FRZ_TAG_MESSAGE", "v1.5.0", "0123abcd",
		},
		Env: []string{},
	}}
	assert.Equal(t, want, runner.got)
	assert.False(t, taghelper.Default().HasCheck())
}

func TestCreateRendersEveryValue(t *testing.T) {
	t.Parallel()

	// Arrange
	helper, err := taghelper.New(
		[]string{
			"tagit", "{{version}}", "{{tag}}", "{{date}}", "{{bump}}",
			"{{previousVersion}}", "{{previousTag}}", "{{root}}",
			"{{message}}", "{{messageFile}}", "{{commit}}", "--name={{ tag }}",
		},
		nil,
		map[string]string{"ZED": "{{tag}}", "ALPHA": "fixed"},
	)
	require.NoError(t, err)

	runner := &recorder{}
	tagger := newTagger(helper, runner)

	// Act
	err = tagger.Create(t.Context(), release, tagging)

	// Assert
	require.NoError(t, err)
	want := []process.Invocation{{
		Dir: "/project",
		Argv: []string{
			"tagit", "1.5.0", "v1.5.0", "2026-11-26", "minor", "1.4.2", "v1.4.2", "/project",
			"release v1.5.0\n", "/project/.git/FRZ_TAG_MESSAGE", "0123abcd", "--name=v1.5.0",
		},
		Env: []string{"ALPHA=fixed", "ZED=v1.5.0"},
	}}
	assert.Equal(t, want, runner.got)
}

func TestCheck(t *testing.T) {
	t.Parallel()

	// Arrange
	helper, err := taghelper.New(
		[]string{"semverkzeug", "bump", "{{bump}}"},
		[]string{"semverkzeug", "-C", "{{root}}", "bump", "{{bump}}", "--expect", "{{version}}", "--dry-run"},
		nil,
	)
	require.NoError(t, err)

	runner := &recorder{}
	tagger := newTagger(helper, runner)

	// Act
	err = tagger.Check(t.Context(), release)

	// Assert
	require.NoError(t, err)
	want := []process.Invocation{{
		Dir:  "/project",
		Argv: []string{"semverkzeug", "-C", "/project", "bump", "minor", "--expect", "1.5.0", "--dry-run"},
		Env:  []string{},
	}}
	assert.Equal(t, want, runner.got)
}

func TestCheckWithoutCommand(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{}
	tagger := newTagger(taghelper.Default(), runner)

	// Act
	err := tagger.Check(t.Context(), release)

	// Assert
	require.NoError(t, err)
	assert.Empty(t, runner.got)
}

func TestFailedCommand(t *testing.T) {
	t.Parallel()

	// Arrange
	runner := &recorder{exitCode: 128}
	tagger := newTagger(taghelper.Default(), runner)

	// Act
	err := tagger.Create(t.Context(), release, tagging)

	// Assert
	want := &taghelper.HelperError{
		Step: taghelper.StepCreate,
		Argv: []string{
			"git", "tag", "--annotate", "--cleanup=whitespace",
			"--file", "/project/.git/FRZ_TAG_MESSAGE", "v1.5.0", "0123abcd",
		},
		ExitCode: 128,
	}
	assert.Equal(t, want, err)
	assert.EqualError(t, err, "tag helper create: exit status 128: "+
		"git tag --annotate --cleanup=whitespace --file /project/.git/FRZ_TAG_MESSAGE v1.5.0 0123abcd")
}

func TestUnsetValueOfBaseline(t *testing.T) {
	t.Parallel()

	// Arrange
	helper, err := taghelper.New([]string{"semverkzeug", "bump", "{{bump}}"}, nil, nil)
	require.NoError(t, err)

	runner := &recorder{}
	tagger := newTagger(helper, runner)
	baseline := taghelper.Values{Version: "1.0.0", Tag: "v1.0.0"}

	// Act
	err = tagger.Create(t.Context(), baseline, tagging)

	// Assert
	target, ok := errors.AsType[*template.UnsetValueError](err)
	require.True(t, ok, "want an UnsetValueError, got %#v", err)
	assert.Equal(t, template.Name("bump"), target.Name)
	assert.EqualError(t, err, "render tag helper create: value bump is not set")
	assert.Empty(t, runner.got, "nothing runs with an unset value")
}

func TestNewRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		create  []string
		check   []string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "no create",
			wantErr: "tag helper: create is required",
		},
		{
			name:    "an empty check",
			create:  []string{"git", "tag"},
			check:   []string{},
			wantErr: "tag helper check: want a program and its arguments",
		},
		{
			name:   "commit in check",
			create: []string{"git", "tag"},
			check:  []string{"verify", "{{commit}}"},
			wantErr: "tag helper check: unknown value commit, " +
				"want one of version, tag, date, bump, previousVersion, previousTag, root",
		},
		{
			name:   "message in env",
			create: []string{"git", "tag"},
			env:    map[string]string{"MSG": "{{message}}"},
			wantErr: "tag helper env MSG: unknown value message, " +
				"want one of version, tag, date, bump, previousVersion, previousTag, root",
		},
		{
			name:   "an unknown value in create",
			create: []string{"git", "tag", "{{day}}"},
			wantErr: "tag helper create: unknown value day, want one of " +
				"version, tag, date, bump, previousVersion, previousTag, root, " +
				"message, messageFile, commit",
		},
		{
			name:    "a broken template",
			create:  []string{"git", "tag", "{{tag"},
			wantErr: `tag helper create: parse template "{{tag" at offset 0: missing }}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			_, err := taghelper.New(tt.create, tt.check, tt.env)

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestUnknownValueNamesTheKnownValues(t *testing.T) {
	t.Parallel()

	// Act
	_, err := taghelper.New([]string{"git", "tag"}, []string{"verify", "{{commit}}"}, nil)

	// Assert
	target, ok := errors.AsType[*template.UnknownValueError](err)
	require.True(t, ok, "want an UnknownValueError, got %#v", err)
	want := &template.UnknownValueError{
		Name:  "commit",
		Known: []template.Name{"version", "tag", "date", "bump", "previousVersion", "previousTag", "root"},
	}
	assert.Equal(t, want, target)
}
