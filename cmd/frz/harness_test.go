package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/pkgshed/grundzeug/cliapp"
)

// result is what a run of frz printed, and its exit status.
type result struct {
	stdout string
	stderr string
	status int
}

// scriptedAsker answers questions from a script and records the questions.
// Without a script, it stands for stdin without a terminal.
type scriptedAsker struct {
	interactive bool
	choices     []int
	texts       []string
	// err answers the next question instead of the script, such as a
	// cancellation.
	err   error
	asked []string
}

func (a *scriptedAsker) Interactive() bool {
	return a.interactive
}

func (a *scriptedAsker) Choice(_ context.Context, message string, _ []string) (int, error) {
	a.asked = append(a.asked, message)
	if a.err != nil {
		return 0, a.err
	}

	answer := a.choices[0]
	a.choices = a.choices[1:]

	return answer, nil
}

func (a *scriptedAsker) Text(_ context.Context, message, _ string, validate func(string) error) (string, error) {
	a.asked = append(a.asked, message)
	if a.err != nil {
		return "", a.err
	}

	answer := a.texts[0]
	a.texts = a.texts[1:]

	return answer, validate(answer)
}

// testRuntime is a runtime without a terminal and with an empty
// environment, which writes to buffers.
type testRuntime struct {
	*runtime

	stdout *bytes.Buffer
	stderr *bytes.Buffer
}

func newTestRuntime() testRuntime {
	var stdout, stderr bytes.Buffer

	shared := &cliapp.Runtime{
		Program: "frz",
		Stdout:  &stdout,
		Stderr:  &stderr,
		Stdin:   strings.NewReader(""),
		Getenv:  func(string) string { return "" },
	}
	rt := newRuntime(shared, withAsker(&scriptedAsker{}))

	return testRuntime{runtime: rt, stdout: &stdout, stderr: &stderr}
}

// runFrz runs frz in-process with the arguments.
func runFrz(t *testing.T, args ...string) result {
	t.Helper()

	return runFrzAsking(t, &scriptedAsker{}, args...)
}

// runFrzAsking runs frz in-process, and answers its questions with asker.
func runFrzAsking(t *testing.T, asker *scriptedAsker, args ...string) result {
	t.Helper()

	rt := newTestRuntime()
	rt.asker = asker
	status := run(t.Context(), args, rt.runtime)

	return result{stdout: rt.stdout.String(), stderr: rt.stderr.String(), status: status}
}
