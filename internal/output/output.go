// Package output prints the results of frz, as text for people or as one
// JSON value for programs.
//
// The rules match wandelzeug. Without a terminal, JSON is compact and text
// has no colours. On a terminal, JSON is indented, and text is coloured
// unless NO_COLOR is set.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

const (
	ansiBold  = "\x1b[1m"
	ansiReset = "\x1b[0m"
)

// Printer prints to stdout.
type Printer struct {
	w        io.Writer
	json     bool
	terminal bool
	color    bool
}

// Options describe where a printer prints.
type Options struct {
	// JSON selects one JSON value instead of text.
	JSON bool
	// Terminal tells whether the writer is a terminal.
	Terminal bool
	// NoColor turns colours off, as the NO_COLOR variable does.
	NoColor bool
}

// New returns a printer that writes to w.
func New(w io.Writer, opts Options) Printer {
	return Printer{
		w:        w,
		json:     opts.JSON,
		terminal: opts.Terminal,
		color:    opts.Terminal && !opts.NoColor,
	}
}

// JSONMode reports whether the printer prints JSON.
func (p Printer) JSONMode() bool {
	return p.json
}

// Value prints v as JSON.
func (p Printer) Value(v any) error {
	var buf bytes.Buffer

	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return fmt.Errorf("encode output: %w", err)
	}

	return p.JSON(buf.Bytes())
}

// JSON prints compact JSON, indented on a terminal.
func (p Printer) JSON(compact []byte) error {
	data := compact
	if p.terminal {
		var indented bytes.Buffer
		if err := json.Indent(&indented, compact, "", "  "); err != nil {
			return fmt.Errorf("indent output: %w", err)
		}

		data = indented.Bytes()
	}

	if _, err := p.w.Write(data); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	return nil
}

// Text prints text as it is.
func (p Printer) Text(text string) error {
	if _, err := io.WriteString(p.w, text); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	return nil
}

// Strong marks text as important, in bold when colours are on.
func (p Printer) Strong(text string) string {
	if !p.color {
		return text
	}

	return ansiBold + text + ansiReset
}

// IsTerminal reports whether f is a terminal.
func IsTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

// NoColor reports whether the NO_COLOR variable asks for no colours: it
// does when it is set and not empty.
func NoColor() bool {
	return os.Getenv("NO_COLOR") != ""
}
