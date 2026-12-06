package release_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

func TestUntaggedReleaseNamesTheCommitAndItsCause(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		cause error
		want  string
	}{
		{
			name: "a failed tag helper",
			cause: &release.TaggingError{
				Tag:    "v1.5.0",
				Commit: "abc",
				Err: &taghelper.HelperError{
					Step:     taghelper.StepCreate,
					Argv:     []string{"git", "tag"},
					ExitCode: 128,
				},
			},
			want: "commit abc of release 1.5.0 stays untagged: tag helper create: exit status 128: git tag",
		},
		{
			name:  "an engine that names its component",
			cause: &engine.CommandError{Op: engine.OpNotes, ExitCode: 1},
			want:  "commit abc of release 1.5.0 stays untagged: engine: notes: exit status 1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			err := &release.UntaggedReleaseError{Commit: "abc", Version: "1.5.0", Err: tt.cause}

			// Assert
			assert.EqualError(t, err, tt.want)
			assert.Equal(t, "release", err.Component(), "the cause doesn't stand for the whole error")
			assert.ErrorIs(t, err, tt.cause)
		})
	}
}
