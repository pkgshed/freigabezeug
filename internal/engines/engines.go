// Package engines knows the engines that frz can use, and opens the one that
// a configuration selects.
package engines

import (
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
)

// wandelzeugCommand is the executable of wandelzeug, which speaks the
// engine contract.
var wandelzeugCommand = []string{"wlz"}

// UnavailableError reports a known engine that this frz can't use yet, such
// as git-cliff before frz has an adapter for it.
type UnavailableError struct {
	Name config.EngineName
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("engine %s is not available yet", e.Name)
}

// Help says what to use meanwhile.
func (*UnavailableError) Help() string {
	return "use engine.command or engine.operations with an engine that speaks the engine contract"
}

// UnknownSpecError reports an engine setting that this package doesn't
// know, which only a change of the config package can cause.
type UnknownSpecError struct {
	Spec config.EngineSpec
}

func (e *UnknownSpecError) Error() string {
	return fmt.Sprintf("open engine: unknown engine setting %T", e.Spec)
}

// Open returns the engine that spec selects, which runs its commands in
// root, the project root.
func Open(spec config.EngineSpec, root string, runner contract.Runner) (engine.Engine, error) {
	switch spec := spec.(type) {
	case config.NamedEngine:
		return openNamed(spec.Name, root, runner)
	case config.CommandEngine:
		return contract.New(contract.Prefixed(spec.Command), root, runner), nil
	case config.OperationsEngine:
		return contract.New(contract.Templated(spec.Operations, root), root, runner), nil
	default:
		return nil, &UnknownSpecError{Spec: spec}
	}
}

func openNamed(name config.EngineName, root string, runner contract.Runner) (engine.Engine, error) {
	switch name {
	case config.EngineWandelzeug:
		return contract.New(contract.Prefixed(wandelzeugCommand), root, runner), nil
	case config.EngineGitCliff:
		return nil, &UnavailableError{Name: name}
	default:
		return nil, &config.UnknownEngineError{Name: string(name), Known: config.KnownEngines()}
	}
}
