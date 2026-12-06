// Package engine defines how freigabezeug talks to a changelog engine.
//
// The engine owns the change data. It decides the next version, writes the
// release, and renders its notes. freigabezeug never works out a version or
// a bump on its own: it asks the engine, keeps the answer, and passes it
// back. An adapter implements [Engine] for one engine, either by running an
// executable that speaks the engine contract or, later, compiled into frz.
//
// Failures that the contract tells apart arrive as typed errors, such as
// [StateMismatchError]. Exit statuses and stderr never reach the caller as
// something to branch on. "Nothing to release" is a value, not an error.
package engine

import "context"

// Version names a release as the engine spells it, with any prefix. It is
// opaque: freigabezeug compares and passes on versions but never parses one.
type Version string

// Tag is the name of the git tag of a release, as the engine names it.
type Tag string

// State is the opaque token of the change data of a release. Store it and pass it
// back, but don't parse it or build one.
type State string

// Ref is a git revision, such as a branch name or a commit.
type Ref string

// NotesFormat selects how [Engine.Notes] renders a release.
type NotesFormat string

const (
	// NotesMarkdown suits the description of a release on a forge.
	NotesMarkdown NotesFormat = "markdown"
	// NotesTag suits the message of a tag.
	NotesTag NotesFormat = "tag"
)

// Release identifies a release by its version and its tag.
type Release struct {
	Version Version
	Tag     Tag
}

// Proposal is a release that the engine proposes, or wrote, with the bump
// that yields it.
type Proposal struct {
	Release
	Bump Bump
	// Date is the release date: the date that a write would give the
	// release now, or the date that the written release got. It is nil
	// when the engine reports none.
	Date *Date
}

// Plan is the answer of the engine to "what would the next release be?".
type Plan struct {
	// Next is the next release, or nil when there's nothing to release.
	Next *Proposal
	// Previous is the release that Next follows, or the latest release when
	// there's nothing to release. It is nil before the first release.
	Previous *Release
	// State is the token of the change data that the plan was made from.
	State State
}

// Latest describes the newest release in the change data.
type Latest struct {
	Release
	// Bump is the bump that yielded the release, or nil for a baseline,
	// which the engine didn't release.
	Bump *Bump
	// Date is the release date, or nil when the engine doesn't know it,
	// such as for a baseline from before the engine.
	Date *Date
	// Previous is the highest release below this one, or nil.
	Previous *Release
}

// Expectation names what a write must still find, so that the engine writes
// exactly the release that a plan predicted.
type Expectation struct {
	// State is the token of the plan. The write fails with a
	// [StateMismatchError] when the change data changed since.
	State State
	// Version is the version of the plan. The write fails with a
	// [VersionMismatchError] when the release would get another version.
	Version Version
}

// Engine is a changelog engine as freigabezeug sees it: the operations on
// its change data, and what it supports beyond them.
type Engine interface {
	Releaser
	Describer
}

// Describer says what an engine supports beyond the operations of
// [Releaser], such as the inputs that it takes.
type Describer interface {
	// Capabilities asks the engine what it supports and changes nothing.
	Capabilities(ctx context.Context) (Capabilities, error)
}

// Releaser has the operations of an engine on its change data.
//
// Plan and Write take the same request, so that a write yields the release
// that its plan showed. A request may only hold inputs that the engine
// takes, see [Describer].
type Releaser interface {
	// Plan asks for the next release and changes nothing.
	Plan(ctx context.Context, request Request) (Plan, error)
	// Write writes the next release when the change data still meets
	// expect. It returns the release it wrote, or nil when there was
	// nothing to release.
	Write(ctx context.Context, request Request, expect Expectation) (*Proposal, error)
	// Latest returns the newest release, or nil when there is no release
	// and no baseline yet.
	Latest(ctx context.Context) (*Latest, error)
	// Notes renders the notes of a released version.
	Notes(ctx context.Context, version Version, format NotesFormat) (string, error)
	// Check validates the change data, including the changes on the commits
	// since the branch forked from since.
	Check(ctx context.Context, since Ref) error
}
