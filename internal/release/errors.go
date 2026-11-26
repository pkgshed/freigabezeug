package release

import (
	"fmt"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/process"
)

// Step names the step that refused to run.
type Step string

// The steps that need a clean working tree.
const (
	StepPrepare  Step = "prepare"
	StepFinalize Step = "finalize"
)

// maxListedEntries caps the status entries that an error lists.
const maxListedEntries = 10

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

// DirtyWorktreeError reports a working tree with changes or untracked files.
type DirtyWorktreeError struct {
	Step    Step
	Entries []git.StatusEntry
}

func (e *DirtyWorktreeError) Error() string {
	var msg strings.Builder

	fmt.Fprintf(&msg, "%s needs a clean working tree, but git status lists:", e.Step)
	for i, entry := range e.Entries {
		if i == maxListedEntries {
			fmt.Fprintf(&msg, "\n    and %d more", len(e.Entries)-maxListedEntries)

			break
		}

		fmt.Fprintf(&msg, "\n    %s", entry)
	}

	if reason := e.reason(); reason != "" {
		fmt.Fprintf(&msg, "\n%s", reason)
	}

	return msg.String()
}

// reason explains why the step counts what it counts as dirty.
func (e *DirtyWorktreeError) reason() string {
	if e.Step == StepFinalize {
		return "The engine reads the working tree, so the working tree has to match the release commit."
	}

	for _, entry := range e.Entries {
		if entry.Untracked() {
			return `Untracked files count too, because "git add --all" would otherwise stage them into the release commit.`
		}
	}

	return ""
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
	return fmt.Sprintf(
		"finalize commit %s (%s): HEAD is %s, check out the release commit first, because the engine reads only the working tree",
		e.Commit, e.Rev, e.Head,
	)
}

// TagExistsError reports that the tag of a planned release exists already.
type TagExistsError struct {
	Tag    engine.Tag
	Commit git.Commit
}

func (e *TagExistsError) Error() string {
	return fmt.Sprintf("tag %s of the planned release exists already, on commit %s", e.Tag, e.Commit)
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
	return fmt.Sprintf(
		"tag %s of the latest release %s is on commit %s, not on commit %s, so commit %s holds no untagged release",
		e.Tag, e.Version, e.Existing, e.Wanted, e.Wanted,
	)
}

// NoReleaseError reports that the engine has no release to tag, neither a
// release nor a baseline.
type NoReleaseError struct{}

func (*NoReleaseError) Error() string {
	return "finalize: the engine has no release to tag yet"
}

// UnexpectedLatestError reports that the engine names another latest
// release than the one it just wrote.
type UnexpectedLatestError struct {
	Written engine.Version
	Latest  engine.Version
}

func (e *UnexpectedLatestError) Error() string {
	return fmt.Sprintf("engine names %s as the latest release, but it wrote %s", e.Latest, e.Written)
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
		return fmt.Sprintf("tag helper succeeded, but tag %s doesn't exist", e.Tag)
	}

	return fmt.Sprintf("tag helper succeeded, but tag %s is on commit %s instead of %s", e.Tag, e.Found, e.Commit)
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
	return fmt.Sprintf("tag commit %s as %s: %v\nThe tag message stays in %s.", e.Commit, e.Tag, e.Err, e.MessageFile)
}

func (e *TaggingError) Unwrap() error { return e.Err }

// CommitError reports a failed commit of a release that the engine wrote.
// The working tree holds the complete release.
type CommitError struct {
	Version engine.Version
	Err     error
}

func (e *CommitError) Error() string {
	return fmt.Sprintf(
		"commit release %s: %v\nThe working tree holds the release that the engine wrote. Commit it, then run \"frz finalize\".",
		e.Version, e.Err,
	)
}

func (e *CommitError) Unwrap() error { return e.Err }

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
	msg := fmt.Sprintf("release %s: commit %s is not tagged: %v\nTo finish the release, run: %s",
		e.Version, e.Commit, e.Err, process.Quote(e.Finish))

	if e.TagCommand != nil {
		msg += "\nOr tag the commit directly: " + process.Quote(e.TagCommand)
	}

	return msg
}

func (e *UntaggedReleaseError) Unwrap() error { return e.Err }
