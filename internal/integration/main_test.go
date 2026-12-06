//go:build integration

// Package integration runs frz in temporary git repositories against the
// fake engine in testdata/fake-engine, a minimal engine that speaks the engine
// contract. The tests need python3 on PATH for it, and fail rather than
// skip without it. They don't need wlz: the conformance tests can run the
// contract against wlz instead of the fake engine, see conformance_test.go.
package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// frzBinary is the frz that TestMain builds for the tests.
var frzBinary string

// fakeEngineDir is the absolute path of the directory that holds the fake
// engine, which the projects put first on their PATH.
var fakeEngineDir string

// fakeEngine is the absolute path of the fake engine, for the tests that
// run it themselves. exec looks a program up on the PATH of the test, not
// on the PATH of the project.
func fakeEngine() string {
	return filepath.Join(fakeEngineDir, "fake-engine")
}

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	if _, err := exec.LookPath("python3"); err != nil {
		fmt.Fprintln(os.Stderr, "integration tests need python3 on PATH for the fake engine: "+
			"install Python 3, and run them again")

		return 1
	}

	engineDir, err := filepath.Abs(filepath.Join("testdata", "fake-engine", "bin"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "find the fake engine: %v\n", err)

		return 1
	}

	fakeEngineDir = engineDir

	dir, err := os.MkdirTemp("", "frz-integration-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create directory for frz: %v\n", err)

		return 1
	}

	defer func() { _ = os.RemoveAll(dir) }()

	frzBinary = filepath.Join(dir, "frz")

	build := exec.Command("go", "build", "-o", frzBinary, "github.com/pkgshed/freigabezeug/cmd/frz")
	build.Stdout = os.Stderr
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "build frz: %v\n", err)

		return 1
	}

	return m.Run()
}
