package main

import (
	"regexp"

	"github.com/pkgshed/freigabezeug/internal/terminal"
)

// palette paints the reports of the commands on standard output. Its
// colours follow wlz, whose colours follow the help, which kong-help
// paints: what one types, such as a tag or a commit, is cyan. A verb tells
// at a glance what happened: green for something new or done, yellow for a
// change, and faint where nothing changed. Numbers, versions among them,
// are red. Without a terminal, the palette leaves the text plain.
type palette struct {
	painter terminal.Painter
}

func (rt *runtime) palette() palette {
	return palette{painter: rt.painter}
}

// errorPalette paints errors and notes on stderr.
func (rt *runtime) errorPalette() palette {
	return palette{painter: rt.stderrPainter}
}

// success paints a verb for something new or done, such as created.
func (p palette) success(verb string) string {
	return p.painter.Paint(verb, terminal.Bold, terminal.Green)
}

// change paints a verb for a change to something that exists, such as wrote.
func (p palette) change(verb string) string {
	return p.painter.Paint(verb, terminal.Bold, terminal.Yellow)
}

// muted paints what recedes, such as a verb where nothing changed.
func (p palette) muted(text string) string {
	return p.painter.Paint(text, terminal.Faint)
}

// literal paints what one could type, such as a tag, a commit, or a path.
func (p palette) literal(text string) string {
	return p.painter.Paint(text, terminal.Cyan)
}

// number paints a number or a version.
func (p palette) number(text string) string {
	return p.painter.Paint(text, terminal.Red)
}

// errorLabel paints the label in front of an error.
func (p palette) errorLabel(label string) string {
	return p.painter.Paint(label, terminal.Bold, terminal.Red)
}

// noteLabel paints the label in front of a note on stderr.
func (p palette) noteLabel(label string) string {
	return p.painter.Paint(label, terminal.Bold, terminal.Green)
}

// helpLabel paints the label in front of help on how to fix an error.
func (p palette) helpLabel(label string) string {
	return p.painter.Paint(label, terminal.Bold, terminal.Cyan)
}

// quotedCommand matches a command of frz, wlz, or git in double quotes, as
// messages quote commands, such as "frz plan".
var quotedCommand = regexp.MustCompile(`"(?:frz|wlz|git)(?: [^"]*)?"`)

// commands paints the commands that a message quotes, as the help paints
// commands, and keeps their quotes.
func (p palette) commands(message string) string {
	return quotedCommand.ReplaceAllStringFunc(message, func(quoted string) string {
		return `"` + p.literal(quoted[1:len(quoted)-1]) + `"`
	})
}
