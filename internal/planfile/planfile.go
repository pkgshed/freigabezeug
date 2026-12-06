// Package planfile reads and writes the plan file of freigabezeug.
//
// "frz plan --out FILE" stores the answer of the engine with the bump
// override and the inputs that produced it, and "frz prepare --plan FILE"
// passes them back.
// The file is one compact JSON object without timestamps, so the same plan
// gives the same bytes. Indented, it reads:
//
//	{
//	  "format": "freigabezeug.plan/1",
//	  "override": null,
//	  "inputs": {
//	    "date": null,
//	    "force": false
//	  },
//	  "plan": {
//	    "version": "1.5.0",
//	    "tag": "v1.5.0",
//	    "date": "2026-11-26",
//	    "bump": "minor",
//	    "previousVersion": "1.4.2",
//	    "previousTag": "v1.4.2",
//	    "state": "wlz1:..."
//	  }
//	}
//
// Reading is strict: an unknown format or an unknown field fails.
package planfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/pkgshed/freigabezeug/internal/engine"
)

// Format names the version of the plan file format.
const Format = "freigabezeug.plan/1"

// Document is the content of a plan file.
type Document struct {
	// Request is what the plan was made with: the bump override and the
	// inputs. prepare passes it to the engine again.
	Request engine.Request
	Plan    engine.Plan
}

// UnsupportedFormatError reports a plan file of another format.
type UnsupportedFormatError struct {
	Format string
}

func (e *UnsupportedFormatError) Error() string {
	return fmt.Sprintf("unsupported plan format %q, want %q", e.Format, Format)
}

// InvalidError reports a plan file that doesn't parse.
type InvalidError struct {
	Path string
	Err  error
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("invalid plan file %s: %v", e.Path, e.Err)
}

func (e *InvalidError) Unwrap() error { return e.Err }

var (
	errTrailingData    = errors.New("want nothing after the JSON object")
	errPartialRelease  = errors.New("want plan.version, plan.tag, and plan.bump all set or all null")
	errOrphanDate      = errors.New("want plan.date null without a release")
	errPartialPrevious = errors.New("want plan.previousVersion and plan.previousTag both set or both null")
	errMissingInputs   = errors.New("want inputs")
	errMissingState    = errors.New("want a plan.state")
	errEmptyValue      = errors.New("want non-empty strings")
)

type wireDocument struct {
	Format   string      `json:"format"`
	Override *string     `json:"override"`
	Inputs   *wireInputs `json:"inputs"`
	Plan     wirePlan    `json:"plan"`
}

// wireInputs has the inputs of the engine contract, in its order.
type wireInputs struct {
	Date  *string `json:"date"`
	Force bool    `json:"force"`
}

// wirePlan has the fields of the engine contract, in its order.
type wirePlan struct {
	Version         *string `json:"version"`
	Tag             *string `json:"tag"`
	Date            *string `json:"date"`
	Bump            *string `json:"bump"`
	PreviousVersion *string `json:"previousVersion"`
	PreviousTag     *string `json:"previousTag"`
	State           string  `json:"state"`
}

// Marshal encodes a document as one compact line of JSON.
func Marshal(doc Document) ([]byte, error) {
	var buf bytes.Buffer

	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(toWire(doc)); err != nil {
		return nil, fmt.Errorf("encode plan: %w", err)
	}

	return buf.Bytes(), nil
}

// Unmarshal decodes a document. It rejects unknown fields and formats.
func Unmarshal(data []byte) (Document, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var wire wireDocument
	if err := decoder.Decode(&wire); err != nil {
		return Document{}, err
	}

	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Document{}, errTrailingData
	}

	if wire.Format != Format {
		return Document{}, &UnsupportedFormatError{Format: wire.Format}
	}

	return fromWire(wire)
}

// Write stores a document in path. It writes a temporary file next to path
// and renames it, so that path never holds half a plan.
func Write(path string, doc Document) error {
	data, err := Marshal(doc)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".frz-plan-*")
	if err != nil {
		return fmt.Errorf("write plan file: %w", err)
	}

	defer func() { _ = os.Remove(tmp.Name()) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()

		return fmt.Errorf("write plan file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write plan file: %w", err)
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write plan file: %w", err)
	}

	return nil
}

// Read loads a document from path.
func Read(path string) (Document, error) {
	data, err := os.ReadFile(path) //nolint:gosec // The user names the plan file to read.
	if err != nil {
		return Document{}, fmt.Errorf("read plan file: %w", err)
	}

	doc, err := Unmarshal(data)
	if err != nil {
		return Document{}, &InvalidError{Path: path, Err: err}
	}

	return doc, nil
}

func toWire(doc Document) wireDocument {
	wire := wireDocument{
		Format: Format,
		Inputs: &wireInputs{Force: doc.Request.Inputs.Force},
		Plan:   wirePlan{State: string(doc.Plan.State)},
	}

	if bump, ok := doc.Request.Override.Bump(); ok {
		wire.Override = new(string(bump))
	}

	if date := doc.Request.Inputs.Date; date != nil {
		wire.Inputs.Date = new(string(*date))
	}

	if next := doc.Plan.Next; next != nil {
		wire.Plan.Version = new(string(next.Version))
		wire.Plan.Tag = new(string(next.Tag))
		wire.Plan.Bump = new(string(next.Bump))

		if next.Date != nil {
			wire.Plan.Date = new(string(*next.Date))
		}
	}

	if previous := doc.Plan.Previous; previous != nil {
		wire.Plan.PreviousVersion = new(string(previous.Version))
		wire.Plan.PreviousTag = new(string(previous.Tag))
	}

	return wire
}

func fromWire(wire wireDocument) (Document, error) {
	override, err := parseOverride(wire.Override)
	if err != nil {
		return Document{}, err
	}

	inputs, err := parseInputs(wire.Inputs)
	if err != nil {
		return Document{}, err
	}

	next, err := parseNext(wire.Plan)
	if err != nil {
		return Document{}, err
	}

	previous, err := parsePrevious(wire.Plan)
	if err != nil {
		return Document{}, err
	}

	if wire.Plan.State == "" {
		return Document{}, errMissingState
	}

	doc := Document{
		Request: engine.Request{Override: override, Inputs: inputs},
		Plan: engine.Plan{
			Next:     next,
			Previous: previous,
			State:    engine.State(wire.Plan.State),
		},
	}

	return doc, nil
}

func parseOverride(text *string) (engine.Override, error) {
	if text == nil {
		return engine.NoOverride, nil
	}

	bump, err := engine.ParseBump(*text)
	if err != nil {
		return engine.NoOverride, fmt.Errorf("override: %w", err)
	}

	return engine.OverrideWith(bump), nil
}

// parseInputs reads the inputs, which every plan file holds, so that a
// file without them fails instead of dropping a date or a force.
func parseInputs(wire *wireInputs) (engine.Inputs, error) {
	if wire == nil {
		return engine.Inputs{}, errMissingInputs
	}

	inputs := engine.Inputs{Force: wire.Force}
	if wire.Date == nil {
		return inputs, nil
	}

	date, err := engine.ParseDate(*wire.Date)
	if err != nil {
		return engine.Inputs{}, fmt.Errorf("inputs.date: %w", err)
	}

	inputs.Date = &date

	return inputs, nil
}

func parseNext(plan wirePlan) (*engine.Proposal, error) {
	if plan.Version == nil && plan.Tag == nil && plan.Bump == nil {
		if plan.Date != nil {
			return nil, errOrphanDate
		}

		return nil, nil
	}

	if plan.Version == nil || plan.Tag == nil || plan.Bump == nil {
		return nil, errPartialRelease
	}

	if *plan.Version == "" || *plan.Tag == "" {
		return nil, errEmptyValue
	}

	bump, err := engine.ParseBump(*plan.Bump)
	if err != nil {
		return nil, fmt.Errorf("plan.bump: %w", err)
	}

	next := &engine.Proposal{
		Version: engine.Version(*plan.Version),
		Tag:     engine.Tag(*plan.Tag),
		Bump:    bump,
	}

	if plan.Date != nil {
		date, err := engine.ParseDate(*plan.Date)
		if err != nil {
			return nil, fmt.Errorf("plan.date: %w", err)
		}

		next.Date = &date
	}

	return next, nil
}

func parsePrevious(plan wirePlan) (*engine.Release, error) {
	if plan.PreviousVersion == nil && plan.PreviousTag == nil {
		return nil, nil
	}

	if plan.PreviousVersion == nil || plan.PreviousTag == nil {
		return nil, errPartialPrevious
	}

	if *plan.PreviousVersion == "" || *plan.PreviousTag == "" {
		return nil, errEmptyValue
	}

	previous := &engine.Release{
		Version: engine.Version(*plan.PreviousVersion),
		Tag:     engine.Tag(*plan.PreviousTag),
	}

	return previous, nil
}
