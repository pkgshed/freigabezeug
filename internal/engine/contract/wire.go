package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

// The ways in which output can break the contract. They reach the caller
// inside an [engine.MalformedOutputError].
var (
	errNotAnObject     = errors.New("want one JSON object")
	errTrailingData    = errors.New("want nothing after the JSON object")
	errPartialRelease  = errors.New("want version, tag, and bump all set or all null")
	errPartialPrevious = errors.New("want previousVersion and previousTag both set or both null")
	errPartialLatest   = errors.New("want version and tag both set or both null")
	errOrphanFields    = errors.New("want date, bump, and the previous release null without a release")
	errOrphanDate      = errors.New("want date null without a release")
	errMissingState    = errors.New("want a state")
	errEmptyValue      = errors.New("want non-empty strings")
	errNothingWritten  = errors.New("want the written release, not null")
)

// wirePlan is the object of "next --json" and "batch --json". Unknown fields
// pass, so that the engine can add fields without breaking freigabezeug,
// and a missing field reads as null.
type wirePlan struct {
	Version         *string `json:"version"`
	Tag             *string `json:"tag"`
	Date            *string `json:"date"`
	Bump            *string `json:"bump"`
	PreviousVersion *string `json:"previousVersion"`
	PreviousTag     *string `json:"previousTag"`
	State           *string `json:"state"`
}

// wireLatest is the object of "latest --json".
type wireLatest struct {
	Version         *string `json:"version"`
	Tag             *string `json:"tag"`
	Date            *string `json:"date"`
	Bump            *string `json:"bump"`
	PreviousVersion *string `json:"previousVersion"`
	PreviousTag     *string `json:"previousTag"`
}

// wireCapabilities is the object of "capabilities --json". A missing
// inputs field reads as no inputs.
type wireCapabilities struct {
	Inputs []string `json:"inputs"`
}

func decodeCapabilities(stdout []byte) (engine.Capabilities, error) {
	var wire wireCapabilities
	if err := decodeObject(stdout, &wire); err != nil {
		return engine.Capabilities{}, malformed(engine.OpCapabilities, stdout, err)
	}

	return engine.NewCapabilities(wire.Inputs), nil
}

func decodePlan(op engine.Op, stdout []byte) (engine.Plan, error) {
	var wire wirePlan
	if err := decodeObject(stdout, &wire); err != nil {
		return engine.Plan{}, malformed(op, stdout, err)
	}

	plan, err := wire.plan()
	if err != nil {
		return engine.Plan{}, malformed(op, stdout, err)
	}

	return plan, nil
}

func decodeWritten(stdout []byte) (*engine.Proposal, error) {
	plan, err := decodePlan(engine.OpWrite, stdout)
	if err != nil {
		return nil, err
	}

	if plan.Next == nil {
		return nil, malformed(engine.OpWrite, stdout, errNothingWritten)
	}

	return plan.Next, nil
}

func decodeLatest(stdout []byte) (*engine.Latest, error) {
	var wire wireLatest
	if err := decodeObject(stdout, &wire); err != nil {
		return nil, malformed(engine.OpLatest, stdout, err)
	}

	latest, err := wire.latest()
	if err != nil {
		return nil, malformed(engine.OpLatest, stdout, err)
	}

	return latest, nil
}

func (w wirePlan) plan() (engine.Plan, error) {
	next, err := proposal(w.Version, w.Tag, w.Bump)
	if err != nil {
		return engine.Plan{}, err
	}

	date, err := optionalDate(w.Date)
	if err != nil {
		return engine.Plan{}, err
	}

	if next == nil && date != nil {
		return engine.Plan{}, errOrphanDate
	}

	if next != nil {
		next.Date = date
	}

	previous, err := release(w.PreviousVersion, w.PreviousTag, errPartialPrevious)
	if err != nil {
		return engine.Plan{}, err
	}

	if w.State == nil {
		return engine.Plan{}, errMissingState
	}

	if *w.State == "" {
		return engine.Plan{}, errEmptyValue
	}

	plan := engine.Plan{
		Next:     next,
		Previous: previous,
		State:    engine.State(*w.State),
	}

	return plan, nil
}

func (w wireLatest) latest() (*engine.Latest, error) {
	current, err := release(w.Version, w.Tag, errPartialLatest)
	if err != nil {
		return nil, err
	}

	if current == nil {
		hasOrphans := w.Date != nil || w.Bump != nil || w.PreviousVersion != nil || w.PreviousTag != nil
		if hasOrphans {
			return nil, errOrphanFields
		}

		return nil, nil
	}

	date, err := optionalDate(w.Date)
	if err != nil {
		return nil, err
	}

	bump, err := optionalBump(w.Bump)
	if err != nil {
		return nil, err
	}

	previous, err := release(w.PreviousVersion, w.PreviousTag, errPartialPrevious)
	if err != nil {
		return nil, err
	}

	latest := &engine.Latest{
		Release:  *current,
		Bump:     bump,
		Date:     date,
		Previous: previous,
	}

	return latest, nil
}

// proposal reads the next release, which is either complete or absent.
func proposal(version, tag, bump *string) (*engine.Proposal, error) {
	if version == nil && tag == nil && bump == nil {
		return nil, nil
	}

	if version == nil || tag == nil || bump == nil {
		return nil, errPartialRelease
	}

	current, err := release(version, tag, errPartialRelease)
	if err != nil {
		return nil, err
	}

	parsed, err := engine.ParseBump(*bump)
	if err != nil {
		return nil, err
	}

	return &engine.Proposal{Release: *current, Bump: parsed}, nil
}

// release reads a version and a tag that are both set or both null, and
// reports partial with only one of them set.
func release(version, tag *string, partial error) (*engine.Release, error) {
	if version == nil && tag == nil {
		return nil, nil
	}

	if version == nil || tag == nil {
		return nil, partial
	}

	if *version == "" || *tag == "" {
		return nil, errEmptyValue
	}

	return &engine.Release{Version: engine.Version(*version), Tag: engine.Tag(*tag)}, nil
}

func optionalDate(date *string) (*engine.Date, error) {
	if date == nil {
		return nil, nil
	}

	parsed, err := engine.ParseDate(*date)
	if err != nil {
		return nil, err
	}

	return &parsed, nil
}

func optionalBump(bump *string) (*engine.Bump, error) {
	if bump == nil {
		return nil, nil
	}

	parsed, err := engine.ParseBump(*bump)
	if err != nil {
		return nil, err
	}

	return &parsed, nil
}

// decodeObject decodes stdout, which must hold exactly one JSON object.
// Checking for the brace first keeps "null" from passing as an empty object.
func decodeObject(stdout []byte, v any) error {
	trimmed := bytes.TrimSpace(stdout)
	if !bytes.HasPrefix(trimmed, []byte("{")) {
		return errNotAnObject
	}

	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	if err := decoder.Decode(v); err != nil {
		return err
	}

	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errTrailingData
	}

	return nil
}

func malformed(op engine.Op, stdout []byte, err error) error {
	return &engine.MalformedOutputError{Op: op, Output: string(stdout), Err: err}
}
