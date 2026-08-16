package sortkey

import (
	"reflect"
	"testing"
)

func TestParseKeys(t *testing.T) {
	cases := []struct {
		expression string
		want       []Key
	}{
		{"1", []Key{{Column: 1, Mode: ModeLexical, Text: "1"}}},
		{"2n", []Key{{Column: 2, Mode: ModeNumeric, Text: "2n"}}},
		{"12v", []Key{{Column: 12, Mode: ModeVersion, Text: "12v"}}},
		{"3l", []Key{{Column: 3, Mode: ModeLength, Text: "3l"}}},
		{"4f", []Key{{Column: 4, Mode: ModeLexical, Fold: true, Text: "4f"}}},
		{"5r", []Key{{Column: 5, Mode: ModeLexical, Reverse: true, Text: "5r"}}},
		{"3:v:f:r", []Key{{Column: 3, Mode: ModeVersion, Fold: true, Reverse: true, Text: "3:v:f:r"}}},
		{"2n, 1", []Key{
			{Column: 2, Mode: ModeNumeric, Text: "2n"},
			{Column: 1, Mode: ModeLexical, Text: "1"},
		}},
	}
	for _, item := range cases {
		spec, err := Parse(item.expression)
		if err != nil {
			t.Fatalf("Parse(%q): %v", item.expression, err)
		}
		if !reflect.DeepEqual(spec.Keys, item.want) {
			t.Fatalf("Parse(%q) keys = %+v, want %+v", item.expression, spec.Keys, item.want)
		}
	}
}

func TestParseRejectsBadSpecifications(t *testing.T) {
	for _, expression := range []string{"", "  ", "n", "0", "0n", "2x", "1,,2", "-1", "r2"} {
		if _, err := Parse(expression); err == nil {
			t.Fatalf("Parse(%q) = nil error, want a failure", expression)
		}
	}
}

func TestCompareLexical(t *testing.T) {
	spec, err := Parse("1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := spec.Compare([]string{"apple"}, []string{"banana"}); got >= 0 {
		t.Fatalf("apple before banana = %d, want a negative result", got)
	}
	if got := spec.Compare([]string{"pear"}, []string{"pear"}); got != 0 {
		t.Fatalf("equal values = %d, want 0", got)
	}
	if got := spec.Compare([]string{"10"}, []string{"9"}); got >= 0 {
		t.Fatalf("lexical 10 before 9 = %d, want a negative result", got)
	}
}

func TestCompareNumeric(t *testing.T) {
	spec, err := Parse("1n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := spec.Compare([]string{"9"}, []string{"10"}); got >= 0 {
		t.Fatalf("numeric 9 before 10 = %d, want a negative result", got)
	}
	if got := spec.Compare([]string{"1,200"}, []string{"300"}); got <= 0 {
		t.Fatalf("thousands comma not tolerated: %d", got)
	}
	if got := spec.Compare([]string{" 4.5 "}, []string{"4.5"}); got != 0 {
		t.Fatalf("surrounding spaces not tolerated: %d", got)
	}
	if got := spec.Compare([]string{"pending"}, []string{"7"}); got >= 0 {
		t.Fatalf("a label must sort before a number, got %d", got)
	}
	if got := spec.Compare([]string{"pending"}, []string{"queued"}); got >= 0 {
		t.Fatalf("two labels fall back to text, got %d", got)
	}
}

func TestCompareVersion(t *testing.T) {
	spec, err := Parse("1v")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := spec.Compare([]string{"1.9"}, []string{"1.10"}); got >= 0 {
		t.Fatalf("1.9 before 1.10 = %d, want a negative result", got)
	}
	if got := spec.Compare([]string{"2.0"}, []string{"1.10"}); got <= 0 {
		t.Fatalf("2.0 after 1.10 = %d, want a positive result", got)
	}
	if got := spec.Compare([]string{"1.2"}, []string{"1.2"}); got != 0 {
		t.Fatalf("equal versions = %d, want 0", got)
	}
	if got := spec.Compare([]string{"1.2"}, []string{"1.2.1"}); got >= 0 {
		t.Fatalf("a shorter version sorts first, got %d", got)
	}
}

func TestCompareLengthAndFold(t *testing.T) {
	length, err := Parse("1l")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := length.Compare([]string{"bb"}, []string{"aaa"}); got >= 0 {
		t.Fatalf("a shorter value sorts first in length mode, got %d", got)
	}
	if got := length.Compare([]string{"bb"}, []string{"aa"}); got <= 0 {
		t.Fatalf("equal lengths fall back to text, got %d", got)
	}
	fold, err := Parse("1f")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := fold.Compare([]string{"ABC"}, []string{"abc"}); got != 0 {
		t.Fatalf("folded comparison = %d, want 0", got)
	}
}

func TestCompareUsesKeysInOrder(t *testing.T) {
	spec, err := Parse("2n,1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := spec.Compare([]string{"zeta", "1"}, []string{"alpha", "2"}); got >= 0 {
		t.Fatalf("the first key decides, got %d", got)
	}
	if got := spec.Compare([]string{"zeta", "2"}, []string{"alpha", "2"}); got <= 0 {
		t.Fatalf("the second key breaks the tie, got %d", got)
	}
}

func TestCompareTreatsMissingFieldsAsEmpty(t *testing.T) {
	spec, err := Parse("3")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := spec.Compare([]string{"a"}, []string{"a", "b"}); got != 0 {
		t.Fatalf("two records without column 3 = %d, want 0", got)
	}
	if got := spec.Compare([]string{"a"}, []string{"a", "b", "c"}); got >= 0 {
		t.Fatalf("a missing column sorts before a present one, got %d", got)
	}
}

func TestSortIsStable(t *testing.T) {
	spec, err := Parse("1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rows := [][]string{
		{"b", "1"}, {"a", "2"}, {"b", "3"}, {"a", "4"}, {"b", "5"},
		{"a", "6"}, {"b", "7"}, {"a", "8"}, {"b", "9"}, {"a", "10"},
	}
	spec.Sort(rows)
	want := [][]string{
		{"a", "2"}, {"a", "4"}, {"a", "6"}, {"a", "8"}, {"a", "10"},
		{"b", "1"}, {"b", "3"}, {"b", "5"}, {"b", "7"}, {"b", "9"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("Sort = %v, want the input order kept within each key: %v", rows, want)
	}
}

func TestSortedLeavesTheInputAlone(t *testing.T) {
	spec, err := Parse("1n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rows := [][]string{{"3"}, {"1"}, {"2"}}
	sorted := spec.Sorted(rows)
	if !reflect.DeepEqual(rows, [][]string{{"3"}, {"1"}, {"2"}}) {
		t.Fatalf("Sorted modified its input: %v", rows)
	}
	if !reflect.DeepEqual(sorted, [][]string{{"1"}, {"2"}, {"3"}}) {
		t.Fatalf("Sorted = %v, want ascending", sorted)
	}
}

func TestIsSorted(t *testing.T) {
	spec, err := Parse("1n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !spec.IsSorted([][]string{{"1"}, {"2"}, {"2"}, {"10"}}) {
		t.Fatalf("ascending rows reported as unsorted")
	}
	if spec.IsSorted([][]string{{"2"}, {"1"}}) {
		t.Fatalf("descending rows reported as sorted")
	}
	if !spec.IsSorted(nil) {
		t.Fatalf("an empty input is sorted")
	}
}

func TestDescribeAndWidest(t *testing.T) {
	spec, err := Parse("3nr,1f")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := "column 3 (numeric, reversed) then column 1 (lexical, folded)"
	if got := spec.Describe(); got != want {
		t.Fatalf("Describe = %q, want %q", got, want)
	}
	if got := spec.Widest(); got != 3 {
		t.Fatalf("Widest = %d, want 3", got)
	}
}
