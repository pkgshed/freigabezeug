package process

import "strings"

// Quote renders argv as a line that a POSIX shell runs as the same command.
// Error messages use it to show a command that the user can copy and paste.
func Quote(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = quoteArg(arg)
	}

	return strings.Join(quoted, " ")
}

// quoteArg leaves arguments of plain characters alone and wraps the others in
// single quotes, inside which a shell interprets nothing.
func quoteArg(arg string) string {
	if arg != "" && strings.Trim(arg, plainChars) == "" {
		return arg
	}

	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

const plainChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789" +
	"-_./:=,+@%^"
