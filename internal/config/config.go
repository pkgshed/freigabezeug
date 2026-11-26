// Package config finds and reads the configuration of freigabezeug,
// .changes/freigabezeug.yaml.
//
// The .changes directory is shared by release tooling: each tool owns only
// the entries named after itself. freigabezeug owns freigabezeug.yaml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"

	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// RelativePath is the path of the configuration below the project root.
var RelativePath = filepath.Join(".changes", "freigabezeug.yaml")

// Config is the configuration of a project.
type Config struct {
	// Root is the absolute path of the project root, which holds .changes.
	Root string
	// Path is the absolute path of the configuration file.
	Path      string
	Engine    Engine
	TagHelper taghelper.Helper
}

// Engine selects the changelog engine.
type Engine struct {
	// Command is the argv prefix of an executable that speaks the engine
	// contract, such as ["wlz"].
	Command []string
}

// NotFoundError reports that no directory from Start upwards holds the
// configuration.
type NotFoundError struct {
	Start string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("find %s: none in %s or any parent directory", RelativePath, e.Start)
}

// Help says how to create the configuration.
func (*NotFoundError) Help() string {
	return `create one with "frz setup"`
}

// InvalidError reports a configuration file that doesn't parse or holds
// settings that don't fit together.
type InvalidError struct {
	Path string
	Err  error
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("invalid %s: %v", e.Path, e.Err)
}

func (e *InvalidError) Unwrap() error { return e.Err }

// BuiltinUnavailableError reports an engine.builtin setting. The setting is
// reserved for adapters compiled into frz, and there are none yet.
type BuiltinUnavailableError struct {
	Name string
}

func (e *BuiltinUnavailableError) Error() string {
	return fmt.Sprintf("engine.builtin %q is not available: frz has no builtin engines yet", e.Name)
}

// Help says what to use instead.
func (*BuiltinUnavailableError) Help() string {
	return "use engine.command with an executable that speaks the engine contract"
}

// The ways in which settings don't fit together. They reach the caller
// inside an [InvalidError].
var (
	errEmpty         = errors.New("the file is empty, want at least engine")
	errMissingEngine = errors.New("engine is required")
	errEngineChoice  = errors.New("engine needs exactly one of command and builtin")
	errEmptyCommand  = errors.New("engine.command needs a program")
)

// file mirrors the YAML of the configuration.
type file struct {
	Engine    *engineFile    `yaml:"engine"`
	TagHelper *tagHelperFile `yaml:"tagHelper"`
}

type engineFile struct {
	Command []string `yaml:"command"`
	Builtin *string  `yaml:"builtin"`
}

type tagHelperFile struct {
	Create []string          `yaml:"create"`
	Check  []string          `yaml:"check"`
	Env    map[string]string `yaml:"env"`
}

// Find returns the project root: start, or the closest parent directory of
// start, that holds the configuration.
func Find(start string) (string, error) {
	absStart, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("resolve directory %q: %w", start, err)
	}

	if _, err := os.Stat(absStart); err != nil {
		return "", fmt.Errorf("open directory: %w", err)
	}

	for dir := absStart; ; dir = filepath.Dir(dir) {
		found, err := holdsConfig(dir)
		if err != nil {
			return "", err
		}

		if found {
			return dir, nil
		}

		if dir == filepath.Dir(dir) {
			return "", &NotFoundError{Start: absStart}
		}
	}
}

func holdsConfig(dir string) (bool, error) {
	info, err := os.Stat(filepath.Join(dir, RelativePath))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("look for configuration: %w", err)
	default:
		return !info.IsDir(), nil
	}
}

// Load finds the configuration from start upwards and reads it.
func Load(start string) (Config, error) {
	root, err := Find(start)
	if err != nil {
		return Config{}, err
	}

	return Read(root)
}

// Read reads the configuration of the project in root.
func Read(root string) (Config, error) {
	path := filepath.Join(root, RelativePath)

	data, err := os.ReadFile(path) //nolint:gosec // Reading the configuration of the project is the purpose.
	if err != nil {
		return Config{}, fmt.Errorf("read configuration: %w", err)
	}

	cfg, err := Parse(data)
	if err != nil {
		return Config{}, &InvalidError{Path: path, Err: err}
	}

	cfg.Root = root
	cfg.Path = path

	return cfg, nil
}

// Parse parses the content of a configuration file. The result has no Root
// and no Path.
func Parse(data []byte) (Config, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Config{}, errEmpty
	}

	var raw file
	if err := yaml.Load(data, &raw, yaml.WithKnownFields(), yaml.WithUniqueKeys(true)); err != nil {
		return Config{}, err
	}

	engine, err := parseEngine(raw.Engine)
	if err != nil {
		return Config{}, err
	}

	helper, err := parseTagHelper(raw.TagHelper)
	if err != nil {
		return Config{}, err
	}

	return Config{Engine: engine, TagHelper: helper}, nil
}

func parseEngine(raw *engineFile) (Engine, error) {
	if raw == nil {
		return Engine{}, errMissingEngine
	}

	hasCommand := raw.Command != nil
	hasBuiltin := raw.Builtin != nil
	if hasCommand == hasBuiltin {
		return Engine{}, errEngineChoice
	}

	if hasBuiltin {
		return Engine{}, &BuiltinUnavailableError{Name: *raw.Builtin}
	}

	if len(raw.Command) == 0 || raw.Command[0] == "" {
		return Engine{}, errEmptyCommand
	}

	return Engine{Command: raw.Command}, nil
}

// parseTagHelper returns the default tag helper without a tagHelper
// setting. A tagHelper setting stands on its own: it needs create, and it
// takes nothing from the default.
func parseTagHelper(raw *tagHelperFile) (taghelper.Helper, error) {
	if raw == nil {
		return taghelper.Default(), nil
	}

	return taghelper.New(raw.Create, raw.Check, raw.Env)
}
