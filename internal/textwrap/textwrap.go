// Package textwrap lays out help text and tables.
//
// Every width here is counted in runes rather than bytes, because a help screen
// that lines up for ASCII and falls apart for anything else is a help screen that
// only looks finished. Existing newlines in the input are respected: a wrapped
// paragraph never joins two lines the author deliberately separated.
package textwrap

import (
	"fmt"
	"strings"
)

// DefaultWidth is the column a help screen wraps at.
const DefaultWidth = 80

// Width returns the display width of a string, counted in runes.
func Width(text string) int { return len([]rune(text)) }

// Pad right-pads text to width, leaving longer text alone.
func Pad(text string, width int) string {
	missing := width - Width(text)
	if missing <= 0 {
		return text
	}
	return text + strings.Repeat(" ", missing)
}

// PadLeft left-pads text to width, which is what a numeric column wants.
func PadLeft(text string, width int) string {
	missing := width - Width(text)
	if missing <= 0 {
		return text
	}
	return strings.Repeat(" ", missing) + text
}

// Truncate shortens text to width, marking the cut with an ellipsis when there is
// room for one.
func Truncate(text string, width int) string {
	runes := []rune(text)
	if width <= 0 {
		return ""
	}
	if len(runes) <= width {
		return text
	}
	if width <= 3 {
		return string(runes[:width])
	}
	return string(runes[:width-3]) + "..."
}

// Wrap breaks text into lines no wider than width, splitting on spaces and keeping
// the line breaks the input already had. A word longer than the whole width is
// placed on a line of its own rather than being cut.
func Wrap(text string, width int) []string {
	if width <= 0 {
		width = DefaultWidth
	}
	out := []string{}
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		current := words[0]
		for _, word := range words[1:] {
			if Width(current)+1+Width(word) <= width {
				current += " " + word
				continue
			}
			out = append(out, current)
			current = word
		}
		out = append(out, current)
	}
	return out
}

// Indent prefixes every line of text with the given prefix, leaving empty lines
// empty so an indented block has no trailing spaces.
func Indent(text, prefix string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if line == "" {
			continue
		}
		lines[index] = prefix + line
	}
	return strings.Join(lines, "\n")
}

// WrapIndent wraps text and indents every line after the first, which is the shape
// a flag description takes next to its flag name.
func WrapIndent(text string, width int, hanging int) string {
	lines := Wrap(text, width-hanging)
	prefix := strings.Repeat(" ", hanging)
	for index := 1; index < len(lines); index++ {
		lines[index] = prefix + lines[index]
	}
	return strings.Join(lines, "\n")
}

// Alignment says how a column is padded.
type Alignment int

// The alignments.
const (
	AlignLeft Alignment = iota
	AlignRight
)

// Table lays out rows in aligned columns.
type Table struct {
	Header     []string
	Rows       [][]string
	Alignments []Alignment
	Gap        int
}

// Widths returns the width of every column, taking the header into account.
func (t Table) Widths() []int {
	columns := len(t.Header)
	for _, row := range t.Rows {
		if len(row) > columns {
			columns = len(row)
		}
	}
	widths := make([]int, columns)
	for index, cell := range t.Header {
		if Width(cell) > widths[index] {
			widths[index] = Width(cell)
		}
	}
	for _, row := range t.Rows {
		for index, cell := range row {
			if Width(cell) > widths[index] {
				widths[index] = Width(cell)
			}
		}
	}
	return widths
}

// Render lays the table out, separating columns by the gap and trimming the trailing
// padding of every line.
func (t Table) Render() string {
	gap := t.Gap
	if gap <= 0 {
		gap = 2
	}
	widths := t.Widths()
	separator := strings.Repeat(" ", gap)
	var builder strings.Builder
	writeRow := func(cells []string) {
		parts := make([]string, 0, len(widths))
		for index := range widths {
			cell := ""
			if index < len(cells) {
				cell = cells[index]
			}
			if t.alignment(index) == AlignRight {
				parts = append(parts, PadLeft(cell, widths[index]))
				continue
			}
			parts = append(parts, Pad(cell, widths[index]))
		}
		builder.WriteString(strings.TrimRight(strings.Join(parts, separator), " "))
		builder.WriteString("\n")
	}
	if len(t.Header) > 0 {
		writeRow(t.Header)
		rule := make([]string, len(widths))
		for index, width := range widths {
			rule[index] = strings.Repeat("-", width)
		}
		writeRow(rule)
	}
	for _, row := range t.Rows {
		writeRow(row)
	}
	return builder.String()
}

// alignment returns the alignment of one column, defaulting to the left.
func (t Table) alignment(index int) Alignment {
	if index < len(t.Alignments) {
		return t.Alignments[index]
	}
	return AlignLeft
}

// Bullets renders a list of items as an indented bulleted block.
func Bullets(items []string, width int) string {
	var builder strings.Builder
	for _, item := range items {
		wrapped := Wrap(item, width-2)
		for index, line := range wrapped {
			if index == 0 {
				fmt.Fprintf(&builder, "- %s\n", line)
				continue
			}
			fmt.Fprintf(&builder, "  %s\n", line)
		}
	}
	return builder.String()
}
