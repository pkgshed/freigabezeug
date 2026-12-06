package replace

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pkgshed/freigabezeug/internal/template"
)

// Update is the new content of a file that the replacements change.
type Update struct {
	// Path is relative to the project root.
	Path     string
	original []byte
	content  []byte
}

// Changed reports whether the update changes the file.
func (u Update) Changed() bool {
	return !bytes.Equal(u.original, u.content)
}

// MissingFileError reports a replacement whose file doesn't exist.
type MissingFileError struct {
	Setting string
	Path    string
}

func (e *MissingFileError) Error() string {
	return fmt.Sprintf("%s.path: no file %s in the project root", e.Setting, e.Path)
}

// NoMatchError reports a replacement whose pattern matches nothing, so that
// the file would keep an old version.
type NoMatchError struct {
	Setting string
	Path    string
	Pattern string
}

func (e *NoMatchError) Error() string {
	return fmt.Sprintf("%s.find: no match for /%s/ in %s", e.Setting, e.Pattern, e.Path)
}

// Help says how to fix the pattern.
func (*NoMatchError) Help() string {
	return "fix the pattern or the file, because the file would keep an old version"
}

// ChangedByEngineError reports a file that changed after frz planned its
// replacements, which means that the engine wrote it too.
type ChangedByEngineError struct {
	Path string
}

func (e *ChangedByEngineError) Error() string {
	return fmt.Sprintf("replace in %s: the engine changed the file too, so frz changed no file", e.Path)
}

// Help says how to keep only one replacement of the file.
func (*ChangedByEngineError) Help() string {
	return `undo the release in the working tree with "git restore .", ` +
		`then keep the replacement of the file in only one of the engine and frz`
}

// WriteError reports a write that failed after others succeeded.
type WriteError struct {
	Written []string
	Pending []string
	Err     error
}

func (e *WriteError) Error() string {
	return fmt.Sprintf("replace in %s: %v", e.Pending[0], e.Err)
}

func (e *WriteError) Unwrap() error { return e.Err }

// Help names the files that the replacements did and didn't change.
func (e *WriteError) Help() string {
	return fmt.Sprintf(`the replacements changed %d of %d files, `+
		`undo the release in the working tree with "git restore .", then try again`,
		len(e.Written), len(e.Written)+len(e.Pending))
}

// Verify checks that every file of the replacements exists in root and
// matches its pattern, without rendering or writing anything.
func (s Set) Verify(root string) error {
	for _, group := range s.byPath() {
		content, err := read(root, group[0])
		if err != nil {
			return err
		}

		for _, r := range group {
			if !r.find.Match(content) {
				return &NoMatchError{Setting: r.setting, Path: r.path, Pattern: r.source}
			}
		}
	}

	return nil
}

// Snapshot holds the files of the replacements as frz read them, so that
// the replacements apply to exactly these bytes, as often as needed, and
// [Write] can tell whether a file changed since.
type Snapshot struct {
	groups [][]replacement
	files  [][]byte
}

// Read reads the files of the replacements in root.
func (s Set) Read(root string) (Snapshot, error) {
	groups := s.byPath()
	files := make([][]byte, len(groups))

	for index, group := range groups {
		content, err := read(root, group[0])
		if err != nil {
			return Snapshot{}, err
		}

		files[index] = content
	}

	return Snapshot{groups: groups, files: files}, nil
}

// Apply applies the replacements to the files of the snapshot with values,
// without writing anything. Several replacements of one file apply in the
// order of the configuration.
func (snap Snapshot) Apply(values Values) ([]Update, error) {
	rendered := values.template()
	updates := make([]Update, 0, len(snap.groups))

	for index, group := range snap.groups {
		original := snap.files[index]

		content := original
		for _, r := range group {
			var err error

			content, err = r.apply(content, rendered)
			if err != nil {
				return nil, err
			}
		}

		updates = append(updates, Update{Path: group[0].path, original: original, content: content})
	}

	return updates, nil
}

// Plan reads the files of the replacements in root and applies them with
// values, without writing anything.
func (s Set) Plan(root string, values Values) ([]Update, error) {
	snap, err := s.Read(root)
	if err != nil {
		return nil, err
	}

	return snap.Apply(values)
}

func (r replacement) apply(content []byte, values template.Values) ([]byte, error) {
	if !r.find.Match(content) {
		return nil, &NoMatchError{Setting: r.setting, Path: r.path, Pattern: r.source}
	}

	text, err := r.replace.Render(values)
	if err != nil {
		return nil, fmt.Errorf("%s.replace: %w", r.setting, err)
	}

	return r.find.ReplaceAllLiteral(content, []byte(text)), nil
}

func read(root string, r replacement) ([]byte, error) {
	//nolint:gosec // New keeps every path relative and inside the project root.
	content, err := os.ReadFile(filepath.Join(root, r.path))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, &MissingFileError{Setting: r.setting, Path: r.path}
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", r.path, err)
	default:
		return content, nil
	}
}

// Write writes the updates into root. It first checks that every file
// still has the content that the plan read, and writes nothing otherwise.
// Each file changes through a temporary file and a rename, so that no file
// holds half its content. Updates that change nothing stay unwritten. It
// returns the paths that it wrote.
func Write(root string, updates []Update) ([]string, error) {
	for _, update := range updates {
		//nolint:gosec // New keeps every path relative and inside the project root.
		current, err := os.ReadFile(filepath.Join(root, update.Path))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", update.Path, err)
		}

		if !bytes.Equal(current, update.original) {
			return nil, &ChangedByEngineError{Path: update.Path}
		}
	}

	var written []string
	for index, update := range updates {
		if !update.Changed() {
			continue
		}

		if err := writeFile(filepath.Join(root, update.Path), update.content); err != nil {
			return written, &WriteError{Written: written, Pending: pathsOf(updates[index:]), Err: err}
		}

		written = append(written, update.Path)
	}

	return written, nil
}

// writeFile replaces the content of a file through a temporary file in its
// directory and a rename, and keeps the mode of the file.
func writeFile(path string, content []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".frz-replace-*")
	if err != nil {
		return err
	}

	defer func() { _ = os.Remove(tmp.Name()) }()

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()

		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), path)
}

func pathsOf(updates []Update) []string {
	paths := make([]string, 0, len(updates))
	for _, update := range updates {
		if update.Changed() {
			paths = append(paths, update.Path)
		}
	}

	return paths
}
