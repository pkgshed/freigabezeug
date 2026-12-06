package main

// engineCmd reserves "frz engine OP", which will expose the builtin engines
// through the engine contract for other consumers.
type engineCmd struct {
	Args []string `arg:"" optional:"" passthrough:""`
}

// reservedCommandError reports a command that is reserved for later.
type reservedCommandError struct {
	command string
}

func (e *reservedCommandError) Error() string {
	return `"frz ` + e.command + `" is reserved for exposing builtin engines ` +
		"through the engine contract and isn't available yet"
}

func (*engineCmd) Run() error {
	return &reservedCommandError{command: "engine"}
}
