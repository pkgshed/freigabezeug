package engine

import (
	"fmt"
	"time"
)

// dateLayout is the ISO 8601 calendar date of the engine contract.
const dateLayout = "2006-01-02"

// Date is the release date of a release as the engine reports it, as an ISO
// 8601 calendar date such as 2026-11-26. frz passes dates on and never
// works one out.
type Date string

// InvalidDateError reports text that is no calendar date.
type InvalidDateError struct {
	Text string
}

func (e *InvalidDateError) Error() string {
	return fmt.Sprintf("invalid date %q: want YYYY-MM-DD", e.Text)
}

// ParseDate parses a calendar date as YYYY-MM-DD.
func ParseDate(text string) (Date, error) {
	parsed, err := time.Parse(dateLayout, text)
	if err != nil || parsed.Format(dateLayout) != text {
		return "", &InvalidDateError{Text: text}
	}

	return Date(text), nil
}
