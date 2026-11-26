package main

import (
	"bytes"
	"strings"
	"testing"
)

// result is what a run of frz printed, and its exit status.
type result struct {
	stdout string
	stderr string
	status int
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

	rt := &runtime{
		stdout: &stdout,
		stderr: &stderr,
		stdin:  strings.NewReader(""),
		getenv: func(string) string { return "" },
	}

	return testRuntime{runtime: rt, stdout: &stdout, stderr: &stderr}
}

// runFrz runs frz in-process with the arguments.
func runFrz(t *testing.T, args ...string) result {
	t.Helper()

	rt := newTestRuntime()
	status := run(t.Context(), args, rt.runtime)

	return result{stdout: rt.stdout.String(), stderr: rt.stderr.String(), status: status}
}
