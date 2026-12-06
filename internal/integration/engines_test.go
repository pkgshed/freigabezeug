//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseThroughEachKindOfEngineSetting(t *testing.T) {
	t.Parallel()

	minorRelease := releasedJSON{Version: "0.1.0", Tag: "v0.1.0", Bump: "minor", Updated: []string{}}
	majorRelease := releasedJSON{Version: "1.0.0", Tag: "v1.0.0", Bump: "major", Updated: []string{}}

	tests := []struct {
		config string
		bump   []string
		// wlzStandIn runs the fake engine as wlz, for engine.name.
		wlzStandIn bool
		want       releasedJSON
	}{
		{config: "default.yaml", want: minorRelease},
		{config: "wandelzeug.yaml", wlzStandIn: true, want: minorRelease},
		{config: "command.yaml", want: minorRelease},
		{config: "operations.yaml", want: minorRelease},
		{config: "operations.yaml", bump: []string{"major"}, want: majorRelease},
	}

	for _, tt := range tests {
		t.Run(tt.config+" "+tt.want.Bump, func(t *testing.T) {
			t.Parallel()

			// Arrange
			p := newProject(t, tt.config)
			if tt.wlzStandIn {
				p.withWlzStandIn()
			}

			p.addChange("added-the-thing", "minor", "Added the thing.")
			p.commitAll("add a change")

			// Act
			res := p.frz(append([]string{"--json", "release"}, tt.bump...)...)

			// Assert
			require.Equal(t, exitSuccess, res.code, res.stderr)
			want := tt.want
			want.Commit = p.head()
			assert.Equal(t, want, decode[releasedJSON](t, res))
			assert.Equal(t, p.head(), p.tagCommit(want.Tag))
		})
	}
}

func TestGitCliffIsNotAvailableYet(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "git-cliff.yaml")

	// Act
	res := p.frz("plan")

	// Assert
	assert.Equal(t, exitFailure, res.code)
	assert.Contains(t, res.stderr, "frz: error: plan: engine git-cliff is not available yet")
	assert.Contains(t, res.stderr, "help: use engine.command or engine.operations")
}
