package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const (
	ansiBold  = "\x1b[1m"
	ansiReset = "\x1b[0m"
)

// printJSON prints one JSON value on stdout and nothing else.
func (rt *runtime) printJSON(value any) error {
	var encoded bytes.Buffer

	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("encode output: %w", err)
	}

	return rt.writeJSON(encoded.Bytes())
}

// writeJSON prints compact JSON on stdout. Without a terminal, it stays
// compact, which is the form for programs. On a terminal, it is indented.
func (rt *runtime) writeJSON(compact []byte) error {
	data := compact
	if rt.stdoutIsTerminal {
		var indented bytes.Buffer
		if err := json.Indent(&indented, compact, "", "  "); err != nil {
			return fmt.Errorf("indent output: %w", err)
		}

		data = indented.Bytes()
	}

	if _, err := rt.stdout.Write(data); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	return nil
}

// printText prints text on stdout as it is.
func (rt *runtime) printText(text string) error {
	if _, err := io.WriteString(rt.stdout, text); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	return nil
}

// strong marks text as important: in bold on a terminal, unless NO_COLOR is
// set.
func (rt *runtime) strong(text string) string {
	if !rt.stdoutIsTerminal || rt.noColor() {
		return text
	}

	return ansiBold + text + ansiReset
}
