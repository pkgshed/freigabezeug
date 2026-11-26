package replace_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gotest.tools/v3/golden"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/replace"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// project copies the fixture files into a new project root.
func project(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	for _, name := range []string{"package.json", "Cargo.toml", "README.md"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, name), data, 0o640))
	}

	return root
}

var release = replace.Values{
	Version:  "1.5.0",
	Tag:      "v1.5.0",
	Bump:     new(engine.BumpMinor),
	Previous: &engine.Release{Version: "1.4.2", Tag: "v1.4.2"},
}

func newSet(t *testing.T, entries ...replace.Entry) replace.Set {
	t.Helper()

	set, err := replace.New(entries)
	require.NoError(t, err)

	return set
}

func TestPlanAppliesEveryReplacement(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	set := newSet(t,
		replace.Entry{Path: "package.json", Find: `^  "version": "[^"]*",$`, Replace: `  "version": "{{version}}",`},
		replace.Entry{Path: "README.md", Find: `version \d+\.\d+\.\d+`, Replace: "version {{version}}"},
		replace.Entry{Path: "./README.md", Find: `@v\d+\.\d+\.\d+`, Replace: "@{{tag}}"},
	)

	// Act
	updates, err := set.Plan(root, release)
	require.NoError(t, err)
	written, writeErr := replace.Write(root, updates)

	// Assert
	require.NoError(t, writeErr)
	assert.Equal(t, []string{"package.json", "README.md"}, written)
	assert.Equal(t, []string{"package.json", "README.md"}, set.Paths(), "a path counts once, in the order of the configuration")
	for _, name := range []string{"package.json", "README.md"} {
		content, err := os.ReadFile(filepath.Join(root, name))
		require.NoError(t, err)
		golden.Assert(t, string(content), name+".golden")
	}
}

func TestPlanInsertsTheRenderedTextAsItIs(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	set := newSet(t, replace.Entry{Path: "package.json", Find: `"version": "[^"]*"`, Replace: `"version": "$1 {{version}}"`})

	// Act
	updates, err := set.Plan(root, release)
	require.NoError(t, err)
	_, err = replace.Write(root, updates)

	// Assert
	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(root, "package.json"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `"version": "$1 1.5.0"`)
}

func TestPlanFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entry   replace.Entry
		values  replace.Values
		wantErr string
	}{
		{
			name:    "a pattern without a match",
			entry:   replace.Entry{Path: "package.json", Find: `"release": ".*"`, Replace: "x"},
			values:  release,
			wantErr: `replacements[0].find: no match for /"release": ".*"/ in package.json`,
		},
		{
			name:    "a missing file",
			entry:   replace.Entry{Path: "go.mod", Find: "x", Replace: "x"},
			values:  release,
			wantErr: "replacements[0].path: no file go.mod in the project root",
		},
		{
			name:    "an unset value",
			entry:   replace.Entry{Path: "package.json", Find: `"version"`, Replace: "{{previousTag}}"},
			values:  replace.Values{Version: "0.1.0", Tag: "v0.1.0", Bump: new(engine.BumpMinor)},
			wantErr: "replacements[0].replace: value previousTag is not set",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			root := project(t)
			set := newSet(t, tt.entry)

			// Act
			_, err := set.Plan(root, tt.values)

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestNoMatchIsTyped(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	set := newSet(t, replace.Entry{Path: "Cargo.toml", Find: `^edition`, Replace: "x"})

	// Act
	planErr := func() error { _, err := set.Plan(root, release); return err }()
	verifyErr := set.Verify(root)

	// Assert
	want := &replace.NoMatchError{Setting: "replacements[0]", Path: "Cargo.toml", Pattern: "^edition"}
	assert.Equal(t, want, planErr)
	assert.Equal(t, want, verifyErr)
}

func TestVerifyPassesWithMatches(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	set := newSet(t, replace.Entry{Path: "Cargo.toml", Find: `^version = "[^"]*"$`, Replace: `version = "{{version}}"`})

	// Act
	err := set.Verify(root)

	// Assert
	require.NoError(t, err)
}

func TestWriteRefusesAFileThatChangedSinceThePlan(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	set := newSet(t,
		replace.Entry{Path: "Cargo.toml", Find: `^version = "[^"]*"$`, Replace: `version = "{{version}}"`},
		replace.Entry{Path: "package.json", Find: `^  "version": "[^"]*",$`, Replace: `  "version": "{{version}}",`},
	)
	updates, err := set.Plan(root, release)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o640))

	// Act
	written, err := replace.Write(root, updates)

	// Assert
	assert.Equal(t, &replace.ChangedByEngineError{Path: "package.json"}, err)
	assert.Empty(t, written)
	cargo, readErr := os.ReadFile(filepath.Join(root, "Cargo.toml"))
	require.NoError(t, readErr)
	assert.Contains(t, string(cargo), `version = "1.4.2"`, "no file changes when one changed since the plan")
}

func TestWriteKeepsTheModeAndSkipsUnchangedFiles(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	require.NoError(t, os.Chmod(filepath.Join(root, "package.json"), 0o600))
	set := newSet(t,
		replace.Entry{Path: "package.json", Find: `^  "version": "[^"]*",$`, Replace: `  "version": "{{version}}",`},
		replace.Entry{Path: "README.md", Find: `^# example$`, Replace: "# example"},
	)
	updates, err := set.Plan(root, release)
	require.NoError(t, err)

	// Act
	written, err := replace.Write(root, updates)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"package.json"}, written)
	info, err := os.Stat(filepath.Join(root, "package.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	entriesLeft, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Len(t, entriesLeft, 3, "no temporary file stays behind")
}

func TestNewRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entry   replace.Entry
		wantErr string
	}{
		{
			name:    "an absolute path",
			entry:   replace.Entry{Path: "/etc/hosts", Find: "x", Replace: "x"},
			wantErr: `replacements[0].path: want a relative path inside the project root, got "/etc/hosts"`,
		},
		{
			name:    "a path out of the root",
			entry:   replace.Entry{Path: "../other/package.json", Find: "x", Replace: "x"},
			wantErr: `replacements[0].path: want a relative path inside the project root, got "../other/package.json"`,
		},
		{
			name:    "an empty path",
			entry:   replace.Entry{Path: "", Find: "x", Replace: "x"},
			wantErr: `replacements[0].path: want a relative path inside the project root, got ""`,
		},
		{
			name:    "an empty pattern",
			entry:   replace.Entry{Path: "package.json", Find: "", Replace: "x"},
			wantErr: "replacements[0].find: want a non-empty regular expression",
		},
		{
			name:    "a broken pattern",
			entry:   replace.Entry{Path: "package.json", Find: "(", Replace: "x"},
			wantErr: "replacements[0].find: error parsing regexp: missing closing ): `(?m)(`",
		},
		{
			name:    "an unknown value",
			entry:   replace.Entry{Path: "package.json", Find: "x", Replace: "{{commit}}"},
			wantErr: "replacements[0].replace: unknown value commit, want one of version, tag, date, bump, previousVersion, previousTag",
		},
		{
			name:    "a broken template",
			entry:   replace.Entry{Path: "package.json", Find: "x", Replace: "{{version"},
			wantErr: `replacements[0].replace: parse template "{{version" at offset 0: missing }}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			_, err := replace.New([]replace.Entry{tt.entry})

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestUnknownValueIsTyped(t *testing.T) {
	t.Parallel()

	// Act
	_, err := replace.New([]replace.Entry{{Path: "a", Find: "x", Replace: "{{commit}}"}})

	// Assert
	target, ok := errors.AsType[*template.UnknownValueError](err)
	require.True(t, ok, "want an UnknownValueError, got %#v", err)
	assert.Equal(t, template.Name("commit"), target.Name)
}

func TestSnapshotAppliesToTheBytesItRead(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	set := newSet(t, replace.Entry{Path: "README.md", Find: `^# example$`, Replace: "# example, released {{date}}"})
	snap, err := set.Read(root)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md"), []byte("# changed\n"), 0o640))
	withDate := release
	withDate.Date = new(engine.Date("2026-11-26"))

	// Act
	updates, applyErr := snap.Apply(withDate)
	_, writeErr := replace.Write(root, updates)

	// Assert
	require.NoError(t, applyErr, "the snapshot applies to the bytes it read, not to the changed file")
	assert.Equal(t, &replace.ChangedByEngineError{Path: "README.md"}, writeErr)
}

func TestApplyWithoutADate(t *testing.T) {
	t.Parallel()

	// Arrange
	root := project(t)
	set := newSet(t, replace.Entry{Path: "README.md", Find: `^# example$`, Replace: "# example, released {{date}}"})

	// Act
	_, err := set.Plan(root, release)

	// Assert
	assert.EqualError(t, err, "replacements[0].replace: value date is not set")
}
