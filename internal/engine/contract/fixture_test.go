package contract_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
	"github.com/pkgshed/freigabezeug/internal/process"
)

// The state tokens in the recorded fixtures. They change with the version
// of wlz that recorded them.
const (
	stateEmpty   = "wlz1:L63ytS36Ce2s-JrSDs7fl8eBweUrIKD-xi2XFtPrDxY"
	stateFirst   = "wlz1:s18rVKGapL-29bm_pScJhgDgHS0SSLaclo_4z9kr28A"
	stateNothing = "wlz1:AIFe9jvuRZyBHdrP8lkAv_QKUQgZX_3amGgK-dixuq8"
	statePatch   = "wlz1:75pZEi-f-4oRuP0-A1jh8deHGcQcDHc52dVOd5X5H7A"
)

// recordedOn is the day that the fixtures were recorded, which wlz gives
// the releases that it plans or writes without a date of their own.
const recordedOn = engine.Date("2026-11-26")

const projectDir = "/project"

// fixture is a command of the engine and what it answered.
type fixture struct {
	args   []string
	result process.Result
}

func loadFixture(t *testing.T, name string) fixture {
	t.Helper()

	dir := filepath.Join("testdata", name)
	read := func(file string) []byte {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(dir, file))
		require.NoError(t, err)

		return data
	}

	exitCode, err := strconv.Atoi(strings.TrimSpace(string(read("exit"))))
	require.NoError(t, err)

	return fixture{
		args: strings.Split(strings.TrimSuffix(string(read("args")), "\n"), "\n"),
		result: process.Result{
			Stdout:   read("stdout"),
			Stderr:   read("stderr"),
			ExitCode: exitCode,
		},
	}
}

func (f fixture) stderr() string {
	return string(f.result.Stderr)
}

// replay answers every command with the result of a fixture and records the
// commands it got.
type replay struct {
	result process.Result
	got    []process.Invocation
}

func (r *replay) Capture(_ context.Context, inv process.Invocation) (process.Result, error) {
	r.got = append(r.got, inv)

	return r.result, nil
}

// replayFixture returns a client for wlz that replays the named fixture.
func replayFixture(t *testing.T, name string) (*contract.Client, *replay, fixture) {
	t.Helper()

	fx := loadFixture(t, name)
	runner := &replay{result: fx.result}

	return contract.New(contract.Prefixed([]string{"wlz"}), projectDir, runner), runner, fx
}

// assertRan checks that the client ran exactly the command of the fixture.
func assertRan(t *testing.T, runner *replay, fx fixture) {
	t.Helper()

	want := []process.Invocation{{
		Dir:  projectDir,
		Argv: append([]string{"wlz"}, fx.args...),
	}}
	assert.Equal(t, want, runner.got)
}
