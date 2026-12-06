// Package setup creates the configuration of freigabezeug for a project, as
// "frz setup" does.
//
// The package decides nothing on its own: the caller picks the engine and
// the tag helper, and the package writes them into a new
// .changes/freigabezeug.yaml. It never replaces an existing configuration.
package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// wandelzeugConfig is the configuration of wandelzeug. A project that has
// it uses wandelzeug as its engine.
var wandelzeugConfig = filepath.Join(".changes", "wandelzeug.yaml")

// Choices are the settings of a new configuration.
type Choices struct {
	// Engine is a known engine by name, or an executable that speaks the
	// engine contract. setup writes no command per operation, which the
	// docs leave to a configuration written by hand.
	Engine config.EngineSpec
	// TagHelper is the preset of the tag helper. The git preset writes no
	// tagHelper setting, because frz uses it by default.
	TagHelper taghelper.Preset
}

// ExistsError reports a project that has a configuration already.
type ExistsError struct {
	Path string
}

func (e *ExistsError) Error() string {
	return fmt.Sprintf("setup: %s exists already", e.Path)
}

// Help says how to set up again.
func (*ExistsError) Help() string {
	return "edit the configuration, or remove it to set up again"
}

var errRoundTrip = errors.New("the rendered configuration reads back with another engine")

// UnsupportedEngineError reports an engine setting that setup doesn't
// write, such as a command per operation.
type UnsupportedEngineError struct {
	Spec config.EngineSpec
}

func (e *UnsupportedEngineError) Error() string {
	return fmt.Sprintf("setup: can't write the engine setting %T", e.Spec)
}

// UsesWandelzeug reports whether the project in root has a configuration
// of wandelzeug.
func UsesWandelzeug(root string) (bool, error) {
	info, err := os.Stat(filepath.Join(root, wandelzeugConfig))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("look for the configuration of wandelzeug: %w", err)
	default:
		return !info.IsDir(), nil
	}
}

// RefuseExisting fails with an [ExistsError] when root has a configuration
// already, so that setup can refuse before it asks anything.
func RefuseExisting(root string) error {
	path := filepath.Join(root, config.RelativePath)

	_, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("look for the configuration: %w", err)
	default:
		return &ExistsError{Path: path}
	}
}

// Write creates the configuration in root and returns its path. It creates
// the .changes directory when needed and never replaces an existing file.
func Write(root string, choices Choices) (string, error) {
	data, err := Render(choices)
	if err != nil {
		return "", err
	}

	path := filepath.Join(root, config.RelativePath)
	//nolint:gosec // The .changes directory is shared and readable, as wandelzeug creates it.
	if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o755); mkdirErr != nil {
		return "", fmt.Errorf("create the changes directory: %w", mkdirErr)
	}

	//nolint:gosec // The configuration is committed and readable.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return "", &ExistsError{Path: path}
	}

	if err != nil {
		return "", fmt.Errorf("create configuration: %w", err)
	}

	if err := writeAndClose(file, data); err != nil {
		_ = os.Remove(path)

		return "", fmt.Errorf("write configuration: %w", err)
	}

	return path, nil
}

func writeAndClose(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		_ = file.Close()

		return err
	}

	return file.Close()
}

// Render renders the configuration of choices as commented YAML. It reads
// the result back, so that it never returns a configuration that frz
// rejects or reads differently.
func Render(choices Choices) ([]byte, error) {
	var text strings.Builder

	engine, err := renderEngine(choices.Engine)
	if err != nil {
		return nil, err
	}

	text.WriteString(header)
	text.WriteString(engine)
	text.WriteString(tagHelperComment)

	if choices.TagHelper.Name != taghelper.PresetGit {
		text.WriteString("tagHelper:\n")
		if choices.TagHelper.Check != nil {
			fmt.Fprintf(&text, "  check: %s\n", flowList(choices.TagHelper.Check))
		}

		fmt.Fprintf(&text, "  create: %s\n", flowList(choices.TagHelper.Create))
	}

	data := []byte(text.String())

	parsed, err := config.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("render configuration: %w", err)
	}

	if !sameEngine(parsed.Engine, choices.Engine) {
		return nil, fmt.Errorf("render configuration: %w", errRoundTrip)
	}

	return data, nil
}

// renderEngine renders the engine setting of a known engine or of an
// executable that speaks the engine contract.
func renderEngine(spec config.EngineSpec) (string, error) {
	switch spec := spec.(type) {
	case config.NamedEngine:
		return fmt.Sprintf("engine:\n  name: %s\n", spec.Name), nil
	case config.CommandEngine:
		return fmt.Sprintf("engine:\n  command: %s\n", flowList(spec.Command)), nil
	default:
		return "", &UnsupportedEngineError{Spec: spec}
	}
}

// sameEngine reports whether the engine settings that setup writes select
// the same engine.
func sameEngine(a, b config.EngineSpec) bool {
	switch a := a.(type) {
	case config.NamedEngine:
		other, ok := b.(config.NamedEngine)

		return ok && a.Name == other.Name
	case config.CommandEngine:
		other, ok := b.(config.CommandEngine)

		return ok && slices.Equal(a.Command, other.Command)
	default:
		return false
	}
}

// flowList renders a YAML flow sequence of double-quoted strings. The
// escapes of a Go string literal are valid in a double-quoted YAML scalar.
func flowList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = strconv.Quote(item)
	}

	return "[" + strings.Join(quoted, ", ") + "]"
}

const header = `# The configuration of freigabezeug (frz). The other entries of .changes
# belong to other tools. For every setting, see docs/configuration.md in
# the freigabezeug repository.

# The changelog engine decides the version and writes the release. Set
# exactly one of these keys:
#   name: a known engine, such as wandelzeug
#   command: an executable that speaks the engine contract, with arguments
#   operations: a command per operation of the engine contract
`

const tagHelperComment = `
# The tag helper creates the tag of a release. Without a tagHelper setting,
# frz creates an annotated git tag, which git signs when tag.gpgSign is on.
# For the values of the templates, see docs/tag-helpers.md.
`
