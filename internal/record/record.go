// Package record splits delimited text into fields and puts it back together.
//
// Splitting is where a text tool earns its keep. A quoted field may contain the
// delimiter, a doubled quote inside a quoted field is a literal quote, and a
// backslash escape passes the next byte through untouched. Getting that wrong does
// not produce an error, it produces a file that is quietly one column wider on the
// rows that mattered.
package record

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strings"
)

// MaxLineBytes bounds a single input line.
const MaxLineBytes = 4 << 20

// Dialect describes how a stream is split.
type Dialect struct {
	Delimiter rune
	Quote     rune
	Escape    rune
	// Trim removes surrounding spaces from every field after splitting.
	Trim bool
	// Header treats the first record as column names.
	Header bool
}

// DefaultDialect is tab separated text with double quotes and backslash escapes.
func DefaultDialect() Dialect {
	return Dialect{Delimiter: '\t', Quote: '"', Escape: '\\'}
}

// Validate range checks a dialect.
func (d Dialect) Validate() error {
	if d.Delimiter == 0 {
		return fmt.Errorf("a dialect needs a delimiter")
	}
	if d.Quote != 0 && d.Quote == d.Delimiter {
		return fmt.Errorf("the quote and the delimiter cannot both be %q", d.Delimiter)
	}
	if d.Escape != 0 && d.Escape == d.Delimiter {
		return fmt.Errorf("the escape and the delimiter cannot both be %q", d.Delimiter)
	}
	return nil
}

// Record is one line of input split into fields.
type Record struct {
	Line   int
	Raw    string
	Fields []string
}

// Width is the number of fields.
func (r Record) Width() int { return len(r.Fields) }

// Field returns one field, or the empty string when the record is too narrow.
func (r Record) Field(index int) string {
	if index < 0 || index >= len(r.Fields) {
		return ""
	}
	return r.Fields[index]
}

// Clone returns an independent copy.
func (r Record) Clone() Record {
	out := r
	out.Fields = append([]string(nil), r.Fields...)
	return out
}

// Table is a parsed stream.
type Table struct {
	Dialect Dialect
	Header  []string
	Records []Record
}

// Width is the widest record in the table.
func (t Table) Width() int {
	widest := len(t.Header)
	for _, item := range t.Records {
		if item.Width() > widest {
			widest = item.Width()
		}
	}
	return widest
}

// Ragged reports whether the records disagree about their width.
func (t Table) Ragged() bool {
	if len(t.Records) == 0 {
		return false
	}
	width := t.Records[0].Width()
	for _, item := range t.Records[1:] {
		if item.Width() != width {
			return true
		}
	}
	return false
}

// Clone returns an independent copy of the table.
func (t Table) Clone() Table {
	out := t
	out.Header = append([]string(nil), t.Header...)
	out.Records = make([]Record, 0, len(t.Records))
	for _, item := range t.Records {
		out.Records = append(out.Records, item.Clone())
	}
	return out
}

// ColumnName returns the header name of a column, or a positional label when the
// table has no header.
func (t Table) ColumnName(index int) string {
	if index >= 0 && index < len(t.Header) {
		return t.Header[index]
	}
	return fmt.Sprintf("%d", index+1)
}

// Split breaks one line into fields according to the dialect.
func Split(line string, dialect Dialect) ([]string, error) {
	if err := dialect.Validate(); err != nil {
		return nil, err
	}
	fields := []string{}
	var current strings.Builder
	inQuotes := false
	runes := []rune(line)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		switch {
		case dialect.Escape != 0 && character == dialect.Escape:
			if index+1 >= len(runes) {
				return nil, fmt.Errorf("line ends with a dangling escape")
			}
			index++
			current.WriteRune(runes[index])
		case dialect.Quote != 0 && character == dialect.Quote:
			if inQuotes && index+1 < len(runes) && runes[index+1] == dialect.Quote {
				// A doubled quote inside a quoted field is a literal quote.
				current.WriteRune(dialect.Quote)
				index++
				continue
			}
			inQuotes = !inQuotes
		case character == dialect.Delimiter && !inQuotes:
			fields = append(fields, finish(current.String(), dialect))
			current.Reset()
		default:
			current.WriteRune(character)
		}
	}
	if inQuotes {
		return nil, fmt.Errorf("line ends inside a quoted field")
	}
	fields = append(fields, finish(current.String(), dialect))
	return fields, nil
}

// finish applies the trimming rule to one field.
func finish(field string, dialect Dialect) string {
	if dialect.Trim {
		return strings.TrimSpace(field)
	}
	return field
}

// Join renders fields back into a line, quoting only the fields that need it.
func Join(fields []string, dialect Dialect) string {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, quoteIfNeeded(field, dialect))
	}
	return strings.Join(parts, string(dialect.Delimiter))
}

// quoteIfNeeded wraps a field in quotes when it would otherwise be misread.
func quoteIfNeeded(field string, dialect Dialect) string {
	needs := strings.ContainsRune(field, dialect.Delimiter) ||
		(dialect.Quote != 0 && strings.ContainsRune(field, dialect.Quote)) ||
		strings.ContainsAny(field, "\r\n")
	if !needs || dialect.Quote == 0 {
		return field
	}
	quote := string(dialect.Quote)
	return quote + strings.ReplaceAll(field, quote, quote+quote) + quote
}

// Read parses a whole stream. Blank lines are skipped so a trailing newline does
// not become an empty record.
func Read(reader io.Reader, dialect Dialect) (Table, error) {
	if err := dialect.Validate(); err != nil {
		return Table{}, err
	}
	table := Table{Dialect: dialect}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), MaxLineBytes)
	line := 0
	for scanner.Scan() {
		line++
		raw := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(raw) == "" {
			continue
		}
		fields, err := Split(raw, dialect)
		if err != nil {
			return Table{}, fmt.Errorf("line %d: %w", line, err)
		}
		if dialect.Header && table.Header == nil {
			table.Header = fields
			continue
		}
		table.Records = append(table.Records, Record{Line: line, Raw: raw, Fields: fields})
	}
	if err := scanner.Err(); err != nil {
		return Table{}, fmt.Errorf("read: %w", err)
	}
	return table, nil
}

// ReadString parses a whole stream from a string.
func ReadString(text string, dialect Dialect) (Table, error) {
	return Read(strings.NewReader(text), dialect)
}

// Write renders a table, including its header when it has one.
func (t Table) Write(writer io.Writer) error {
	if len(t.Header) > 0 {
		if _, err := io.WriteString(writer, Join(t.Header, t.Dialect)+"\n"); err != nil {
			return err
		}
	}
	for _, item := range t.Records {
		if _, err := io.WriteString(writer, Join(item.Fields, t.Dialect)+"\n"); err != nil {
			return err
		}
	}
	return nil
}

// String renders a table as text.
func (t Table) String() string {
	var builder strings.Builder
	_ = t.Write(&builder)
	return builder.String()
}

// Column returns one column of the table, padding narrow records with the empty
// string so the result is always as long as the record list.
func (t Table) Column(index int) []string {
	out := make([]string, 0, len(t.Records))
	for _, item := range t.Records {
		out = append(out, item.Field(index))
	}
	return out
}

// Distinct returns the distinct values of a column in first appearance order.
func (t Table) Distinct(index int) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range t.Column(index) {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// Counts returns how often each value appears in a column, keyed by value.
func (t Table) Counts(index int) map[string]int {
	out := map[string]int{}
	for _, value := range t.Column(index) {
		out[value]++
	}
	return out
}

// SortedKeys returns the keys of a count map in order.
func SortedKeys(counts map[string]int) []string {
	out := make([]string, 0, len(counts))
	for key := range counts {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
