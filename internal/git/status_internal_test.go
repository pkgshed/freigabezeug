package git

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		out  string
		want []StatusEntry
	}{
		{
			name: "clean",
			out:  "",
			want: nil,
		},
		{
			name: "modified, deleted, and untracked, sorted by path",
			out:  "?? notes.txt\x00 M CHANGELOG.md\x00D  .changes/unreleased/001-a.md\x00",
			want: []StatusEntry{
				{Code: "D ", Path: ".changes/unreleased/001-a.md"},
				{Code: " M", Path: "CHANGELOG.md"},
				{Code: "??", Path: "notes.txt"},
			},
		},
		{
			name: "a rename skips the original path",
			out:  "R  new name.md\x00old name.md\x00 M z.go\x00",
			want: []StatusEntry{
				{Code: "R ", Path: "new name.md"},
				{Code: " M", Path: "z.go"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got, err := parseStatus(tt.out)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseStatusRejectsMalformedEntries(t *testing.T) {
	t.Parallel()

	// Act
	_, err := parseStatus("XYpath\x00")

	// Assert
	require.ErrorIs(t, err, errMalformedStatus)
	assert.EqualError(t, err,
		`parse status entry "XYpath": want entries of two status letters, a space, and a path`)
}
