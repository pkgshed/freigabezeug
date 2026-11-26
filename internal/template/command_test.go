package template_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/template"
)

var commandValues = []template.Name{"version", "tag"}

func TestCommandRender(t *testing.T) {
	t.Parallel()

	// Arrange
	cmd, err := template.ParseCommand([]string{"echo", "release {{version}}", "{{ tag }}"}, commandValues)
	require.NoError(t, err)

	// Act
	argv, err := cmd.Render(template.Values{"version": "1.2.0", "tag": "v1.2.0"})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"echo", "release 1.2.0", "v1.2.0"}, argv)
}

func TestCommandRenderUnsetValue(t *testing.T) {
	t.Parallel()

	// Arrange
	cmd, err := template.ParseCommand([]string{"echo", "{{tag}}"}, commandValues)
	require.NoError(t, err)

	// Act
	argv, err := cmd.Render(template.Values{"version": "1.2.0"})

	// Assert
	assert.Nil(t, argv)
	assert.Equal(t, &template.UnsetValueError{Name: "tag"}, err)
}

func TestParseCommandRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		argv    []string
		wantErr string
	}{
		{
			name:    "no argv",
			argv:    nil,
			wantErr: "want a program and its arguments",
		},
		{
			name:    "an empty argv",
			argv:    []string{},
			wantErr: "want a program and its arguments",
		},
		{
			name:    "an unknown value",
			argv:    []string{"echo", "{{commit}}"},
			wantErr: "unknown value commit, want one of version, tag",
		},
		{
			name:    "a broken template",
			argv:    []string{"echo", "{{tag"},
			wantErr: `parse template "{{tag" at offset 0: missing }}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Act
			_, err := template.ParseCommand(tt.argv, commandValues)

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestParseKnownNamesTheKnownValues(t *testing.T) {
	t.Parallel()

	// Act
	_, err := template.ParseKnown("{{version}} {{commit}}", commandValues)

	// Assert
	want := &template.UnknownValueError{Name: "commit", Known: commandValues}
	assert.Equal(t, want, err)
}
