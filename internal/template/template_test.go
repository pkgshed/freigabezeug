package template_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pkgshed/freigabezeug/internal/template"
)

func TestRender(t *testing.T) {
	t.Parallel()

	values := template.Values{
		"tag":     "v1.2.0",
		"version": "1.2.0",
		"empty":   "",
	}

	tests := []struct {
		name   string
		source string
		want   string
	}{
		{name: "plain text", source: "--annotate", want: "--annotate"},
		{name: "a value", source: "{{tag}}", want: "v1.2.0"},
		{name: "a value with spaces", source: "{{ tag }}", want: "v1.2.0"},
		{
			name:   "values inside text",
			source: "release {{version}} as {{tag}}.",
			want:   "release 1.2.0 as v1.2.0.",
		},
		{name: "an empty value", source: "[{{empty}}]", want: "[]"},
		{name: "an empty template", source: "", want: ""},
		{name: "closing braces alone", source: "a }} b", want: "a }} b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			tmpl, err := template.Parse(tt.source)
			require.NoError(t, err)

			// Act
			got, err := tmpl.Render(values)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.source, tmpl.String())
		})
	}
}

func TestRenderUnsetValue(t *testing.T) {
	t.Parallel()

	// Arrange
	tmpl, err := template.Parse("{{tag}} {{bump}}")
	require.NoError(t, err)

	// Act
	got, err := tmpl.Render(template.Values{"tag": "v1.0.0"})

	// Assert
	assert.Equal(t, &template.UnsetValueError{Name: "bump"}, err)
	assert.Empty(t, got)
}

func TestParseSyntaxErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		source string
		want   *template.SyntaxError
	}{
		{
			source: "{{tag",
			want:   &template.SyntaxError{Source: "{{tag", Offset: 0, Reason: "missing }}"},
		},
		{
			source: "v{{}}",
			want: &template.SyntaxError{
				Source: "v{{}}",
				Offset: 1,
				Reason: `invalid value name "": want a letter followed by letters and digits`,
			},
		},
		{
			source: "{{tag}}-{{#kinds}}",
			want: &template.SyntaxError{
				Source: "{{tag}}-{{#kinds}}",
				Offset: 8,
				Reason: `invalid value name "#kinds": want a letter followed by letters and digits`,
			},
		},
		{
			source: "{{{tag}}}",
			want: &template.SyntaxError{
				Source: "{{{tag}}}",
				Offset: 0,
				Reason: `invalid value name "{tag": want a letter followed by letters and digits`,
			},
		},
		{
			source: "{{2fa}}",
			want: &template.SyntaxError{
				Source: "{{2fa}}",
				Offset: 0,
				Reason: `invalid value name "2fa": want a letter followed by letters and digits`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.source, func(t *testing.T) {
			t.Parallel()

			// Act
			_, err := template.Parse(tt.source)

			// Assert
			assert.Equal(t, tt.want, err)
		})
	}
}

func TestNames(t *testing.T) {
	t.Parallel()

	// Arrange
	tmpl, err := template.Parse("{{tag}} {{commit}} {{tag}} {{version2}}")
	require.NoError(t, err)

	// Act
	got := tmpl.Names()

	// Assert
	assert.Equal(t, []template.Name{"tag", "commit", "version2"}, got)
}
