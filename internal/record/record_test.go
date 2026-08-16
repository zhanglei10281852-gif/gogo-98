package record

import (
	"reflect"
	"strings"
	"testing"
)

func TestDefaultDialect(t *testing.T) {
	dialect := DefaultDialect()
	if dialect.Delimiter != '\t' || dialect.Quote != '"' || dialect.Escape != '\\' {
		t.Fatalf("DefaultDialect = %+v, want tab separated with double quotes", dialect)
	}
	if dialect.Trim || dialect.Header {
		t.Fatalf("DefaultDialect must not trim or expect a header")
	}
	if err := dialect.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestDialectValidate(t *testing.T) {
	cases := []Dialect{
		{},
		{Delimiter: ',', Quote: ','},
		{Delimiter: ',', Escape: ','},
	}
	for _, dialect := range cases {
		if err := dialect.Validate(); err == nil {
			t.Fatalf("Validate(%+v) = nil error, want a failure", dialect)
		}
	}
}

func TestSplitPlainFields(t *testing.T) {
	fields, err := Split("a\tb\tc", DefaultDialect())
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if !reflect.DeepEqual(fields, []string{"a", "b", "c"}) {
		t.Fatalf("Split = %v", fields)
	}
}

func TestSplitEmptyFields(t *testing.T) {
	fields, err := Split("a\t\tc\t", DefaultDialect())
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if !reflect.DeepEqual(fields, []string{"a", "", "c", ""}) {
		t.Fatalf("Split = %v, want the empty fields kept", fields)
	}
}

func TestSplitEscapePassesTheNextCharacterThrough(t *testing.T) {
	dialect := Dialect{Delimiter: '|', Quote: '"', Escape: '\\'}
	fields, err := Split(`a\|b|c`, dialect)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if !reflect.DeepEqual(fields, []string{"a|b", "c"}) {
		t.Fatalf("Split = %v, want an escaped delimiter to stay inside the field", fields)
	}
}

func TestSplitStripsQuotes(t *testing.T) {
	fields, err := Split("\"alpha\"\tbeta", DefaultDialect())
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if !reflect.DeepEqual(fields, []string{"alpha", "beta"}) {
		t.Fatalf("Split = %v, want the quotes removed", fields)
	}
}

func TestSplitDoubledQuoteIsALiteralQuote(t *testing.T) {
	fields, err := Split("\"a\"\"b\"\tc", DefaultDialect())
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if !reflect.DeepEqual(fields, []string{`a"b`, "c"}) {
		t.Fatalf("Split = %v, want a doubled quote to become one quote", fields)
	}
}

func TestSplitReportsBrokenLines(t *testing.T) {
	if _, err := Split(`a\`, DefaultDialect()); err == nil {
		t.Fatalf("a dangling escape must be reported")
	}
	if _, err := Split(`"unterminated`, DefaultDialect()); err == nil {
		t.Fatalf("a line that ends inside a quoted field must be reported")
	}
	if _, err := Split("a,b", Dialect{Delimiter: ',', Quote: ','}); err == nil {
		t.Fatalf("Split must validate the dialect")
	}
}

func TestSplitTrim(t *testing.T) {
	dialect := DefaultDialect()
	dialect.Trim = true
	fields, err := Split("  a  \t b\tc ", dialect)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if !reflect.DeepEqual(fields, []string{"a", "b", "c"}) {
		t.Fatalf("Split = %v, want every field trimmed", fields)
	}
}

func TestSplitWithoutQuotingKeepsQuotes(t *testing.T) {
	dialect := Dialect{Delimiter: '\t'}
	fields, err := Split(`"a"	b`, dialect)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if !reflect.DeepEqual(fields, []string{`"a"`, "b"}) {
		t.Fatalf("Split = %v, want the quotes kept when quoting is off", fields)
	}
}

func TestJoinQuotesOnlyWhatItMustQuote(t *testing.T) {
	dialect := DefaultDialect()
	if got, want := Join([]string{"a", "b"}, dialect), "a\tb"; got != want {
		t.Fatalf("Join = %q, want %q", got, want)
	}
	if got, want := Join([]string{"a\tb", "c"}, dialect), "\"a\tb\"\tc"; got != want {
		t.Fatalf("Join = %q, want the field with a delimiter quoted", got)
	}
	if got, want := Join([]string{`say "hi"`}, dialect), `"say ""hi"""`; got != want {
		t.Fatalf("Join = %q, want %q", got, want)
	}
	if got, want := Join([]string{"a\nb"}, dialect), "\"a\nb\""; got != want {
		t.Fatalf("Join = %q, want a field with a newline quoted", got)
	}
	plain := Dialect{Delimiter: '\t'}
	if got, want := Join([]string{"a\tb"}, plain), "a\tb"; got != want {
		t.Fatalf("Join without a quote character cannot quote, got %q", got)
	}
}

func TestReadStringSkipsBlankLinesAndCountsLines(t *testing.T) {
	table, err := ReadString("a\tb\n\n\nc\td\r\n", DefaultDialect())
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if len(table.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(table.Records))
	}
	if table.Header != nil {
		t.Fatalf("Header = %v, want none without the header option", table.Header)
	}
	if table.Records[0].Line != 1 || table.Records[1].Line != 4 {
		t.Fatalf("lines = %d and %d, want 1 and 4",
			table.Records[0].Line, table.Records[1].Line)
	}
	if got := table.Records[1].Raw; got != "c\td" {
		t.Fatalf("Raw = %q, want the carriage return removed", got)
	}
}

func TestReadStringHeader(t *testing.T) {
	dialect := DefaultDialect()
	dialect.Header = true
	table, err := ReadString("id\tname\n1\talpha\n2\tbeta\n", dialect)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if !reflect.DeepEqual(table.Header, []string{"id", "name"}) {
		t.Fatalf("Header = %v", table.Header)
	}
	if len(table.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(table.Records))
	}
	if table.Records[0].Line != 2 {
		t.Fatalf("the first record is on line %d, want 2", table.Records[0].Line)
	}
}

func TestReadReportsABrokenLine(t *testing.T) {
	if _, err := ReadString("a\tb\n\"open\n", DefaultDialect()); err == nil {
		t.Fatalf("a broken line must be reported")
	} else if !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("error = %v, want the line number", err)
	}
	if _, err := Read(strings.NewReader("a"), Dialect{}); err == nil {
		t.Fatalf("Read must validate the dialect")
	}
}

func TestRecordFieldAndWidth(t *testing.T) {
	item := Record{Fields: []string{"a", "b"}}
	if item.Width() != 2 {
		t.Fatalf("Width = %d, want 2", item.Width())
	}
	if got := item.Field(1); got != "b" {
		t.Fatalf("Field(1) = %q, want b", got)
	}
	for _, index := range []int{-1, 2, 99} {
		if got := item.Field(index); got != "" {
			t.Fatalf("Field(%d) = %q, want the empty string", index, got)
		}
	}
}

func TestRecordCloneIsIndependent(t *testing.T) {
	item := Record{Line: 3, Fields: []string{"a", "b"}}
	clone := item.Clone()
	clone.Fields[0] = "changed"
	if item.Fields[0] != "a" {
		t.Fatalf("Clone shares its fields with the original")
	}
	if clone.Line != 3 {
		t.Fatalf("Clone lost the line number")
	}
}

func TestTableWidthAndRagged(t *testing.T) {
	table, err := ReadString("a\tb\nc\td\te\n", DefaultDialect())
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if got := table.Width(); got != 3 {
		t.Fatalf("Width = %d, want 3", got)
	}
	if !table.Ragged() {
		t.Fatalf("Ragged = false, want true")
	}
	even, err := ReadString("a\tb\nc\td\n", DefaultDialect())
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if even.Ragged() {
		t.Fatalf("Ragged = true, want false")
	}
	if (Table{}).Ragged() {
		t.Fatalf("an empty table is not ragged")
	}
}

func TestTableCloneIsIndependent(t *testing.T) {
	dialect := DefaultDialect()
	dialect.Header = true
	table, err := ReadString("id\tname\n1\talpha\n", dialect)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	clone := table.Clone()
	clone.Header[0] = "changed"
	clone.Records[0].Fields[0] = "changed"
	if table.Header[0] != "id" || table.Records[0].Fields[0] != "1" {
		t.Fatalf("Clone shares storage with the original")
	}
}

func TestTableColumnName(t *testing.T) {
	dialect := DefaultDialect()
	dialect.Header = true
	table, err := ReadString("id\tname\n1\talpha\n", dialect)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if got := table.ColumnName(1); got != "name" {
		t.Fatalf("ColumnName(1) = %q, want name", got)
	}
	if got := table.ColumnName(4); got != "5" {
		t.Fatalf("ColumnName(4) = %q, want the positional label 5", got)
	}
	plain, err := ReadString("1\talpha\n", DefaultDialect())
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if got := plain.ColumnName(0); got != "1" {
		t.Fatalf("ColumnName(0) without a header = %q, want 1", got)
	}
}

func TestTableColumnDistinctAndCounts(t *testing.T) {
	table, err := ReadString("east\t1\nwest\t2\neast\t3\nnorth\n", DefaultDialect())
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if got := table.Column(0); !reflect.DeepEqual(got, []string{"east", "west", "east", "north"}) {
		t.Fatalf("Column(0) = %v", got)
	}
	if got := table.Column(1); !reflect.DeepEqual(got, []string{"1", "2", "3", ""}) {
		t.Fatalf("Column(1) = %v, want a narrow record padded with an empty string", got)
	}
	if got := table.Distinct(0); !reflect.DeepEqual(got, []string{"east", "west", "north"}) {
		t.Fatalf("Distinct = %v, want first appearance order", got)
	}
	counts := table.Counts(0)
	if counts["east"] != 2 || counts["west"] != 1 || counts["north"] != 1 {
		t.Fatalf("Counts = %v", counts)
	}
	if got := SortedKeys(counts); !reflect.DeepEqual(got, []string{"east", "north", "west"}) {
		t.Fatalf("SortedKeys = %v", got)
	}
}

func TestTableWriteAndString(t *testing.T) {
	dialect := DefaultDialect()
	dialect.Header = true
	table, err := ReadString("id\tname\n1\talpha\n2\tbeta\n", dialect)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	want := "id\tname\n1\talpha\n2\tbeta\n"
	if got := table.String(); got != want {
		t.Fatalf("String = %q, want %q", got, want)
	}
	var builder strings.Builder
	if err := table.Write(&builder); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if builder.String() != want {
		t.Fatalf("Write = %q, want %q", builder.String(), want)
	}
	plain, err := ReadString("1\talpha\n", DefaultDialect())
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	if got := plain.String(); got != "1\talpha\n" {
		t.Fatalf("String without a header = %q", got)
	}
}
