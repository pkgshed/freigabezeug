package process_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pkgshed/freigabezeug/internal/process"
)

func TestQuote(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		argv []string
		want string
	}{
		{
			name: "plain arguments stay as they are",
			argv: []string{"git", "tag", "--annotate", "v1.2.0", "refs/tags/x"},
			want: "git tag --annotate v1.2.0 refs/tags/x",
		},
		{
			name: "spaces get single quotes",
			argv: []string{"git", "commit", "--message", "release 1.2.0"},
			want: "git commit --message 'release 1.2.0'",
		},
		{
			name: "single quotes get escaped",
			argv: []string{"echo", "it's"},
			want: `echo 'it'\''s'`,
		},
		{
			name: "an empty argument stays visible",
			argv: []string{"printf", ""},
			want: "printf ''",
		},
		{
			name: "shell syntax gets single quotes",
			argv: []string{"echo", "$HOME", "a;b", "*"},
			want: "echo '$HOME' 'a;b' '*'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got := process.Quote(tt.argv)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
