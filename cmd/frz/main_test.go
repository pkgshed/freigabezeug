package main

import (
	"os"
	"testing"
)

// runAsFrz makes the test binary act as frz when a test starts it with
// this variable, so the questions run in a real pseudo-terminal.
const runAsFrz = "FRZ_TEST_RUN_AS_FRZ"

func TestMain(m *testing.M) {
	if os.Getenv(runAsFrz) == "1" {
		main()
	}

	os.Exit(m.Run())
}
