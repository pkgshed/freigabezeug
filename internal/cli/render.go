package cli

import (
	"fmt"
	"strings"

	"github.com/pkgshed/freigabezeug/internal/engine"
	"github.com/pkgshed/freigabezeug/internal/output"
	"github.com/pkgshed/freigabezeug/internal/planfile"
	"github.com/pkgshed/freigabezeug/internal/release"
)

// preparedJSON is the JSON output of prepare.
type preparedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Bump    engine.Bump    `json:"bump"`
}

// finalizedJSON is the JSON output of finalize.
type finalizedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Commit  string         `json:"commit"`
	Created bool           `json:"created"`
}

// releasedJSON is the JSON output of release.
type releasedJSON struct {
	Version engine.Version `json:"version"`
	Tag     engine.Tag     `json:"tag"`
	Bump    engine.Bump    `json:"bump"`
	Commit  string         `json:"commit"`
}

// checkedJSON is the JSON output of check.
type checkedJSON struct {
	Since engine.Ref `json:"since"`
}

// printPlan prints the plan document, which is the plan file itself in
// JSON mode.
func printPlan(p output.Printer, doc planfile.Document, hasCheck bool) error {
	if !p.JSONMode() {
		return p.Text(planText(p, doc, hasCheck))
	}

	data, err := planfile.Marshal(doc)
	if err != nil {
		return err
	}

	return p.JSON(data)
}

func planText(p output.Printer, doc planfile.Document, hasCheck bool) string {
	plan := doc.Plan
	if plan.Next == nil {
		return nothingText(plan)
	}

	var text strings.Builder

	next := plan.Next
	fmt.Fprintf(&text, "Next release:     %s\n", p.Strong(string(next.Version)))
	fmt.Fprintf(&text, "Tag:              %s\n", next.Tag)
	fmt.Fprintf(&text, "Bump:             %s%s\n", next.Bump, overrideNote(doc.Override))
	fmt.Fprintf(&text, "Previous release: %s\n", describe(plan.Previous))
	fmt.Fprintf(&text, "State:            %s\n", plan.State)
	text.WriteString("\nWith this plan, \"frz prepare --plan FILE\" would:\n")

	for i, step := range prepareSteps(plan, hasCheck) {
		fmt.Fprintf(&text, "  %d. %s\n", i+1, step)
	}

	text.WriteString("It would not commit.\n")

	return text.String()
}

func nothingText(plan engine.Plan) string {
	return "Nothing to release.\n" +
		fmt.Sprintf("Latest release: %s\n", describe(plan.Previous)) +
		fmt.Sprintf("State:          %s\n", plan.State)
}

// prepareSteps lists what prepare does with a plan that has a release.
func prepareSteps(plan engine.Plan, hasCheck bool) []string {
	steps := []string{
		"refuse to run unless the working tree is clean",
		fmt.Sprintf("refuse to run if tag %s exists already", plan.Next.Tag),
	}

	if hasCheck {
		steps = append(steps, "run the check command of the tag helper")
	}

	write := fmt.Sprintf("have the engine write release %s, provided that its inputs still have state %s",
		plan.Next.Version, plan.State)

	return append(steps, write)
}

func overrideNote(override engine.Override) string {
	bump, ok := override.Bump()
	if !ok {
		return ""
	}

	return fmt.Sprintf(" (override: %s)", bump)
}

func describe(r *engine.Release) string {
	if r == nil {
		return "none"
	}

	return fmt.Sprintf("%s (tag %s)", r.Version, r.Tag)
}

func printPrepared(p output.Printer, written engine.Proposal) error {
	if p.JSONMode() {
		return p.Value(preparedJSON{Version: written.Version, Tag: written.Tag, Bump: written.Bump})
	}

	return p.Text(fmt.Sprintf("The engine wrote release %s (tag %s, bump %s). Nothing is committed yet.\n",
		p.Strong(string(written.Version)), written.Tag, written.Bump))
}

func printFinalized(p output.Printer, finalized release.Finalized) error {
	if p.JSONMode() {
		return p.Value(finalizedJSON{
			Version: finalized.Release.Version,
			Tag:     finalized.Release.Tag,
			Commit:  string(finalized.Commit),
			Created: finalized.Created,
		})
	}

	if !finalized.Created {
		return p.Text(fmt.Sprintf("Tag %s of release %s is on commit %s already, so there is nothing to do.\n",
			finalized.Release.Tag, finalized.Release.Version, finalized.Commit))
	}

	return p.Text(fmt.Sprintf("Tagged commit %s as %s, for release %s.\n",
		finalized.Commit, p.Strong(string(finalized.Release.Tag)), finalized.Release.Version))
}

func printReleased(p output.Printer, released release.Released) error {
	if p.JSONMode() {
		return p.Value(releasedJSON{
			Version: released.Release.Version,
			Tag:     released.Release.Tag,
			Bump:    released.Release.Bump,
			Commit:  string(released.Commit),
		})
	}

	return p.Text(fmt.Sprintf("Released %s: committed it as %s and tagged that commit as %s.\n",
		p.Strong(string(released.Release.Version)), released.Commit, released.Release.Tag))
}

func printChecked(p output.Printer, since engine.Ref) error {
	if p.JSONMode() {
		return p.Value(checkedJSON{Since: since})
	}

	return p.Text(fmt.Sprintf("The engine check passed for the changes since %s.\n", since))
}
