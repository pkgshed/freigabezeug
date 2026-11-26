// Package template renders the arguments of configured commands.
//
// A template is text with values in double braces, such as "{{tag}}" or
// "{{ tag }}". There are no sections, partials, or escapes, so a template
// shows everything it does at a glance. Rendering fails for a value that
// isn't set, instead of rendering it as an empty string.
package template

import (
	"fmt"
	"strings"
)

const (
	openDelim  = "{{"
	closeDelim = "}}"
)

// Name names a value, such as "tag".
type Name string

// Values holds the values for rendering. A name without an entry is unset.
type Values map[Name]string

// Template is parsed template text.
type Template struct {
	source string
	parts  []part
}

// part is either literal text or the name of a value.
type part struct {
	text    string
	isValue bool
}

// SyntaxError reports template text that doesn't parse.
type SyntaxError struct {
	Source string
	Offset int
	Reason string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("parse template %q at offset %d: %s", e.Source, e.Offset, e.Reason)
}

// UnsetValueError reports a template that names a value without an entry.
type UnsetValueError struct {
	Name Name
}

func (e *UnsetValueError) Error() string {
	return fmt.Sprintf("value %s is not set", e.Name)
}

// Parse parses template text.
func Parse(source string) (Template, error) {
	var parts []part

	rest, offset := source, 0
	for rest != "" {
		start := strings.Index(rest, openDelim)
		if start < 0 {
			parts = append(parts, part{text: rest})

			break
		}

		if start > 0 {
			parts = append(parts, part{text: rest[:start]})
		}

		name, length, err := parseValue(source, rest[start:], offset+start)
		if err != nil {
			return Template{}, err
		}

		parts = append(parts, part{text: string(name), isValue: true})
		rest = rest[start+length:]
		offset += start + length
	}

	return Template{source: source, parts: parts}, nil
}

// parseValue parses the value at the start of text, such as "{{ tag }}",
// and returns its name and the length of its text.
func parseValue(source, text string, offset int) (Name, int, error) {
	end := strings.Index(text, closeDelim)
	if end < 0 {
		return "", 0, &SyntaxError{Source: source, Offset: offset, Reason: "missing }}"}
	}

	name := strings.TrimSpace(text[len(openDelim):end])
	if !isName(name) {
		reason := fmt.Sprintf("invalid value name %q: want a letter followed by letters and digits", name)

		return "", 0, &SyntaxError{Source: source, Offset: offset, Reason: reason}
	}

	return Name(name), end + len(closeDelim), nil
}

func isName(text string) bool {
	if text == "" {
		return false
	}

	for i, r := range text {
		isLetter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		isDigit := r >= '0' && r <= '9'
		if !isLetter && (i == 0 || !isDigit) {
			return false
		}
	}

	return true
}

// Names returns the names of the values in the template, in order of
// appearance and without repeats.
func (t Template) Names() []Name {
	var names []Name

	seen := make(map[Name]bool)
	for _, p := range t.parts {
		name := Name(p.text)
		if !p.isValue || seen[name] {
			continue
		}

		seen[name] = true
		names = append(names, name)
	}

	return names
}

// Render replaces each value in the template with its entry in values.
func (t Template) Render(values Values) (string, error) {
	var rendered strings.Builder

	for _, p := range t.parts {
		if !p.isValue {
			rendered.WriteString(p.text)

			continue
		}

		value, ok := values[Name(p.text)]
		if !ok {
			return "", &UnsetValueError{Name: Name(p.text)}
		}

		rendered.WriteString(value)
	}

	return rendered.String(), nil
}

// String returns the template text as it was parsed.
func (t Template) String() string {
	return t.source
}
