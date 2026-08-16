// Package selector parses and applies field selection expressions.
//
// The expression language is the one every field-cutting tool ends up with:
// comma separated items, each either a single index, a closed range, an open range,
// or an index counted from the end. Indices are one based because that is what a
// person reading a line of text counts, and negative indices count from the end so
// a caller can ask for the last column without knowing how many there are.
package selector

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Item is one parsed selection term.
type Item struct {
	// From and To are one based and inclusive. A negative value counts from the
	// end, so -1 is the last field.
	From int
	To   int
	// OpenEnd marks a term like "3-" that runs to the end of the record.
	OpenEnd bool
	// Text is the term as written, kept for error messages and reports.
	Text string
}

// Selection is a parsed expression.
type Selection struct {
	Items    []Item
	Text     string
	Complete bool
}

// Parse reads an expression such as "1,3-5,7-,-1".
func Parse(expression string) (Selection, error) {
	trimmed := strings.TrimSpace(expression)
	if trimmed == "" {
		return Selection{}, fmt.Errorf("a selection cannot be empty")
	}
	if trimmed == "*" {
		return Selection{Text: trimmed, Complete: true}, nil
	}
	out := Selection{Text: trimmed}
	for _, term := range strings.Split(trimmed, ",") {
		term = strings.TrimSpace(term)
		if term == "" {
			return Selection{}, fmt.Errorf("selection %q has an empty term", expression)
		}
		item, err := parseTerm(term)
		if err != nil {
			return Selection{}, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// parseTerm reads one comma separated term.
func parseTerm(term string) (Item, error) {
	// A leading minus is an index from the end, not an open start, so it is checked
	// before the range separator.
	if strings.HasPrefix(term, "-") {
		number, err := strconv.Atoi(term)
		if err != nil {
			return Item{}, fmt.Errorf("term %q is not an index from the end", term)
		}
		if number == 0 {
			return Item{}, fmt.Errorf("term %q must not be zero", term)
		}
		return Item{From: number, To: number, Text: term}, nil
	}
	if strings.HasSuffix(term, "-") {
		number, err := strconv.Atoi(strings.TrimSuffix(term, "-"))
		if err != nil {
			return Item{}, fmt.Errorf("term %q is not an open range", term)
		}
		if number < 1 {
			return Item{}, fmt.Errorf("term %q must start at 1 or more", term)
		}
		return Item{From: number, OpenEnd: true, Text: term}, nil
	}
	if position := strings.IndexByte(term, '-'); position > 0 {
		low, err := strconv.Atoi(term[:position])
		if err != nil {
			return Item{}, fmt.Errorf("term %q has a bad lower bound", term)
		}
		high, err := strconv.Atoi(term[position+1:])
		if err != nil {
			return Item{}, fmt.Errorf("term %q has a bad upper bound", term)
		}
		if low < 1 || high < 1 {
			return Item{}, fmt.Errorf("term %q must use indices of 1 or more", term)
		}
		if high < low {
			return Item{}, fmt.Errorf("term %q is inverted", term)
		}
		return Item{From: low, To: high, Text: term}, nil
	}
	number, err := strconv.Atoi(term)
	if err != nil {
		return Item{}, fmt.Errorf("term %q is not an index", term)
	}
	if number < 1 {
		return Item{}, fmt.Errorf("term %q must be 1 or more", term)
	}
	return Item{From: number, To: number, Text: term}, nil
}

// Resolve turns the selection into concrete zero based column indices for a record
// of the given width. Indices are returned in the order the expression named them,
// with duplicates removed, and out of range indices dropped rather than reported:
// a ragged file is normal and a missing column is simply absent.
func (s Selection) Resolve(width int) []int {
	if width <= 0 {
		return []int{}
	}
	if s.Complete {
		out := make([]int, 0, width)
		for index := 0; index < width; index++ {
			out = append(out, index)
		}
		return out
	}
	seen := make(map[int]bool, width)
	out := make([]int, 0, width)
	add := func(oneBased int) {
		if oneBased < 0 {
			oneBased = width + 1 + oneBased
		}
		if oneBased < 1 || oneBased > width {
			return
		}
		zeroBased := oneBased - 1
		if seen[zeroBased] {
			return
		}
		seen[zeroBased] = true
		out = append(out, zeroBased)
	}
	for _, item := range s.Items {
		switch {
		case item.OpenEnd:
			for index := item.From; index <= width; index++ {
				add(index)
			}
		case item.From < 0:
			add(item.From)
		default:
			for index := item.From; index <= item.To; index++ {
				add(index)
			}
		}
	}
	return out
}

// Apply returns the selected fields of a record in selection order. The result is
// a fresh slice, because a caller collecting one result per input line must not
// find every line holding the same fields.
func (s Selection) Apply(fields []string) []string {
	indices := s.Resolve(len(fields))
	out := make([]string, 0, len(indices))
	for _, index := range indices {
		out = append(out, fields[index])
	}
	return out
}

// Complement returns the columns the selection does not name, in increasing order.
func (s Selection) Complement(width int) []int {
	chosen := map[int]bool{}
	for _, index := range s.Resolve(width) {
		chosen[index] = true
	}
	out := make([]int, 0, width)
	for index := 0; index < width; index++ {
		if !chosen[index] {
			out = append(out, index)
		}
	}
	return out
}

// Describe renders the resolved selection for a report.
func (s Selection) Describe(width int) string {
	indices := s.Resolve(width)
	parts := make([]string, 0, len(indices))
	for _, index := range indices {
		parts = append(parts, strconv.Itoa(index+1))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%s over %d column(s) selects nothing", s.Text, width)
	}
	return fmt.Sprintf("%s over %d column(s) selects %s", s.Text, width, strings.Join(parts, ","))
}

// Widest returns the highest fixed index the expression names, which is what a
// caller needs to know whether a record is wide enough. An open ended term has no
// fixed upper bound and contributes only its start.
func (s Selection) Widest() int {
	widest := 0
	for _, item := range s.Items {
		for _, candidate := range []int{item.From, item.To} {
			if candidate > widest {
				widest = candidate
			}
		}
	}
	return widest
}

// Sorted returns the resolved indices in increasing order, which is the order a
// tool that preserves column order needs.
func (s Selection) Sorted(width int) []int {
	out := append([]int(nil), s.Resolve(width)...)
	sort.Ints(out)
	return out
}
