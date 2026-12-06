//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The exit statuses of frz, as docs/commands.md documents them. The tests
// spell them out, so that a change of a status breaks them.
const (
	exitSuccess          = 0
	exitFailure          = 1
	exitNothingToRelease = 3
	exitStaleState       = 4
	exitBelowFloor       = 6
	exitUnknownVersion   = 7
	exitWorktree         = 8
	exitTagConflict      = 9
	exitTagHelper        = 10
	exitHook             = 11
	exitUnsupportedInput = 12
)

// gitConfig keeps the git configuration of the host out of the tests. Each
// test that needs signing turns it on in its repository.
const gitConfig = `[user]
	name = frz
	email = frz@example.invalid
[init]
	defaultBranch = main
[tag]
	gpgSign = false
[commit]
	gpgSign = false
`

// project is a temporary git repository with wandelzeug and freigabezeug.
type project struct {
	t   *testing.T
	dir string
	env []string
}

// result is what a command left behind.
type result struct {
	stdout string
	stderr string
	code   int
}

// newProject creates a repository with "wlz init" and the frz configuration
// from the fixture configName, and commits both.
func newProject(t *testing.T, configName string) *project {
	t.Helper()

	p := newBareProject(t)
	p.run("wlz", "init")
	p.useConfig(configName)
	p.commitAll("init")

	return p
}

// newBareProject creates an empty repository.
func newBareProject(t *testing.T) *project {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(configPath, []byte(gitConfig), 0o600))

	p := &project{
		t:   t,
		dir: t.TempDir(),
		env: append(os.Environ(),
			"GIT_CONFIG_GLOBAL="+configPath,
			"GIT_CONFIG_SYSTEM="+os.DevNull,
			"FRZ_TEST_FAIL=",
		),
	}
	p.run("git", "init", "--quiet")

	return p
}

// useConfig writes the frz configuration from a fixture in testdata.
func (p *project) useConfig(name string) {
	p.t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(p.t, err)
	p.write(".changes/freigabezeug.yaml", string(data))
}

func (p *project) write(path, content string) {
	p.t.Helper()

	full := filepath.Join(p.dir, path)
	require.NoError(p.t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(p.t, os.WriteFile(full, []byte(content), 0o600))
}

func (p *project) read(path string) string {
	p.t.Helper()

	data, err := os.ReadFile(filepath.Join(p.dir, path))
	require.NoError(p.t, err)

	return string(data)
}

// addChange writes a change file with a fixed name.
func (p *project) addChange(name, kind, body string) {
	p.t.Helper()

	p.write(".changes/unreleased/"+name, "---\nkind: "+kind+"\n---\n"+body+"\n")
}

func (p *project) commitAll(message string) {
	p.t.Helper()

	p.run("git", "add", "--all")
	p.run("git", "commit", "--quiet", "--message", message)
}

// run runs a command that must succeed and returns its trimmed stdout.
func (p *project) run(argv ...string) string {
	p.t.Helper()

	res := p.exec(nil, argv...)
	require.Zero(p.t, res.code, "%s failed:\n%s%s", strings.Join(argv, " "), res.stdout, res.stderr)

	return strings.TrimSpace(res.stdout)
}

// frz runs frz in the project.
func (p *project) frz(args ...string) result {
	p.t.Helper()

	return p.exec(nil, append([]string{frzBinary}, args...)...)
}

// frzWithEnv runs frz with extra environment variables.
func (p *project) frzWithEnv(env []string, args ...string) result {
	p.t.Helper()

	return p.exec(env, append([]string{frzBinary}, args...)...)
}

func (p *project) exec(env []string, argv ...string) result {
	p.t.Helper()

	var stdout, stderr bytes.Buffer

	cmd := exec.CommandContext(p.t.Context(), argv[0], argv[1:]...)
	cmd.Dir = p.dir
	cmd.Env = slices.Concat(p.env, env)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else {
		require.NoError(p.t, err)
	}

	return result{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func (p *project) head() string {
	p.t.Helper()

	return p.run("git", "rev-parse", "HEAD")
}

// status returns the short status, whose lines start with two status
// letters, so only the final line break goes.
func (p *project) status() string {
	p.t.Helper()

	res := p.exec(nil, "git", "status", "--porcelain", "--untracked-files=all")
	require.Zero(p.t, res.code, res.stderr)

	return strings.TrimRight(res.stdout, "\n")
}

// tagCommit returns the commit that tag points at, or "" without the tag.
func (p *project) tagCommit(tag string) string {
	p.t.Helper()

	res := p.exec(nil, "git", "rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	if res.code != 0 {
		return ""
	}

	return strings.TrimSpace(res.stdout)
}

// decode parses the single JSON value of stdout into v.
func decode[T any](t *testing.T, res result) T {
	t.Helper()

	var v T
	decoder := json.NewDecoder(strings.NewReader(res.stdout))
	decoder.DisallowUnknownFields()
	require.NoError(t, decoder.Decode(&v), "stdout: %s\nstderr: %s", res.stdout, res.stderr)
	require.False(t, decoder.More(), "stdout holds more than one JSON value: %s", res.stdout)

	return v
}

// The JSON outputs of frz.

type planJSON struct {
	Format   string  `json:"format"`
	Override *string `json:"override"`
	Inputs   struct {
		Date  *string `json:"date"`
		Force bool    `json:"force"`
	} `json:"inputs"`
	Plan struct {
		Version         *string `json:"version"`
		Tag             *string `json:"tag"`
		Date            *string `json:"date"`
		Bump            *string `json:"bump"`
		PreviousVersion *string `json:"previousVersion"`
		PreviousTag     *string `json:"previousTag"`
		State           string  `json:"state"`
	} `json:"plan"`
}

type preparedJSON struct {
	Version string   `json:"version"`
	Tag     string   `json:"tag"`
	Bump    string   `json:"bump"`
	Updated []string `json:"updated"`
}

type finalizedJSON struct {
	Version string `json:"version"`
	Tag     string `json:"tag"`
	Commit  string `json:"commit"`
	Created bool   `json:"created"`
}

type releasedJSON struct {
	Version string   `json:"version"`
	Tag     string   `json:"tag"`
	Bump    string   `json:"bump"`
	Commit  string   `json:"commit"`
	Updated []string `json:"updated"`
}
