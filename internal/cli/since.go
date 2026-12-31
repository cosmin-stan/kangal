// Unless explicitly stated otherwise all files in this repository are licensed under the Apache-2.0 License.
// This product includes software developed at Datadog (https://www.datadoghq.com/) Copyright 2025-Present Datadog, Inc.

package cli

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/DataDog/kangal/internal/registry"
)

// sinceUnits maps the accepted --since suffixes to their durations. A day is
// always 24 hours, also when the clocks change.
var sinceUnits = map[byte]time.Duration{
	'm': time.Minute,
	'h': time.Hour,
	'd': 24 * time.Hour,
}

// parseSince returns the start of the --since window in UTC. The value is an
// age before now ("90m", "12h", "7d"), a date ("2026-12-01", 00:00 UTC) or an
// RFC 3339 time.
func parseSince(s string, now time.Time) (time.Time, error) {
	trimmed := strings.TrimSpace(s)
	start, err := sinceStart(trimmed, now)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid start %q: %w", s, err)
	}
	if start.After(now) {
		return time.Time{}, fmt.Errorf("invalid start %q: the time is in the future", s)
	}
	if start.Unix() < 0 {
		return time.Time{}, fmt.Errorf("invalid start %q: the time is before 1970", s)
	}
	return start.UTC(), nil
}

func sinceStart(s string, now time.Time) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	errFormat := errors.New("use an age such as 12h or 7d, a date such as 2026-12-01, or an RFC 3339 time")
	if len(s) < 2 {
		return time.Time{}, errFormat
	}
	unit, ok := sinceUnits[s[len(s)-1]]
	if !ok {
		return time.Time{}, errFormat
	}
	n, err := strconv.ParseUint(s[:len(s)-1], 10, 63)
	if err != nil {
		return time.Time{}, errFormat
	}
	if n == 0 {
		return time.Time{}, errors.New("the age must be greater than 0")
	}
	if n > uint64(math.MaxInt64/unit) {
		return time.Time{}, errors.New("the age is too large")
	}
	return now.Add(-time.Duration(n) * unit), nil
}

// validateSince rejects --since when no selected module applies it. Only the
// large-output modules do. Without this check, an operator could think that a
// full collection has a window.
func validateSince(opts Opts) error {
	if opts.Since.IsZero() || len(opts.Modules) == 0 {
		return nil
	}
	for _, name := range registry.ResolveModules(opts.Modules) {
		if isLargeOutput(name) {
			return nil
		}
	}
	return fmt.Errorf("--since applies only to %s; select one of these modules, or remove --since", strings.Join(largeOutputModules, ", "))
}
