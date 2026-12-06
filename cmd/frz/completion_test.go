package main

import (
	"strings"
	"testing"

	"github.com/pkgshed/grundzeug/cliapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompletionPrintsAScriptForEachShell(t *testing.T) {
	t.Parallel()

	tests := []struct {
		shell string
		want  string
	}{
		{shell: "bash", want: "complete -o filenames -F _frz -- frz"},
		{shell: "zsh", want: "#compdef frz"},
		{shell: "fish", want: "complete -c frz -f -a '(__frz_complete)'"},
		{shell: "pwsh", want: "Register-ArgumentCompleter -Native -CommandName frz"},
		{shell: "nu", want: `export extern "frz"`},
	}

	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			t.Parallel()

			// Act
			res := runFrz(t, "completion", tt.shell)

			// Assert
			require.Equal(t, cliapp.ExitSuccess, res.status, res.stderr)
			assert.Contains(t, res.stdout, tt.want)
		})
	}
}

func TestCompletionSuggestsCommandsOptionsAndValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		words []string
		want  []string
	}{
		{name: "commands", words: []string{"p"}, want: []string{"plan", "prepare"}},
		{name: "no hidden command", words: []string{"e"}, want: nil},
		{name: "bumps of plan", words: []string{"plan", "m"}, want: []string{"major", "minor"}},
		{name: "bumps of release", words: []string{"release", "p"}, want: []string{"patch"}},
		{name: "formats of notes", words: []string{"notes", "--format", "t"}, want: []string{"tag"}},
		{
			name:  "options of the command and global options",
			words: []string{"release", "--d"},
			want:  []string{"--date", "--dry-run", "--directory"},
		},
		{name: "directory of -C", words: []string{"-C", "sr"}, want: []string{":dirs:sr"}},
		{name: "commands after -C", words: []string{"-C", "x", "fi"}, want: []string{"finalize"}},
		{name: "shells", words: []string{"completion", "f"}, want: []string{"fish"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			res := runFrz(t, append([]string{"completion", "bash", "--"}, tt.words...)...)

			// Assert
			require.Equal(t, cliapp.ExitSuccess, res.status, res.stderr)
			assert.Equal(t, tt.want, nonEmptyLines(res.stdout), "completing %q", tt.words)
		})
	}
}

// nonEmptyLines splits output into its lines, without empty ones, or nil
// without any.
func nonEmptyLines(output string) []string {
	var lines []string

	for line := range strings.SplitSeq(output, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}

	return lines
}
