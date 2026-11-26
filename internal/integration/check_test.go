//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/cli"
)

func TestCheckPassesThroughToTheEngine(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	passed := p.frz("--json", "check", "--since", "HEAD~1")
	failed := p.frz("--json", "check", "--since", "HEAD")

	// Assert
	require.Equal(t, cli.ExitSuccess, passed.code, passed.stderr)
	assert.JSONEq(t, `{"since":"HEAD~1"}`, passed.stdout)
	assert.Equal(t, cli.ExitFailure, failed.code)
	assert.Empty(t, failed.stdout)
	assert.Contains(t, failed.stderr, "engine check: exit status 1")
	assert.Contains(t, failed.stderr, "no change file added or modified since HEAD")
}

func TestCheckAcceptsAReleaseCommit(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	released := p.frz("release")
	require.Equal(t, cli.ExitSuccess, released.code, released.stderr)

	// Act
	res := p.frz("check", "--since", "HEAD~1")

	// Assert
	require.Equal(t, cli.ExitSuccess, res.code, res.stderr)
	assert.Equal(t, "The engine check passed for the changes since HEAD~1.\n", res.stdout)
}
