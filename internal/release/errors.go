package release

import (
	"errors"
	"fmt"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/process"
)

// Step names the step that refused to run, which words the message and
// the help of some errors. The messages leave the name of the step out,
// because the command that reports them names it already.
type Step string

// The steps of the errors. Release counts as itself for the checks that it
// shares with prepare, and its dry run counts as release too.
const (
	StepPrepare  Step = "prepare"
	StepRelease  Step = "release"
	StepFinalize Step = "finalize"
	StepNotes    Step = "notes"
)

// NothingToReleaseError reports a plan without a release, given to a step
// that writes one.
type NothingToReleaseError struct {
	// Previous is the latest release, or nil before the first one.
	Previous *engine.Release
}

func (e *NothingToReleaseError) Error() string {
	if e.Previous == nil {
		return "nothing to release"
	}

	return fmt.Sprintf("nothing to release after %s", e.Previous.Version)
}

// Help says what a release needs.
func (*NothingToReleaseError) Help() string {
	return "record a change with the engine first"
}

// DirtyWorktreeError reports a working tree with changes or untracked
// files. Entries lists them, sorted by path.
type DirtyWorktreeError struct {
	Step    Step
	Entries []git.StatusEntry
}

func (e *DirtyWorktreeError) Error() string {
	return "the working tree has changes"
}

// Help says how to clean the working tree, and why the step counts what it
// counts.
func (e *DirtyWorktreeError) Help() string {
	if e.Step == StepFinalize {
		return "commit or stash them first, because the engine reads the working tree, " +
			"which has to match the release commit"
	}

	for _, entry := range e.Entries {
		if entry.Untracked() {
			return `commit or remove them first, untracked files too, ` +
				`because "git add --all" would otherwise stage them into the release commit`
		}
	}

	return "commit or stash them first"
}

// HookChangedWorktreeError reports a beforeWrite hook that changed the
// working tree, which the steps found clean before it ran. The engine
// didn't write. Entries lists the changes, sorted by path.
type HookChangedWorktreeError struct {
	Hook    hooks.Hook
	Entries []git.StatusEntry
}

func (e *HookChangedWorktreeError) Error() string {
	return fmt.Sprintf("hook %s: it changed the working tree, so the engine didn't write", e.Hook)
}

// Help says what the hook may do, and where commands that change files
// belong.
func (e *HookChangedWorktreeError) Help() string {
	return fmt.Sprintf("%s must leave the working tree as it found it, "+
		"so move commands that change files to %s, then undo the changes",
		e.Hook, hooks.AfterWrite)
}

// NotCheckedOutError reports a commit to finalize that isn't checked out.
// The engine reads only the working tree, so it can't answer for another
// commit.
type NotCheckedOutError struct {
	Rev    string
	Commit git.Commit
	Head   git.Commit
}

func (e *NotCheckedOutError) Error() string {
	return fmt.Sprintf("commit %s of %q is not checked out, HEAD is %s", e.Commit, e.Rev, e.Head)
}

// Help says how to finalize the commit.
func (*NotCheckedOutError) Help() string {
	return "check out the release commit first, because the engine reads only the working tree"
}

// TagExistsError reports that the tag of a planned release exists already.
type TagExistsError struct {
	Tag    engine.Tag
	Commit git.Commit
}

func (e *TagExistsError) Error() string {
	return fmt.Sprintf("the tag %s of the planned release exists already, on commit %s", e.Tag, e.Commit)
}

// TagConflictError reports that the tag of the latest release points at
// another commit than the one to finalize.
type TagConflictError struct {
	Version  engine.Version
	Tag      engine.Tag
	Existing git.Commit
	Wanted   git.Commit
}

func (e *TagConflictError) Error() string {
	return fmt.Sprintf("the tag %s of the latest release %s is on commit %s, not on commit %s",
		e.Tag, e.Version, e.Existing, e.Wanted)
}

// Help says what the conflict means.
func (e *TagConflictError) Help() string {
	return fmt.Sprintf("the latest release is tagged already, so commit %s holds no release to finalize", e.Wanted)
}

// NoReleaseError reports that the engine has no release, neither a release
// nor a baseline, for a step that needs the latest one.
type NoReleaseError struct {
	Step Step
}

func (e *NoReleaseError) Error() string {
	if e.Step == StepFinalize {
		return "the engine has no release to tag yet"
	}

	return "the engine has no release yet"
}

// Help says what the step needs.
func (*NoReleaseError) Help() string {
	return `release first, for example with "frz release"`
}

// UnexpectedLatestError reports that the engine names another latest
// release than the one it just wrote.
type UnexpectedLatestError struct {
	Written engine.Version
	Latest  engine.Version
}

func (e *UnexpectedLatestError) Error() string {
	return fmt.Sprintf("the engine names %s as the latest release, but it wrote %s", e.Latest, e.Written)
}

// TagMissingError reports a tag helper that succeeded without creating the
// tag on the release commit.
type TagMissingError struct {
	Tag    engine.Tag
	Commit git.Commit
	// Found is the commit that the tag points at, or empty without a tag.
	Found git.Commit
}

func (e *TagMissingError) Error() string {
	if e.Found == "" {
		return fmt.Sprintf("tag helper: it succeeded, but the tag %s doesn't exist", e.Tag)
	}

	return fmt.Sprintf("tag helper: it succeeded, but the tag %s is on commit %s instead of %s",
		e.Tag, e.Found, e.Commit)
}

// TaggingError reports a failure while tagging a release commit, after the
// tag message was written to MessageFile, which stays for another attempt.
type TaggingError struct {
	Tag         engine.Tag
	Commit      git.Commit
	MessageFile string
	// TagCommand is the rendered create command of the tag helper, or nil
	// when it doesn't render.
	TagCommand []string
	Err        error
}

func (e *TaggingError) Error() string {
	return fmt.Sprintf("tag commit %s as %s: %v", e.Commit, e.Tag, e.Err)
}

func (e *TaggingError) Unwrap() error { return e.Err }

// Help says how to try again, and where the tag message waits.
func (e *TaggingError) Help() string {
	return fmt.Sprintf(`fix the problem, then run "frz finalize" again%s, the tag message stays in %s`,
		directly(e.TagCommand), e.MessageFile)
}

// UncommittedReleaseError reports a failure of the afterWrite hook. The
// engine wrote the release before, and frz updated the files of the
// replacements, so the working tree holds the release, uncommitted.
type UncommittedReleaseError struct {
	Version engine.Version
	// Remaining lists the commands of the hook that are left to finish the
	// release: the failed one and those after it. It is nil when the
	// commands didn't render.
	Remaining [][]string
	Err       error
}

func (e *UncommittedReleaseError) Error() string {
	return fmt.Sprintf("release %s is written but not committed: %v", e.Version, e.Err)
}

func (e *UncommittedReleaseError) Unwrap() error { return e.Err }

// Help says how to finish the release by hand.
func (e *UncommittedReleaseError) Help() string {
	commands := "the commands that are left"
	if e.Remaining == nil {
		commands = "the afterWrite commands"
	}

	return "the working tree holds the release that the engine wrote, so fix the problem, " +
		"run " + commands + `, commit the release, then run "frz finalize"`
}

// CommitError reports a failed commit of a release that the engine wrote.
// The working tree holds the complete release.
type CommitError struct {
	Version engine.Version
	Err     error
}

func (e *CommitError) Error() string {
	return fmt.Sprintf("commit release %s: %v", e.Version, e.Err)
}

func (e *CommitError) Unwrap() error { return e.Err }

// Help says how to finish the release by hand.
func (*CommitError) Help() string {
	return `the working tree holds the release that the engine wrote, so commit it, then run "frz finalize"`
}

// UntaggedReleaseError reports a release commit that "frz release" created
// but couldn't tag.
type UntaggedReleaseError struct {
	Commit  git.Commit
	Version engine.Version
	// Finish is the command that finishes the release.
	Finish []string
	// TagCommand is the rendered create command of the tag helper, or nil
	// when tagging failed before the tag helper ran.
	TagCommand []string
	Err        error
}

func (e *UntaggedReleaseError) Error() string {
	return fmt.Sprintf("commit %s of release %s stays untagged: %s",
		e.Commit, e.Version, withComponent(e.cause()))
}

// cause is the failure behind the untagged commit. A tagging error names
// the commit again, so its own cause stands in for it.
func (e *UntaggedReleaseError) cause() error {
	if tagging, ok := errors.AsType[*TaggingError](e.Err); ok {
		return tagging.Err
	}

	return e.Err
}

func (e *UntaggedReleaseError) Unwrap() error { return e.Err }

// Component names release as the step that reports the untagged commit,
// so that a cause that names its own component, such as the engine,
// doesn't stand for the whole error.
func (*UntaggedReleaseError) Component() string { return string(StepRelease) }

// Help names the commands that finish the release, and where the tag
// message waits.
func (e *UntaggedReleaseError) Help() string {
	help := `fix the problem, then run "` + process.Quote(e.Finish) + `"` + directly(e.TagCommand)

	if tagging, ok := errors.AsType[*TaggingError](e.Err); ok {
		help += ", the tag message stays in " + tagging.MessageFile
	}

	return help
}

// componentError is an error that names the part of frz that reports it,
// such as the engine.
type componentError interface {
	error
	Component() string
}

// withComponent words a cause behind another error, with the component
// that it names in front, as the first line of a message shows it.
func withComponent(err error) string {
	if named, ok := errors.AsType[componentError](err); ok {
		return named.Component() + ": " + err.Error()
	}

	return err.Error()
}

// directly offers a tag helper command that tags the commit directly, or
// nothing without one.
func directly(command []string) string {
	if command == nil {
		return ""
	}

	return ", or tag the commit directly with: " + process.Quote(command)
}
