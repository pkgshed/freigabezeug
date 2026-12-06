package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/process"
)

// newRepo creates a git repository with one commit, isolated from the git
// configuration of the host.
func newRepo(t *testing.T) (string, *git.Repo) {
	t.Helper()

	dir := t.TempDir()
	gitConfig := filepath.Join(t.TempDir(), "gitconfig")
	identity := "[user]\n\tname = frz\n\temail = frz@example.invalid\n"
	require.NoError(t, os.WriteFile(gitConfig, []byte(identity), 0o600))
	t.Setenv("GIT_CONFIG_GLOBAL", gitConfig)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)

	run(t, dir, "git", "init", "--quiet", "--initial-branch=main")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o600))
	run(t, dir, "git", "add", "--all")
	run(t, dir, "git", "commit", "--quiet", "--message", "first")

	repo, err := git.Open(t.Context(), dir, process.Exec{}, process.Stdio{Output: os.Stderr})
	require.NoError(t, err)

	return dir, repo
}

func run(t *testing.T, dir string, argv ...string) string {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), argv[0], argv[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s: %s", strings.Join(argv, " "), out)

	return strings.TrimSpace(string(out))
}

// These tests change the environment of the process, so they don't run in
// parallel.

func TestOpenOutsideARepository(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	// Act
	_, err := git.Open(t.Context(), dir, process.Exec{}, process.Stdio{})

	// Assert
	assert.Equal(t, &git.NotARepositoryError{Dir: dir}, err)
}

func TestHeadAndResolveCommit(t *testing.T) {
	// Arrange
	dir, repo := newRepo(t)
	want := git.Commit(run(t, dir, "git", "rev-parse", "HEAD"))

	// Act
	head, headErr := repo.Head(t.Context())
	resolved, resolveErr := repo.ResolveCommit(t.Context(), "main")
	_, unknownErr := repo.ResolveCommit(t.Context(), "no-such-branch")

	// Assert
	require.NoError(t, headErr)
	require.NoError(t, resolveErr)
	assert.Equal(t, want, head)
	assert.Equal(t, want, resolved)
	assert.Equal(t, &git.UnknownRevisionError{Rev: "no-such-branch"}, unknownErr)
}

func TestLookupTag(t *testing.T) {
	// Arrange
	dir, repo := newRepo(t)
	run(t, dir, "git", "tag", "--annotate", "--message", "release v1.0.0", "v1.0.0")
	want := git.Commit(run(t, dir, "git", "rev-parse", "HEAD"))

	// Act
	commit, found, err := repo.LookupTag(t.Context(), "v1.0.0")
	_, missing, missingErr := repo.LookupTag(t.Context(), "v2.0.0")

	// Assert
	require.NoError(t, err)
	require.NoError(t, missingErr)
	assert.True(t, found)
	assert.Equal(t, want, commit, "an annotated tag resolves to its commit")
	assert.False(t, missing)
}

func TestStatusStageAllAndCommit(t *testing.T) {
	// Arrange
	dir, repo := newRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("changed\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o600))

	// Act
	dirty, err := repo.Status(t.Context())
	require.NoError(t, err)
	require.NoError(t, repo.StageAll(t.Context()))
	require.NoError(t, repo.Commit(t.Context(), "release 1.0.0"))
	clean, cleanErr := repo.Status(t.Context())

	// Assert
	require.NoError(t, cleanErr)
	assert.Equal(t, []git.StatusEntry{
		{Code: " M", Path: "README.md"},
		{Code: "??", Path: "new.txt"},
	}, dirty)
	assert.Empty(t, clean)
	assert.Equal(t, "release 1.0.0", run(t, dir, "git", "log", "-1", "--format=%s"))
}

func TestCommitFailure(t *testing.T) {
	// Arrange
	_, repo := newRepo(t)

	// Act
	err := repo.Commit(t.Context(), "nothing staged")

	// Assert
	assert.Equal(t, &git.CommandError{Args: []string{"commit", "--message", "nothing staged"}, ExitCode: 1}, err)
}

func TestGitPath(t *testing.T) {
	// Arrange
	dir, repo := newRepo(t)

	// Act
	path, err := repo.GitPath(t.Context(), "FRZ_TAG_MESSAGE")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, ".git", "FRZ_TAG_MESSAGE"), path)
}
