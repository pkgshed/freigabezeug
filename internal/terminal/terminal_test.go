package terminal_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/terminal"
)

func TestIsTerminalRejectsFilesThatAreNoTerminal(t *testing.T) {
	t.Parallel()

	regular, err := os.Create(filepath.Join(t.TempDir(), "file"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = regular.Close() })

	devNull, err := os.Open(os.DevNull)
	require.NoError(t, err)
	t.Cleanup(func() { _ = devNull.Close() })

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})

	tests := []struct {
		name string
		file *os.File
	}{
		{name: "a regular file", file: regular},
		{name: "the null device, a character device", file: devNull},
		{name: "a pipe", file: reader},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got := terminal.IsTerminal(tt.file)

			// Assert
			assert.False(t, got)
		})
	}
}
