//go:build integration

// Package integration runs frz against the real wlz on PATH, in temporary
// git repositories. The tests fail, rather than skip, when wlz is missing.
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

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	if _, err := exec.LookPath("wlz"); err != nil {
		fmt.Fprintln(os.Stderr, "integration tests need wlz on PATH: "+
			"install wandelzeug, which provides wlz, and run them again")

		return 1
	}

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
