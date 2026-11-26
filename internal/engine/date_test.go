package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

func TestParseDate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text    string
		want    engine.Date
		wantErr bool
	}{
		{text: "2026-11-26", want: "2026-11-26"},
		{text: "2028-02-29", want: "2028-02-29"},
		{text: "2026-02-29", wantErr: true},
		{text: "2026-13-01", wantErr: true},
		{text: "2026-1-5", wantErr: true},
		{text: "26.11.2026", wantErr: true},
		{text: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()

			// Act
			got, err := engine.ParseDate(tt.text)

			// Assert
			if tt.wantErr {
				assert.Equal(t, &engine.InvalidDateError{Text: tt.text}, err)

				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
