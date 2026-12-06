//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/pkgshed/grundzeug/cliapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/config"
)

// escapeSequences match the control sequences, such as colours and cursor
// moves, that the questions draw with. The ranges are the byte ranges of
// ECMA-48: a CSI sequence has parameter, intermediate, and final bytes, an
// OSC sequence ends with BEL or ST, and the rest are two-byte escapes.
var escapeSequences = regexp.MustCompile(`\x1b(?:` +
	`\[[\x30-\x3f]*[\x20-\x2f]*[\x40-\x7e]` + // CSI
	`|\][^\x07\x1b]*(?:\x07|\x1b\\)` + // OSC
	`|[\x40-\x5a\x5c-\x5f]` + // two-byte escapes
	`)`)

// Keys as a terminal sends them.
const (
	keyDown      = "\x1b[B"
	keyEnter     = "\r"
	keyInterrupt = "\x03"
)

// patience is how long a test waits for a question before it fails with
// the screen so far.
const patience = 10 * time.Second

// terminalRun is a run of frz in a pseudo-terminal, which waits for each
// question before it answers.
type terminalRun struct {
	t        *testing.T
	terminal *os.File
	command  *exec.Cmd

	mu       sync.Mutex
	output   bytes.Buffer
	closed   bool
	consumed int
	// scanned is how far the run looked for queries in the output.
	scanned int
}

// terminalQuery is a query that the questions send to learn about the
// terminal, with the answer of a terminal on a black background. A
// pseudo-terminal does not answer, so without these answers each run waits
// seconds and loses the keys that the tests type meanwhile.
type terminalQuery struct {
	query  string
	answer string
}

var terminalQueries = []terminalQuery{
	{query: "\x1b]11;?", answer: "\x1b]11;rgb:0000/0000/0000\x1b\\"},
	{query: "\x1b[6n", answer: "\x1b[1;1R"},
}

// runInTerminal runs frz with the arguments in a pseudo-terminal, which is
// stdin, stdout, and stderr at once.
func runInTerminal(t *testing.T, args ...string) *terminalRun {
	t.Helper()

	//nolint:noctx // The test runs its own binary as frz until the run ends.
	command := exec.Command(os.Args[0], args...)
	command.Env = append(os.Environ(), runAsFrz+"=1", "NO_COLOR=1", "TERM=xterm-256color")

	terminal, err := pty.StartWithSize(command, &pty.Winsize{Cols: 100, Rows: 40})
	require.NoError(t, err)

	session := &terminalRun{t: t, terminal: terminal, command: command}
	go session.collect()
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = terminal.Close()
	})

	return session
}

// collect copies the output of the terminal until it closes, and answers
// the queries in it as a terminal would.
func (r *terminalRun) collect() {
	buffer := make([]byte, 4096)
	for {
		count, err := r.terminal.Read(buffer)

		r.mu.Lock()
		r.output.Write(buffer[:count])
		if err != nil {
			r.closed = true
		}
		answers := r.pendingAnswers()
		r.mu.Unlock()

		_, _ = r.terminal.WriteString(answers)
		if err != nil {
			return
		}
	}
}

// pendingAnswers returns the answers to the queries that the output holds
// since the last call, in the order of the queries, as a terminal answers
// them. The caller holds the lock.
func (r *terminalRun) pendingAnswers() string {
	var answers strings.Builder

	output := r.output.String()
	for {
		next, found := nextQuery(output[r.scanned:])
		if !found {
			return answers.String()
		}

		answers.WriteString(next.query.answer)
		r.scanned += next.end
	}
}

// foundQuery is a query in the output and the offset after it.
type foundQuery struct {
	query terminalQuery
	end   int
}

// nextQuery finds the first query in the output.
func nextQuery(output string) (foundQuery, bool) {
	var first foundQuery

	firstIndex := -1
	for _, query := range terminalQueries {
		index := strings.Index(output, query.query)
		if index >= 0 && (firstIndex < 0 || index < firstIndex) {
			firstIndex = index
			first = foundQuery{query: query, end: index + len(query.query)}
		}
	}

	return first, firstIndex >= 0
}

// screen returns the output so far, without control sequences.
func (r *terminalRun) screen() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return escapeSequences.ReplaceAllString(r.output.String(), "")
}

// waitFor waits until the output after the previous match holds the text.
// The questions redraw themselves after every key, so a match moves on
// past what it found, and an earlier drawing never answers a later wait.
func (r *terminalRun) waitFor(text string) {
	r.t.Helper()

	deadline := time.Now().Add(patience)
	for time.Now().Before(deadline) {
		screen := r.screen()
		if index := strings.Index(screen[min(r.consumed, len(screen)):], text); index >= 0 {
			r.consumed += index + len(text)

			return
		}

		r.mu.Lock()
		closed := r.closed
		r.mu.Unlock()
		if closed {
			r.t.Fatalf("frz ended without printing %q:\n%s", text, screen)
		}

		time.Sleep(10 * time.Millisecond)
	}

	r.t.Fatalf("waited %s in vain for %q:\n%s", patience, text, r.screen())
}

func (r *terminalRun) typeKeys(keys string) {
	r.t.Helper()

	_, err := r.terminal.WriteString(keys)
	require.NoError(r.t, err)
}

// exitStatus waits for frz to end and returns its exit status. A run that
// waits for an answer that never comes fails after the patience.
func (r *terminalRun) exitStatus() int {
	r.t.Helper()

	done := make(chan error, 1)
	go func() { done <- r.command.Wait() }()

	var err error
	select {
	case err = <-done:
	case <-time.After(patience):
		r.t.Fatalf("frz did not end within %s:\n%s", patience, r.screen())
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode()
	}

	require.NoError(r.t, err)

	return 0
}

func TestSetupAsksForTheEngineAndTheTagHelperInATerminal(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	session := runInTerminal(t, "-C", root, "setup")

	// Act
	session.waitFor(engineQuestion)
	session.waitFor(engineLabels[engineCustom])
	session.typeKeys(keyEnter)
	session.waitFor(tagHelperQuestion)
	session.waitFor("semverkzeug")
	session.typeKeys(keyDown + keyEnter)

	// Assert
	require.Equal(t, cliapp.ExitSuccess, session.exitStatus(), session.screen())
	assert.Contains(t, session.screen(), "tag helper semverkzeug")
	assert.Contains(t, session.screen(), `frz: note: setup: run "wlz init" to set up wandelzeug and the changelog`)
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.Equal(t, wandelzeug, cfg.Engine)
	assert.True(t, cfg.TagHelper.HasCheck())
}

func TestSetupAsksForTheCommandOfAnotherEngineUntilItFits(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	session := runInTerminal(t, "-C", root, "setup")

	// Act
	session.waitFor(engineQuestion)
	session.waitFor(engineLabels[engineCustom])
	session.typeKeys(keyDown + keyEnter)
	session.waitFor(commandQuestion)
	session.typeKeys(keyEnter)
	session.waitFor(errEmptyCommand.Error())
	session.typeKeys("go run ./cmd/wlz" + keyEnter)
	session.waitFor(tagHelperQuestion)
	session.waitFor("semverkzeug")
	session.typeKeys(keyEnter)

	// Assert
	require.Equal(t, cliapp.ExitSuccess, session.exitStatus(), session.screen())
	cfg, err := config.Read(root)
	require.NoError(t, err)
	assert.Equal(t, config.CommandEngine{Command: []string{"go", "run", "./cmd/wlz"}}, cfg.Engine)
	assert.False(t, cfg.TagHelper.HasCheck())
}

func TestSetupWithWandelzeugAsksOnlyForTheTagHelperInATerminal(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, true)
	session := runInTerminal(t, "-C", root, "setup")

	// Act
	session.waitFor(tagHelperQuestion)
	session.waitFor("semverkzeug")
	session.typeKeys(keyEnter)

	// Assert
	require.Equal(t, cliapp.ExitSuccess, session.exitStatus(), session.screen())
	assert.NotContains(t, session.screen(), engineQuestion)
	assert.Contains(t, session.screen(), "because .changes/wandelzeug.yaml exists")
}

func TestCtrlCCancelsSetup(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	session := runInTerminal(t, "-C", root, "setup")

	// Act
	session.waitFor(engineQuestion)
	session.waitFor(engineLabels[engineCustom])
	session.typeKeys(keyInterrupt)

	// Assert
	assert.Equal(t, cliapp.ExitFailure, session.exitStatus(), session.screen())
	assert.Contains(t, session.screen(), "frz: error: setup: cancelled, nothing written")
	assert.NoFileExists(t, filepath.Join(root, ".changes", "freigabezeug.yaml"))
}

func TestTerminationSignalCancelsSetup(t *testing.T) {
	t.Parallel()

	// Arrange
	root := newRoot(t, false)
	session := runInTerminal(t, "-C", root, "setup")

	// Act
	session.waitFor(engineQuestion)
	session.waitFor(engineLabels[engineCustom])
	require.NoError(t, session.command.Process.Signal(syscall.SIGTERM))

	// Assert
	assert.Equal(t, cliapp.ExitFailure, session.exitStatus(), session.screen())
	assert.Contains(t, session.screen(), "frz: error: setup: cancelled, nothing written")
	assert.NotContains(t, session.screen(), tagHelperQuestion, "the signal answers no question")
	assert.NoFileExists(t, filepath.Join(root, ".changes", "freigabezeug.yaml"))
}
