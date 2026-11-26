package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// jsonToken matches the parts of JSON that a terminal shows in colour: a
// string, with the colon of a key, and null.
var jsonToken = regexp.MustCompile(`"(?:[^"\\]|\\.)*"(\s*:)?|\bnull\b`)

// paintJSON paints the keys of indented JSON like literals, and nulls
// faint, as they recede.
func paintJSON(paint palette, text string) string {
	return jsonToken.ReplaceAllStringFunc(text, func(token string) string {
		switch {
		case token == "null":
			return paint.muted(token)
		case strings.HasSuffix(token, ":"):
			key := strings.TrimRight(strings.TrimSuffix(token, ":"), " \t")

			return paint.literal(key) + ":"
		}

		return token
	})
}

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

// writeJSON prints encoded JSON on stdout. Without a terminal, the value
// is compact and plain, which is the form for programs. On a terminal, it
// is indented, and coloured unless NO_COLOR is set.
func (rt *runtime) writeJSON(compact []byte) error {
	text := string(compact)
	if rt.stdoutIsTerminal {
		var indented bytes.Buffer
		if err := json.Indent(&indented, compact, "", "  "); err != nil {
			return fmt.Errorf("indent output: %w", err)
		}

		text = paintJSON(rt.palette(), indented.String())
	}

	if _, err := io.WriteString(rt.stdout, text); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	return nil
}
