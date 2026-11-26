package taghelper

import (
	"context"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/template"
)

// Values describe the release that a tag helper command handles.
type Values struct {
	Version engine.Version
	Tag     engine.Tag
	// Date is the release date, or nil when the engine reports none.
	Date *engine.Date
	// Bump is nil for a baseline, which the engine didn't release.
	Bump *engine.Bump
	// Previous is nil before the first release.
	Previous *engine.Release
}

// Tagging holds the values that only create sees.
type Tagging struct {
	Message     string
	MessageFile string
	Commit      string
}

// Runner runs a command attached to the terminal of the user, so that
// signing prompts reach them.
type Runner interface {
	Attach(ctx context.Context, inv process.Invocation, stdio process.Stdio) (int, error)
}

// Tagger runs the commands of a tag helper in the root of a project.
type Tagger struct {
	Helper Helper
	// Root is the project root, where the commands run. It is also the
	// value of root.
	Root   string
	Runner Runner
	Stdio  process.Stdio
}

// HelperError reports a tag helper command that failed. Its output went to
// the user as it ran.
type HelperError struct {
	Step     Step
	Argv     []string
	ExitCode int
}

func (e *HelperError) Error() string {
	return fmt.Sprintf("tag helper %s: exit status %d: %s", e.Step, e.ExitCode, process.Quote(e.Argv))
}

// Check runs the check command, if there is one.
func (t Tagger) Check(ctx context.Context, values Values) error {
	if t.Helper.check == nil {
		return nil
	}

	return t.run(ctx, StepCheck, *t.Helper.check, t.releaseValues(values))
}

// Create runs the create command.
func (t Tagger) Create(ctx context.Context, values Values, tagging Tagging) error {
	return t.run(ctx, StepCreate, t.Helper.create, t.taggingValues(values, tagging))
}

// CreateCommand renders the create command without running it, so that a
// report can show the command that would tag the release.
func (t Tagger) CreateCommand(values Values, tagging Tagging) ([]string, error) {
	return renderArgv(StepCreate, t.Helper.create, t.taggingValues(values, tagging))
}

func (t Tagger) run(ctx context.Context, step Step, cmd command, values template.Values) error {
	argv, err := renderArgv(step, cmd, values)
	if err != nil {
		return err
	}

	env, err := t.renderEnv(values)
	if err != nil {
		return err
	}

	inv := process.Invocation{Dir: t.Root, Argv: argv, Env: env}
	code, err := t.Runner.Attach(ctx, inv, t.Stdio)
	if err != nil {
		return fmt.Errorf("tag helper %s: %w", step, err)
	}

	if code != 0 {
		return &HelperError{Step: step, Argv: argv, ExitCode: code}
	}

	return nil
}

func renderArgv(step Step, cmd command, values template.Values) ([]string, error) {
	argv := make([]string, len(cmd.argv))
	for i, arg := range cmd.argv {
		rendered, err := arg.Render(values)
		if err != nil {
			return nil, fmt.Errorf("render tag helper %s: %w", step, err)
		}

		argv[i] = rendered
	}

	return argv, nil
}

func (t Tagger) renderEnv(values template.Values) ([]string, error) {
	env := make([]string, len(t.Helper.env))
	for i, v := range t.Helper.env {
		rendered, err := v.value.Render(values)
		if err != nil {
			return nil, fmt.Errorf("render tag helper env %s: %w", v.name, err)
		}

		env[i] = v.name + "=" + rendered
	}

	return env, nil
}

// releaseValues sets the values that every command sees. A value without
// an entry stays unset, so that a template that names it fails.
func (t Tagger) releaseValues(values Values) template.Values {
	rendered := template.Values{
		ValueVersion: string(values.Version),
		ValueTag:     string(values.Tag),
		ValueRoot:    t.Root,
	}

	if values.Date != nil {
		rendered[ValueDate] = string(*values.Date)
	}

	if values.Bump != nil {
		rendered[ValueBump] = string(*values.Bump)
	}

	if values.Previous != nil {
		rendered[ValuePreviousVersion] = string(values.Previous.Version)
		rendered[ValuePreviousTag] = string(values.Previous.Tag)
	}

	return rendered
}

func (t Tagger) taggingValues(values Values, tagging Tagging) template.Values {
	rendered := t.releaseValues(values)
	rendered[ValueMessage] = tagging.Message
	rendered[ValueMessageFile] = tagging.MessageFile
	rendered[ValueCommit] = tagging.Commit

	return rendered
}
