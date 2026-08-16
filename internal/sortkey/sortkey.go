// Package sortkey parses multi-key sort specifications and applies them.
//
// A specification is a comma separated list of keys, each a column index followed
// by optional modifiers: n for numeric, v for version-like, l for length, f to fold
// case and r to reverse that key alone. Keys are compared in the order given and
// the sort is stable, so records that compare equal on every key come out in the
// order they went in. That last property is not a nicety: it is what makes a sort
// followed by another sort mean anything.
package sortkey

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Mode is how one key compares its values.
type Mode string

// The comparison modes.
const (
	ModeLexical Mode = "lexical"
	ModeNumeric Mode = "numeric"
	ModeVersion Mode = "version"
	ModeLength  Mode = "length"
)

// Key is one parsed sort key.
type Key struct {
	// Column is one based, as written by the user.
	Column  int
	Mode    Mode
	Fold    bool
	Reverse bool
	Text    string
}

// Spec is a whole specification.
type Spec struct {
	Keys []Key
	Text string
}

// Parse reads a specification such as "2n,1r" or "3:v,1:f:r".
func Parse(expression string) (Spec, error) {
	trimmed := strings.TrimSpace(expression)
	if trimmed == "" {
		return Spec{}, fmt.Errorf("a sort specification cannot be empty")
	}
	out := Spec{Text: trimmed}
	for _, term := range strings.Split(trimmed, ",") {
		term = strings.TrimSpace(term)
		if term == "" {
			return Spec{}, fmt.Errorf("specification %q has an empty key", expression)
		}
		key, err := parseKey(term)
		if err != nil {
			return Spec{}, err
		}
		out.Keys = append(out.Keys, key)
	}
	return out, nil
}

// parseKey reads one key term. The column may be followed by modifier letters
// directly or separated by colons, so both "2nr" and "2:n:r" mean the same thing.
func parseKey(term string) (Key, error) {
	key := Key{Mode: ModeLexical, Text: term}
	cleaned := strings.ReplaceAll(term, ":", "")
	digits := 0
	for digits < len(cleaned) && cleaned[digits] >= '0' && cleaned[digits] <= '9' {
		digits++
	}
	if digits == 0 {
		return Key{}, fmt.Errorf("key %q does not start with a column index", term)
	}
	column, err := strconv.Atoi(cleaned[:digits])
	if err != nil {
		return Key{}, fmt.Errorf("key %q has a bad column index", term)
	}
	if column < 1 {
		return Key{}, fmt.Errorf("key %q must name column 1 or higher", term)
	}
	key.Column = column
	for _, modifier := range cleaned[digits:] {
		switch modifier {
		case 'n':
			key.Mode = ModeNumeric
		case 'v':
			key.Mode = ModeVersion
		case 'l':
			key.Mode = ModeLength
		case 'f':
			key.Fold = true
		case 'r':
			key.Reverse = true
		default:
			return Key{}, fmt.Errorf("key %q has the unknown modifier %q", term, string(modifier))
		}
	}
	return key, nil
}

// Describe renders the specification for a report.
func (s Spec) Describe() string {
	parts := make([]string, 0, len(s.Keys))
	for _, key := range s.Keys {
		notes := []string{string(key.Mode)}
		if key.Fold {
			notes = append(notes, "folded")
		}
		if key.Reverse {
			notes = append(notes, "reversed")
		}
		parts = append(parts, fmt.Sprintf("column %d (%s)", key.Column, strings.Join(notes, ", ")))
	}
	return strings.Join(parts, " then ")
}

// Widest returns the highest column the specification names.
func (s Spec) Widest() int {
	widest := 0
	for _, key := range s.Keys {
		if key.Column > widest {
			widest = key.Column
		}
	}
	return widest
}

// Compare returns a negative number, zero or a positive number according to how
// two records order under the specification.
func (s Spec) Compare(left, right []string) int {
	for _, key := range s.Keys {
		index := key.Column - 1
		result := key.compare(field(left, index), field(right, index))
		if result != 0 {
			return result
		}
	}
	return 0
}

// field reads a column, treating a missing one as empty.
func field(fields []string, index int) string {
	if index < 0 || index >= len(fields) {
		return ""
	}
	return fields[index]
}

// compare applies one key to two values. The reverse modifier is applied last,
// so it flips the order this key imposes without touching the others; an equal
// pair stays equal, which keeps the sort stable.
func (k Key) compare(left, right string) int {
	if k.Fold {
		left = strings.ToLower(left)
		right = strings.ToLower(right)
	}
	var result int
	switch k.Mode {
	case ModeNumeric:
		result = compareNumeric(left, right)
	case ModeVersion:
		result = compareVersion(left, right)
	case ModeLength:
		if difference := len(left) - len(right); difference != 0 {
			result = sign(difference)
		} else {
			result = strings.Compare(left, right)
		}
	default:
		result = strings.Compare(left, right)
	}
	if k.Reverse {
		result = -result
	}
	return result
}

// compareNumeric orders two values as numbers. A value that is not a number sorts
// before every number, and two non-numbers fall back to a text comparison, so a
// column with a stray label still has a total order.
func compareNumeric(left, right string) int {
	leftValue, leftOK := parseNumber(left)
	rightValue, rightOK := parseNumber(right)
	switch {
	case leftOK && rightOK:
		switch {
		case leftValue < rightValue:
			return -1
		case leftValue > rightValue:
			return 1
		default:
			return 0
		}
	case leftOK:
		return 1
	case rightOK:
		return -1
	default:
		return strings.Compare(left, right)
	}
}

// parseNumber reads a number, tolerating surrounding spaces and thousands commas.
func parseNumber(value string) (float64, bool) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(value), ",", "")
	if cleaned == "" {
		return 0, false
	}
	parsed, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// compareVersion orders dotted version-like strings segment by segment, comparing
// numeric segments as numbers so 1.10 sorts after 1.9.
func compareVersion(left, right string) int {
	leftParts := strings.Split(left, ".")
	rightParts := strings.Split(right, ".")
	for index := 0; index < len(leftParts) || index < len(rightParts); index++ {
		leftPart, rightPart := "", ""
		if index < len(leftParts) {
			leftPart = leftParts[index]
		}
		if index < len(rightParts) {
			rightPart = rightParts[index]
		}
		leftNumber, leftOK := parseNumber(leftPart)
		rightNumber, rightOK := parseNumber(rightPart)
		if leftOK && rightOK {
			if leftNumber != rightNumber {
				return sign(int(leftNumber - rightNumber))
			}
			continue
		}
		if result := strings.Compare(leftPart, rightPart); result != 0 {
			return result
		}
	}
	return 0
}

// sign reduces a difference to -1, 0 or 1.
func sign(value int) int {
	switch {
	case value < 0:
		return -1
	case value > 0:
		return 1
	default:
		return 0
	}
}

// Sort orders the rows in place with a stable sort, so rows that compare equal keep
// their input order.
func (s Spec) Sort(rows [][]string) {
	sort.SliceStable(rows, func(a, b int) bool {
		return s.Compare(rows[a], rows[b]) < 0
	})
}

// Sorted returns a sorted copy, leaving the input order untouched.
func (s Spec) Sorted(rows [][]string) [][]string {
	out := make([][]string, len(rows))
	copy(out, rows)
	s.Sort(out)
	return out
}

// IsSorted reports whether the rows are already in order.
func (s Spec) IsSorted(rows [][]string) bool {
	for index := 1; index < len(rows); index++ {
		if s.Compare(rows[index-1], rows[index]) > 0 {
			return false
		}
	}
	return true
}
