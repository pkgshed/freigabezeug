//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseCommitsAndTags(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	res := p.frz("--json", "release")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	head := p.head()
	want := releasedJSON{Version: "0.1.0", Tag: "v0.1.0", Bump: "minor", Commit: head, Updated: []string{}}
	assert.Equal(t, want, decode[releasedJSON](t, res))
	assert.Equal(t, "release 0.1.0", p.run("git", "log", "-1", "--format=%s"))
	assert.Equal(t, head, p.tagCommit("v0.1.0"))
	assert.Equal(t, "tag", p.run("git", "cat-file", "-t", "v0.1.0"),
		"the default tag helper creates an annotated tag")
	notes := p.run("wlz", "notes", "0.1.0", "--format", "tag")
	assert.Equal(t, notes, p.run("git", "tag", "--list", "--format=%(contents)", "v0.1.0"))
	assert.Empty(t, p.status())
	assert.NoFileExists(t, filepath.Join(p.dir, ".git", "FRZ_TAG_MESSAGE"), "the tag message file goes away")
}

func TestReleaseWithAnOverride(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	res := p.frz("--json", "release", "major")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Equal(t, "1.0.0", decode[releasedJSON](t, res).Version)
	assert.Equal(t, p.head(), p.tagCommit("v1.0.0"))
}

func TestSecondReleaseFollowsTheFirst(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	first := p.frz("release")
	require.Equal(t, exitSuccess, first.code, first.stderr)
	p.addChange("001-bbbbb-fixed-a-bug.md", "Fixed", "Fixed a bug.")
	p.commitAll("fix a bug")

	// Act
	planned := p.frz("--json", "plan")
	released := p.frz("--json", "release")

	// Assert
	require.Equal(t, exitSuccess, planned.code, planned.stderr)
	plan := decode[planJSON](t, planned)
	assert.Equal(t, new("0.1.1"), plan.Plan.Version)
	assert.Equal(t, new("patch"), plan.Plan.Bump)
	assert.Equal(t, new("0.1.0"), plan.Plan.PreviousVersion)
	assert.Equal(t, new("v0.1.0"), plan.Plan.PreviousTag)
	require.Equal(t, exitSuccess, released.code, released.stderr)
	want := releasedJSON{Version: "0.1.1", Tag: "v0.1.1", Bump: "patch", Commit: p.head(), Updated: []string{}}
	assert.Equal(t, want, decode[releasedJSON](t, released))
	assert.Equal(t, p.head(), p.tagCommit("v0.1.1"))
}

func TestReleaseStopsBelowTheFloor(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	head := p.head()

	// Act
	res := p.frz("release", "patch")

	// Assert
	assert.Equal(t, exitBelowFloor, res.code, res.stderr)
	assert.Equal(t, head, p.head())
	assert.Empty(t, p.status())
}

func TestReleaseWithNothingToRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")

	// Act
	res := p.frz("release")

	// Assert
	assert.Equal(t, exitNothingToRelease, res.code, res.stderr)
	assert.Empty(t, res.stdout)
}

func TestReleaseRefusesADirtyWorkingTree(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "default.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	p.write("notes.txt", "draft\n")
	head := p.head()

	// Act
	res := p.frz("release")

	// Assert
	assert.Equal(t, exitWorktree, res.code, res.stderr)
	wantFirst := "frz: error: release: the working tree has changes\n"
	assert.True(t, strings.HasPrefix(res.stderr, wantFirst), res.stderr)
	assert.Equal(t, head, p.head(), "nothing was committed")
	assert.Equal(t, "?? notes.txt", p.status(), "nothing was written")
}

func TestReleaseStopsWhenTheCheckFails(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "failing-check.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	head := p.head()

	// Act
	res := p.frz("release")

	// Assert
	assert.Equal(t, exitTagHelper, res.code, res.stderr)
	assert.Equal(t, head, p.head(), "nothing was committed")
	assert.Empty(t, p.status(), "nothing was written")
}

// finishPattern finds the command that finishes an untagged release.
var finishPattern = regexp.MustCompile(`then run "frz ([^"]*)"`)

func TestReleaseReportsAnUntaggedCommit(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "flaky-create.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	res := p.frzWithEnv([]string{"FRZ_TEST_FAIL=1"}, "release")

	// Assert
	assert.Equal(t, exitTagHelper, res.code, res.stderr)
	head := p.head()
	assert.Equal(t, "release 0.1.0", p.run("git", "log", "-1", "--format=%s"))
	assert.Empty(t, p.tagCommit("v0.1.0"))
	assert.Contains(t, res.stderr,
		"error: release 0.1.0: commit "+head+" stays untagged: tag helper create: exit status 1")
	assert.Contains(t, res.stderr, "or tag the commit directly with: sh -c")

	messageFile := filepath.Join(p.dir, ".git", "FRZ_TAG_MESSAGE")
	assert.Contains(t, res.stderr, "the tag message stays in "+messageFile)
	message, err := os.ReadFile(messageFile)
	require.NoError(t, err)
	assert.Equal(t, p.run("wlz", "notes", "0.1.0", "--format", "tag"), strings.TrimSpace(string(message)))

	match := finishPattern.FindStringSubmatch(res.stderr)
	require.Len(t, match, 2, "stderr names the command that finishes the release:\n%s", res.stderr)
	assert.Equal(t, "-C "+p.dir+" finalize --commit "+head, match[1])
}

func TestTheReportedCommandFinishesTheRelease(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "flaky-create.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")
	failed := p.frzWithEnv([]string{"FRZ_TEST_FAIL=1"}, "release")
	match := finishPattern.FindStringSubmatch(failed.stderr)
	require.Len(t, match, 2, failed.stderr)

	// Act
	res := p.frz(strings.Fields(match[1])...)

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Equal(t, p.head(), p.tagCommit("v0.1.0"))
	assert.NoFileExists(t, filepath.Join(p.dir, ".git", "FRZ_TAG_MESSAGE"))
}

func TestTagHelperSeesMessageAndEnv(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newProject(t, "message-and-env.yaml")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	res := p.frz("release")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	tagger := p.run("git", "tag", "--list", "--format=%(taggername) %(taggeremail)", "v0.1.0")
	assert.Equal(t, "frz v0.1.0 <release+0.1.0@example.invalid>", tagger)
	notes := p.run("wlz", "notes", "0.1.0", "--format", "tag")
	assert.Equal(t, notes, p.run("git", "tag", "--list", "--format=%(contents)", "v0.1.0"))
}

func TestDefaultTagHelperRespectsTagGpgSign(t *testing.T) {
	t.Parallel()

	// Arrange
	keygen, err := exec.LookPath("ssh-keygen")
	require.NoError(t, err, "this test signs with an SSH key and needs ssh-keygen on PATH")

	p := newProject(t, "default.yaml")
	key := filepath.Join(t.TempDir(), "key")
	p.run(keygen, "-q", "-t", "ed25519", "-N", "", "-C", "frz", "-f", key)
	p.run("git", "config", "gpg.format", "ssh")
	p.run("git", "config", "user.signingKey", key+".pub")
	p.run("git", "config", "tag.gpgSign", "true")
	p.addChange("001-aaaaa-added-the-thing.md", "Added", "Added the thing.")
	p.commitAll("add a change")

	// Act
	res := p.frz("release")

	// Assert
	require.Equal(t, exitSuccess, res.code, res.stderr)
	assert.Contains(t, p.run("git", "cat-file", "tag", "v0.1.0"), "-----BEGIN SSH SIGNATURE-----")
}
