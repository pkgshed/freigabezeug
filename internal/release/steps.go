// Package release runs the steps of a release: plan, prepare, finalize, and
// release, which runs the others in a row.
//
// The engine decides the version and writes the release. The steps keep
// the answer of the engine, have it write only when nothing changed in
// between, commit, and tag through the tag helper. The only files of the
// project that they write themselves are the files of the replacements,
// and only after the engine wrote the release. The hooks of the project
// run right before the engine writes and after the replacements.
package release

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/planfile"
	"github.com/pkgshed/freigabezeug/internal/replace"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// messageFileName is the file in the git directory that holds the tag
// message while the tag helper runs.
const messageFileName = "FRZ_TAG_MESSAGE"

// Steps runs the steps of a release for one project.
type Steps struct {
	// Root is the project root.
	Root         string
	Engine       engine.Engine
	Repo         *git.Repo
	Tagger       taghelper.Tagger
	Replacements replace.Set
	Hooks        hooks.Runner
}

// Prepared describes a release that the engine wrote, and the files of the
// replacements that frz updated after it.
type Prepared struct {
	Release engine.Proposal
	// Updated lists the files that the replacements changed, relative to
	// the project root.
	Updated []string
}

// Finalized describes a tagged release commit.
type Finalized struct {
	Release engine.Release
	Commit  git.Commit
	// Created is false when the tag existed already on the commit.
	Created bool
}

// Released describes a release that "frz release" committed and tagged.
type Released struct {
	Release engine.Proposal
	Commit  git.Commit
	// Updated lists the files that the replacements changed.
	Updated []string
}

// Plan asks the engine for the next release and changes nothing. It first
// refuses an input that the engine doesn't take. With a release, it also
// checks that the release got the date of the request, that the
// replacements apply to the current files, and that the commands of the
// hooks render, so that prepare won't fail on them.
func (s *Steps) Plan(ctx context.Context, request engine.Request) (planfile.Document, error) {
	if err := s.requireInputs(ctx, request.Inputs); err != nil {
		return planfile.Document{}, err
	}

	plan, err := s.Engine.Plan(ctx, request)
	if err != nil {
		return planfile.Document{}, s.withForceHelp(ctx, err)
	}

	if plan.Next == nil {
		return planfile.Document{Request: request, Plan: plan}, nil
	}

	if err := requireDate(engine.OpPlan, request.Inputs, *plan.Next); err != nil {
		return planfile.Document{}, err
	}

	if _, err := s.Replacements.Plan(s.Root, replaceValues(*plan.Next, plan.Previous)); err != nil {
		return planfile.Document{}, err
	}

	if err := s.Hooks.Verify(hookValues(*plan.Next, plan.Previous)); err != nil {
		return planfile.Document{}, err
	}

	return planfile.Document{Request: request, Plan: plan}, nil
}

// requireInputs refuses the first input that the engine doesn't take. It
// asks the engine for its capabilities only when an input is set, so a
// release without inputs costs no extra call.
func (s *Steps) requireInputs(ctx context.Context, inputs engine.Inputs) error {
	names := inputs.Names()
	if len(names) == 0 {
		return nil
	}

	capabilities, err := s.Engine.Capabilities(ctx)
	if err != nil {
		return err
	}

	for _, name := range names {
		if !capabilities.Takes(name) {
			return &engine.UnsupportedInputError{Input: name}
		}
	}

	return nil
}

// withForceHelp marks a bump below the floor as forceable when the engine
// takes the force input, so that the help of the error offers it. Any
// other error stays as it is, and so does this one when the engine can't
// say what it takes.
func (s *Steps) withForceHelp(ctx context.Context, err error) error {
	belowFloor, ok := errors.AsType[*engine.BelowFloorError](err)
	if !ok {
		return err
	}

	capabilities, capabilitiesErr := s.Engine.Capabilities(ctx)
	if capabilitiesErr != nil {
		return err
	}

	belowFloor.Forceable = capabilities.Takes(engine.InputForce)

	return err
}

// requireDate checks that a release got the date that the date input asked
// for, so that an engine that advertises the input and ignores it fails.
func requireDate(op engine.Op, inputs engine.Inputs, release engine.Proposal) error {
	requested := inputs.Date
	if requested == nil {
		return nil
	}

	if release.Date == nil || *release.Date != *requested {
		return &engine.DateMismatchError{Op: op, Requested: *requested, Got: release.Date}
	}

	return nil
}

// Prepare has the engine write the release of a plan, provided that the
// change data of the engine still has the state of the plan, and then applies
// the replacements. It refuses a dirty working tree before it calls the
// engine, and an input of the plan that the engine doesn't take. It
// doesn't commit.
func (s *Steps) Prepare(ctx context.Context, doc planfile.Document) (Prepared, error) {
	if err := s.requireClean(ctx, StepPrepare); err != nil {
		return Prepared{}, err
	}

	if err := s.requireInputs(ctx, doc.Request.Inputs); err != nil {
		return Prepared{}, err
	}

	return s.write(ctx, StepPrepare, doc)
}

// Check runs the check of the engine, then checks that every replacement
// still finds its pattern in its file.
func (s *Steps) Check(ctx context.Context, since engine.Ref) error {
	if err := s.Engine.Check(ctx, since); err != nil {
		return err
	}

	return s.Replacements.Verify(s.Root)
}

// Notes renders the notes of a released version in format, and returns the
// version with its notes. An empty version names the latest release, and
// fails when the engine has none.
func (s *Steps) Notes(
	ctx context.Context, version engine.Version, format engine.NotesFormat,
) (engine.Version, string, error) {
	if version == "" {
		latest, err := s.latest(ctx, StepNotes)
		if err != nil {
			return "", "", err
		}

		version = latest.Version
	}

	notes, err := s.Engine.Notes(ctx, version, format)
	if err != nil {
		return "", "", err
	}

	return version, notes, nil
}

// Finalize tags the release commit rev, which must be checked out in a
// clean working tree. The release is the latest one of the engine. A tag
// that exists already on the commit leaves nothing to do.
func (s *Steps) Finalize(ctx context.Context, rev string) (Finalized, error) {
	commit, err := s.checkedOut(ctx, rev)
	if err != nil {
		return Finalized{}, err
	}

	err = s.requireClean(ctx, StepFinalize)
	if err != nil {
		return Finalized{}, err
	}

	latest, err := s.latest(ctx, StepFinalize)
	if err != nil {
		return Finalized{}, err
	}

	return s.tag(ctx, commit, latest)
}

// Release plans, prepares, commits as "release VERSION", and finalizes. It
// stops at the first failure. When tagging fails after the commit, the
// error names the untagged commit and the command that finishes the
// release.
func (s *Steps) Release(ctx context.Context, request engine.Request) (Released, error) {
	if err := s.requireClean(ctx, StepRelease); err != nil {
		return Released{}, err
	}

	doc, err := s.Plan(ctx, request)
	if err != nil {
		return Released{}, err
	}

	prepared, err := s.write(ctx, StepRelease, doc)
	if err != nil {
		return Released{}, err
	}

	written := prepared.Release

	commit, err := s.commit(ctx, written.Version)
	if err != nil {
		return Released{}, err
	}

	if err := s.finalizeWritten(ctx, commit, written); err != nil {
		return Released{}, s.untagged(commit, written, err)
	}

	return Released{Release: written, Commit: commit, Updated: prepared.Updated}, nil
}

// DryRun runs every check of Release and changes nothing. It requires a
// clean working tree, plans, which checks the replacements and renders
// the commands of the hooks, checks that the planned tag is new, and runs
// the check command of the tag helper. The hooks themselves don't run,
// because they may take long or act outside the working tree.
func (s *Steps) DryRun(ctx context.Context, request engine.Request) (planfile.Document, error) {
	if err := s.requireClean(ctx, StepRelease); err != nil {
		return planfile.Document{}, err
	}

	doc, err := s.Plan(ctx, request)
	if err != nil {
		return planfile.Document{}, err
	}

	if doc.Plan.Next == nil {
		return planfile.Document{}, &NothingToReleaseError{Previous: doc.Plan.Previous}
	}

	if err := s.checkTagging(ctx, StepRelease, doc.Plan); err != nil {
		return planfile.Document{}, err
	}

	return doc, nil
}

// write checks that the planned tag is new, runs the check of the tag
// helper, checks the replacements and the hooks with the planned release,
// runs the beforeWrite hook, has the engine write the release, and then
// writes the files of the replacements and runs the afterWrite hook with
// the written release, whose date counts. Everything that can fail before
// the engine writes fails before it writes, and the cheap checks come
// before the hook, which may run for long. The replacements apply to the
// files as frz read them before the write, so that a file that the engine
// changed too stops them. The errors of the checks name step.
func (s *Steps) write(ctx context.Context, step Step, doc planfile.Document) (Prepared, error) {
	next := doc.Plan.Next
	if next == nil {
		return Prepared{}, &NothingToReleaseError{Previous: doc.Plan.Previous}
	}

	if err := s.checkTagging(ctx, step, doc.Plan); err != nil {
		return Prepared{}, err
	}

	snapshot, err := s.Replacements.Read(s.Root)
	if err != nil {
		return Prepared{}, err
	}

	if _, checkErr := snapshot.Apply(replaceValues(*next, doc.Plan.Previous)); checkErr != nil {
		return Prepared{}, checkErr
	}

	planned := hookValues(*next, doc.Plan.Previous)
	if verifyErr := s.Hooks.Verify(planned); verifyErr != nil {
		return Prepared{}, verifyErr
	}

	if hookErr := s.beforeWrite(ctx, planned); hookErr != nil {
		return Prepared{}, hookErr
	}

	expect := engine.Expectation{State: doc.Plan.State, Version: next.Version}
	written, err := s.Engine.Write(ctx, doc.Request, expect)
	if err != nil {
		return Prepared{}, s.withForceHelp(ctx, err)
	}

	if written == nil {
		return Prepared{}, &NothingToReleaseError{Previous: doc.Plan.Previous}
	}

	if dateErr := requireDate(engine.OpWrite, doc.Request.Inputs, *written); dateErr != nil {
		return Prepared{}, dateErr
	}

	updates, err := snapshot.Apply(replaceValues(*written, doc.Plan.Previous))
	if err != nil {
		return Prepared{}, fmt.Errorf("replace after the engine wrote %s: %w", written.Version, err)
	}

	updated, err := replace.Write(s.Root, updates)
	if err != nil {
		return Prepared{}, err
	}

	if err := s.afterWrite(ctx, *written, doc.Plan.Previous); err != nil {
		return Prepared{}, err
	}

	return Prepared{Release: *written, Updated: updated}, nil
}

// checkTagging checks for step that the tag of a plan with a release is
// new, and runs the check command of the tag helper with the planned
// release.
func (s *Steps) checkTagging(ctx context.Context, step Step, plan engine.Plan) error {
	if err := s.requireNewTag(ctx, step, plan.Next.Tag); err != nil {
		return err
	}

	return s.Tagger.Check(ctx, plannedValues(plan))
}

// beforeWrite runs the beforeWrite hook, which must leave the working tree
// as it found it: clean, as the steps require it before the hook runs.
// Then the engine writes from the state of the plan, and the release
// commit holds only what the engine, the replacements, and the afterWrite
// hook wrote.
func (s *Steps) beforeWrite(ctx context.Context, planned hooks.Values) error {
	if err := s.Hooks.Run(ctx, hooks.BeforeWrite, planned); err != nil {
		return err
	}

	entries, err := s.Repo.Status(ctx)
	if err != nil {
		return err
	}

	if len(entries) > 0 {
		return &HookChangedWorktreeError{Hook: hooks.BeforeWrite, Entries: entries}
	}

	return nil
}

// afterWrite runs the afterWrite hook. The engine wrote the release
// already, so a failure reports the release that waits uncommitted in the
// working tree, and the commands that are left to finish it.
func (s *Steps) afterWrite(ctx context.Context, written engine.Proposal, previous *engine.Release) error {
	err := s.Hooks.Run(ctx, hooks.AfterWrite, hookValues(written, previous))
	if err == nil {
		return nil
	}

	report := &UncommittedReleaseError{Version: written.Version, Err: err}
	if failed, ok := errors.AsType[*hooks.CommandError](err); ok {
		report.Remaining = append([][]string{failed.Argv}, failed.Pending...)
	}

	return report
}

func (s *Steps) commit(ctx context.Context, version engine.Version) (git.Commit, error) {
	if err := s.Repo.StageAll(ctx); err != nil {
		return "", &CommitError{Version: version, Err: err}
	}

	if err := s.Repo.Commit(ctx, "release "+string(version)); err != nil {
		return "", &CommitError{Version: version, Err: err}
	}

	commit, err := s.Repo.Head(ctx)
	if err != nil {
		return "", fmt.Errorf("release %s: %w", version, err)
	}

	return commit, nil
}

// finalizeWritten tags the commit of a release that the engine just wrote,
// after checking that the engine names it as the latest release.
func (s *Steps) finalizeWritten(ctx context.Context, commit git.Commit, written engine.Proposal) error {
	if err := s.requireClean(ctx, StepFinalize); err != nil {
		return err
	}

	latest, err := s.latest(ctx, StepFinalize)
	if err != nil {
		return err
	}

	if latest.Version != written.Version {
		return &UnexpectedLatestError{Written: written.Version, Latest: latest.Version}
	}

	_, err = s.tag(ctx, commit, latest)

	return err
}

// tag tags commit with the tag of latest. It looks the tag up before it
// renders anything, so that an existing tag on the commit succeeds even for
// a baseline, whose bump is unset.
func (s *Steps) tag(ctx context.Context, commit git.Commit, latest engine.Latest) (Finalized, error) {
	finalized := Finalized{Release: latest.Release, Commit: commit}

	existing, found, err := s.Repo.LookupTag(ctx, string(latest.Tag))
	if err != nil {
		return Finalized{}, err
	}

	if found && existing == commit {
		return finalized, nil
	}

	if found {
		return Finalized{}, &TagConflictError{
			Version:  latest.Version,
			Tag:      latest.Tag,
			Existing: existing,
			Wanted:   commit,
		}
	}

	message, err := s.Engine.Notes(ctx, latest.Version, engine.NotesTag)
	if err != nil {
		return Finalized{}, err
	}

	tagging, err := s.writeMessage(ctx, commit, message)
	if err != nil {
		return Finalized{}, err
	}

	if err := s.runTagHelper(ctx, latest, tagging); err != nil {
		return Finalized{}, s.taggingError(latest, tagging, err)
	}

	if err := os.Remove(tagging.MessageFile); err != nil {
		return Finalized{}, fmt.Errorf("remove tag message file: %w", err)
	}

	finalized.Created = true

	return finalized, nil
}

// runTagHelper runs the check and the create command of the tag helper and
// confirms that the tag points at the commit afterwards.
func (s *Steps) runTagHelper(ctx context.Context, latest engine.Latest, tagging taghelper.Tagging) error {
	values := latestValues(latest)
	if err := s.Tagger.Check(ctx, values); err != nil {
		return err
	}

	if err := s.Tagger.Create(ctx, values, tagging); err != nil {
		return err
	}

	found, exists, err := s.Repo.LookupTag(ctx, string(latest.Tag))
	if err != nil {
		return err
	}

	commit := git.Commit(tagging.Commit)
	if !exists || found != commit {
		return &TagMissingError{Tag: latest.Tag, Commit: commit, Found: found}
	}

	return nil
}

// taggingError reports a failed tag helper with the command that tags the
// commit directly, when that command renders.
func (s *Steps) taggingError(latest engine.Latest, tagging taghelper.Tagging, err error) error {
	taggingErr := &TaggingError{
		Tag:         latest.Tag,
		Commit:      git.Commit(tagging.Commit),
		MessageFile: tagging.MessageFile,
		Err:         err,
	}

	if argv, renderErr := s.Tagger.CreateCommand(latestValues(latest), tagging); renderErr == nil {
		taggingErr.TagCommand = argv
	}

	return taggingErr
}

// writeMessage stores the tag message in the git directory, where it
// doesn't touch the working tree and stays after a failure.
func (s *Steps) writeMessage(ctx context.Context, commit git.Commit, message string) (taghelper.Tagging, error) {
	path, err := s.Repo.GitPath(ctx, messageFileName)
	if err != nil {
		return taghelper.Tagging{}, err
	}

	if err := os.WriteFile(path, []byte(message), 0o600); err != nil {
		return taghelper.Tagging{}, fmt.Errorf("write tag message file: %w", err)
	}

	tagging := taghelper.Tagging{
		Message:     message,
		MessageFile: path,
		Commit:      string(commit),
	}

	return tagging, nil
}

// untagged turns a failure after the release commit into a report of the
// untagged commit and the commands that finish the release.
func (s *Steps) untagged(commit git.Commit, written engine.Proposal, err error) error {
	report := &UntaggedReleaseError{
		Commit:  commit,
		Version: written.Version,
		Finish:  []string{"frz", "-C", s.Root, "finalize", "--commit", string(commit)},
		Err:     err,
	}

	if taggingErr, ok := errors.AsType[*TaggingError](err); ok {
		report.TagCommand = taggingErr.TagCommand
	}

	return report
}

func (s *Steps) requireClean(ctx context.Context, step Step) error {
	entries, err := s.Repo.Status(ctx)
	if err != nil {
		return err
	}

	if len(entries) > 0 {
		return &DirtyWorktreeError{Step: step, Entries: entries}
	}

	return nil
}

func (s *Steps) requireNewTag(ctx context.Context, step Step, tag engine.Tag) error {
	commit, found, err := s.Repo.LookupTag(ctx, string(tag))
	if err != nil {
		return err
	}

	if found {
		return &TagExistsError{Step: step, Tag: tag, Commit: commit}
	}

	return nil
}

// checkedOut resolves rev and requires it to be the checked-out commit.
func (s *Steps) checkedOut(ctx context.Context, rev string) (git.Commit, error) {
	commit, err := s.Repo.ResolveCommit(ctx, rev)
	if err != nil {
		return "", err
	}

	head, err := s.Repo.Head(ctx)
	if err != nil {
		return "", err
	}

	if commit != head {
		return "", &NotCheckedOutError{Rev: rev, Commit: commit, Head: head}
	}

	return commit, nil
}

// latest returns the latest release of the engine, which step needs.
func (s *Steps) latest(ctx context.Context, step Step) (engine.Latest, error) {
	latest, err := s.Engine.Latest(ctx)
	if err != nil {
		return engine.Latest{}, err
	}

	if latest == nil {
		return engine.Latest{}, &NoReleaseError{Step: step}
	}

	return *latest, nil
}

// replaceValues are the values of the replacements for a planned or a
// written release.
func replaceValues(next engine.Proposal, previous *engine.Release) replace.Values {
	return replace.Values{
		Version:  next.Version,
		Tag:      next.Tag,
		Date:     next.Date,
		Bump:     &next.Bump,
		Previous: previous,
	}
}

// hookValues are the values of the hooks for a planned or a written
// release.
func hookValues(next engine.Proposal, previous *engine.Release) hooks.Values {
	return hooks.Values{
		Version:  next.Version,
		Tag:      next.Tag,
		Date:     next.Date,
		Bump:     next.Bump,
		Previous: previous,
	}
}

func plannedValues(plan engine.Plan) taghelper.Values {
	return taghelper.Values{
		Version:  plan.Next.Version,
		Tag:      plan.Next.Tag,
		Date:     plan.Next.Date,
		Bump:     &plan.Next.Bump,
		Previous: plan.Previous,
	}
}

func latestValues(latest engine.Latest) taghelper.Values {
	return taghelper.Values{
		Version:  latest.Version,
		Tag:      latest.Tag,
		Date:     latest.Date,
		Bump:     latest.Bump,
		Previous: latest.Previous,
	}
}
