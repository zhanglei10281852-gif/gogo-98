package pipeline

import (
	"reflect"
	"strings"
	"testing"

	"Cutlass/internal/record"
)

func read(t *testing.T, text string) record.Table {
	t.Helper()
	table, err := record.ReadString(text, record.DefaultDialect())
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	return table
}

func rows(table record.Table) [][]string {
	out := make([][]string, 0, len(table.Records))
	for _, item := range table.Records {
		out = append(out, item.Fields)
	}
	return out
}

func TestNamesAndKinds(t *testing.T) {
	if got := Names(); !reflect.DeepEqual(got,
		[]string{"cut", "drop", "head", "reverse", "sort", "tail", "uniq"}) {
		t.Fatalf("Names = %v", got)
	}
	if got := len(Kinds()); got != 7 {
		t.Fatalf("Kinds = %d, want 7", got)
	}
}

func TestParseStages(t *testing.T) {
	line, err := Parse(" cut 1,3 | sort 2n | uniq | head 5 ")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(line.Stages) != 4 {
		t.Fatalf("stages = %d, want 4", len(line.Stages))
	}
	kinds := []StageKind{}
	for _, stage := range line.Stages {
		kinds = append(kinds, stage.Kind)
	}
	if !reflect.DeepEqual(kinds, []StageKind{StageCut, StageSort, StageUniq, StageHead}) {
		t.Fatalf("kinds = %v", kinds)
	}
	if got := line.Describe(); got != "cut 1,3 | sort 2n | uniq | head 5" {
		t.Fatalf("Describe = %q", got)
	}
}

func TestParseFillsTheSortDefault(t *testing.T) {
	line, err := Parse("sort")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := line.Stages[0].Argument; got != "1" {
		t.Fatalf("argument = %q, want the default of 1", got)
	}
	bare, err := Parse("uniq")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := bare.Stages[0].Argument; got != "" {
		t.Fatalf("argument = %q, want none", got)
	}
}

func TestParseRejectsBadPipelines(t *testing.T) {
	cases := []string{
		"", "   ", "cut 1 | ", "| cut 1",
		"nope", "cut", "cut 0", "cut 1 2",
		"sort 2x", "uniq 0", "head", "head x", "head -1", "reverse 3",
	}
	for _, expression := range cases {
		if _, err := Parse(expression); err == nil {
			t.Fatalf("Parse(%q) = nil error, want a failure", expression)
		}
	}
}

func TestApplyCut(t *testing.T) {
	table := read(t, "alpha\tbeta\tgamma\tdelta\n")
	line, err := Parse("cut 2,4")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(table)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := rows(result.Table); !reflect.DeepEqual(got, [][]string{{"beta", "delta"}}) {
		t.Fatalf("cut = %v", got)
	}
	if got := rows(table); !reflect.DeepEqual(got, [][]string{{"alpha", "beta", "gamma", "delta"}}) {
		t.Fatalf("Apply modified the input table: %v", got)
	}
}

func TestApplySort(t *testing.T) {
	table := read(t, "x\t3\ny\t1\nz\t2\n")
	line, err := Parse("sort 2n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(table)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := [][]string{{"y", "1"}, {"z", "2"}, {"x", "3"}}
	if got := rows(result.Table); !reflect.DeepEqual(got, want) {
		t.Fatalf("sort = %v, want %v", got, want)
	}
}

func TestApplySortKeepsTheInputOrderOfEqualRecords(t *testing.T) {
	table := read(t, "b\t1\na\t1\nc\t1\n")
	line, err := Parse("sort 2n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(table)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := [][]string{{"b", "1"}, {"a", "1"}, {"c", "1"}}
	if got := rows(result.Table); !reflect.DeepEqual(got, want) {
		t.Fatalf("sort = %v, want the input order kept: %v", got, want)
	}
}

func TestApplyUniq(t *testing.T) {
	table := read(t, "a\tb\na\tb\nc\td\n")
	line, err := Parse("uniq")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(table)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := [][]string{{"a", "b"}, {"c", "d"}}
	if got := rows(result.Table); !reflect.DeepEqual(got, want) {
		t.Fatalf("uniq = %v, want %v", got, want)
	}
}

func TestApplyUniqOnSelectedFields(t *testing.T) {
	table := read(t, "a\t1\na\t2\nb\t3\n")
	line, err := Parse("uniq 1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(table)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := [][]string{{"a", "1"}, {"b", "3"}}
	if got := rows(result.Table); !reflect.DeepEqual(got, want) {
		t.Fatalf("uniq 1 = %v, want %v", got, want)
	}
}

func TestApplyHeadTailDropAndReverse(t *testing.T) {
	table := read(t, "1\n2\n3\n4\n")
	cases := []struct {
		expression string
		want       [][]string
	}{
		{"head 2", [][]string{{"1"}, {"2"}}},
		{"head 9", [][]string{{"1"}, {"2"}, {"3"}, {"4"}}},
		{"head 0", [][]string{}},
		{"tail 2", [][]string{{"3"}, {"4"}}},
		{"tail 9", [][]string{{"1"}, {"2"}, {"3"}, {"4"}}},
		{"drop 3", [][]string{{"4"}}},
		{"drop 9", [][]string{}},
		{"reverse", [][]string{{"4"}, {"3"}, {"2"}, {"1"}}},
	}
	for _, item := range cases {
		line, err := Parse(item.expression)
		if err != nil {
			t.Fatalf("Parse(%q): %v", item.expression, err)
		}
		result, err := line.Apply(table)
		if err != nil {
			t.Fatalf("Apply(%q): %v", item.expression, err)
		}
		if got := rows(result.Table); !reflect.DeepEqual(got, item.want) {
			t.Fatalf("%s = %v, want %v", item.expression, got, item.want)
		}
	}
}

func TestApplyChainsStagesAndReportsEachOne(t *testing.T) {
	table := read(t, "x\t3\ny\t1\nz\t2\nz\t2\n")
	line, err := Parse("uniq | sort 2n | head 2")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(table)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := [][]string{{"y", "1"}, {"z", "2"}}
	if got := rows(result.Table); !reflect.DeepEqual(got, want) {
		t.Fatalf("pipeline = %v, want %v", got, want)
	}
	if len(result.Steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(result.Steps))
	}
	first := result.Steps[0]
	if first.Stage != "uniq" || first.RecordsIn != 4 || first.RecordsOut != 3 {
		t.Fatalf("first step = %+v", first)
	}
	if first.WidthIn != 2 || first.WidthOut != 2 {
		t.Fatalf("first step widths = %d and %d, want 2 and 2", first.WidthIn, first.WidthOut)
	}
	last := result.Steps[2]
	if last.RecordsIn != 3 || last.RecordsOut != 2 {
		t.Fatalf("last step = %+v", last)
	}
	if !strings.Contains(result.Explanation, "3 stage(s) took 4 record(s) to 2") {
		t.Fatalf("Explanation = %q", result.Explanation)
	}
	for _, step := range result.Steps {
		if step.Explanation == "" {
			t.Fatalf("step %q has no explanation", step.Stage)
		}
	}
}

func TestApplyKeepsTheHeader(t *testing.T) {
	dialect := record.DefaultDialect()
	dialect.Header = true
	table, err := record.ReadString("id\tvalue\n1\t9\n2\t8\n", dialect)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	line, err := Parse("sort 2n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(table)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !reflect.DeepEqual(result.Table.Header, []string{"id", "value"}) {
		t.Fatalf("Header = %v", result.Table.Header)
	}
	if got := rows(result.Table); !reflect.DeepEqual(got, [][]string{{"2", "8"}, {"1", "9"}}) {
		t.Fatalf("sorted records = %v", got)
	}
}

func TestApplyOnAnEmptyTable(t *testing.T) {
	line, err := Parse("sort 1 | uniq | head 3")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	result, err := line.Apply(record.Table{})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(result.Table.Records) != 0 {
		t.Fatalf("records = %d, want 0", len(result.Table.Records))
	}
	if len(result.Steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(result.Steps))
	}
}

func TestWidest(t *testing.T) {
	cases := map[string]int{
		"cut 1,5":                 5,
		"cut 1,5 | sort 3n":       5,
		"sort 7n":                 7,
		"uniq 4":                  4,
		"head 9":                  0,
		"cut 3- | sort 2n":        3,
		"reverse":                 0,
		"cut 1 | uniq 2 | drop 1": 2,
	}
	for expression, want := range cases {
		line, err := Parse(expression)
		if err != nil {
			t.Fatalf("Parse(%q): %v", expression, err)
		}
		if got := line.Widest(); got != want {
			t.Fatalf("Parse(%q).Widest() = %d, want %d", expression, got, want)
		}
	}
}
