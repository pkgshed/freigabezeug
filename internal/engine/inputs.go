package engine

import "slices"

// Input names an input of the engine contract: a value that frz hands to
// the engine for one release, besides the bump override. An engine takes
// an input or it doesn't, see [Capabilities].
type Input string

// The inputs that the engine contract defines.
const (
	// InputDate names the date of the release, such as for a backfill.
	InputDate Input = "date"
	// InputForce applies a bump override below the bump that the changes
	// need.
	InputForce Input = "force"
)

// knownInputs lists the inputs in the order of the engine contract, which
// is the order in which frz passes them.
var knownInputs = []Input{InputDate, InputForce}

// Inputs hold the values of the inputs of one release. The zero value
// hands the engine none.
type Inputs struct {
	// Date is the date of the release. Nil leaves the date to the engine.
	Date *Date
	// Force applies a bump override even when it is below the bump that
	// the changes need. Without an override, it has no effect.
	Force bool
}

// Names lists the inputs that are set, in the order of the contract.
func (i Inputs) Names() []Input {
	var names []Input
	if i.Date != nil {
		names = append(names, InputDate)
	}

	if i.Force {
		names = append(names, InputForce)
	}

	return names
}

// Request is what a release is asked with: an optional bump override, and
// the inputs. Plan and Write take the same request, so that a write yields
// the release that its plan showed.
type Request struct {
	Override Override
	Inputs   Inputs
}

// Capabilities say what an engine supports beyond its operations.
type Capabilities struct {
	// Inputs are the inputs that the engine takes, in the order of the
	// contract.
	Inputs []Input
}

// NewCapabilities builds the capabilities of an engine from the names of
// the inputs that it advertises. Names that frz doesn't know stay out, so
// that an engine can take inputs that the contract doesn't define yet.
func NewCapabilities(inputNames []string) Capabilities {
	var inputs []Input
	for _, known := range knownInputs {
		if slices.Contains(inputNames, string(known)) {
			inputs = append(inputs, known)
		}
	}

	return Capabilities{Inputs: inputs}
}

// Takes reports whether the engine takes input.
func (c Capabilities) Takes(input Input) bool {
	return slices.Contains(c.Inputs, input)
}
