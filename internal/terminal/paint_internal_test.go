package terminal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaintGivesTextItsAttributesWhenActive(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		painter    Painter
		text       string
		attributes []Attribute
		want       string
	}{
		{
			name:       "one attribute",
			painter:    ActivePainter(),
			text:       "kept",
			attributes: []Attribute{Faint},
			want:       "\x1b[2mkept\x1b[0m",
		},
		{
			name:       "several attributes",
			painter:    ActivePainter(),
			text:       "created",
			attributes: []Attribute{Bold, Green},
			want:       "\x1b[1;32mcreated\x1b[0m",
		},
		{name: "no attributes", painter: ActivePainter(), text: "plain", want: "plain"},
		{name: "empty text", painter: ActivePainter(), text: "", attributes: []Attribute{Cyan}, want: ""},
		{
			name:       "zero painter",
			painter:    Painter{},
			text:       "created",
			attributes: []Attribute{Bold, Green},
			want:       "created",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			got := tt.painter.Paint(tt.text, tt.attributes...)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPaintingFollowsNoColorAndDumbTerminals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "no variables", env: map[string]string{}, want: true},
		{name: "a colour terminal", env: map[string]string{"TERM": "xterm-256color"}, want: true},
		{name: "an empty NO_COLOR", env: map[string]string{"NO_COLOR": ""}, want: true},
		{name: "NO_COLOR", env: map[string]string{"NO_COLOR": "1"}, want: false},
		{name: "a dumb terminal", env: map[string]string{"TERM": "dumb"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			getenv := func(name string) string { return tt.env[name] }

			// Act
			got := paintingAllowed(getenv)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPainterForAFileThatIsNoTerminalPaintsNothing(t *testing.T) {
	t.Parallel()

	// Arrange
	file, err := os.Create(filepath.Join(t.TempDir(), "output"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	allowAll := func(string) string { return "" }

	// Act
	got := PainterFor(file, allowAll)

	// Assert
	assert.Equal(t, Painter{}, got)
	assert.False(t, got.Active())
}
