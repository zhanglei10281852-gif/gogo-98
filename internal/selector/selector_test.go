package selector

import (
	"reflect"
	"testing"
)

func TestParseSingleIndex(t *testing.T) {
	parsed, err := Parse("3")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(parsed.Items))
	}
	item := parsed.Items[0]
	if item.From != 3 || item.To != 3 || item.OpenEnd {
		t.Fatalf("item = %+v, want From and To of 3", item)
	}
	if parsed.Complete {
		t.Fatalf("a single index must not be a complete selection")
	}
}

func TestParseShapes(t *testing.T) {
	cases := []struct {
		expression string
		want       []Item
	}{
		{"1", []Item{{From: 1, To: 1, Text: "1"}}},
		{"2-4", []Item{{From: 2, To: 4, Text: "2-4"}}},
		{"3-", []Item{{From: 3, OpenEnd: true, Text: "3-"}}},
		{"-1", []Item{{From: -1, To: -1, Text: "-1"}}},
		{"1, 3-5 ,-2", []Item{
			{From: 1, To: 1, Text: "1"},
			{From: 3, To: 5, Text: "3-5"},
			{From: -2, To: -2, Text: "-2"},
		}},
	}
	for _, item := range cases {
		parsed, err := Parse(item.expression)
		if err != nil {
			t.Fatalf("Parse(%q): %v", item.expression, err)
		}
		if !reflect.DeepEqual(parsed.Items, item.want) {
			t.Fatalf("Parse(%q) items = %+v, want %+v", item.expression, parsed.Items, item.want)
		}
	}
}

func TestParseStarIsComplete(t *testing.T) {
	parsed, err := Parse(" * ")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !parsed.Complete {
		t.Fatalf("* must parse as a complete selection")
	}
	if len(parsed.Items) != 0 {
		t.Fatalf("items = %d, want 0", len(parsed.Items))
	}
	if got := parsed.Resolve(3); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("Resolve = %v, want every column", got)
	}
}

func TestParseRejectsBadExpressions(t *testing.T) {
	for _, expression := range []string{"", "   ", "1,,2", "a", "0", "4-2", "0-3", "-0", "-a", "x-", "0-"} {
		if _, err := Parse(expression); err == nil {
			t.Fatalf("Parse(%q) = nil error, want a failure", expression)
		}
	}
}

func TestResolve(t *testing.T) {
	cases := []struct {
		expression string
		width      int
		want       []int
	}{
		{"1", 3, []int{0}},
		{"2-4", 6, []int{1, 2, 3}},
		{"3-", 5, []int{2, 3, 4}},
		{"-1", 4, []int{3}},
		{"-2", 4, []int{2}},
		{"3,1,3", 4, []int{2, 0}},
		{"9", 3, []int{}},
		{"2-9", 3, []int{1, 2}},
		{"-9", 3, []int{}},
		{"1", 0, []int{}},
		{"*", 0, []int{}},
	}
	for _, item := range cases {
		parsed, err := Parse(item.expression)
		if err != nil {
			t.Fatalf("Parse(%q): %v", item.expression, err)
		}
		got := parsed.Resolve(item.width)
		if !reflect.DeepEqual(got, item.want) {
			t.Fatalf("Parse(%q).Resolve(%d) = %v, want %v", item.expression, item.width, got, item.want)
		}
	}
}

func TestApplyReturnsSelectedFields(t *testing.T) {
	fields := []string{"alpha", "beta", "gamma", "delta"}
	cases := []struct {
		expression string
		want       []string
	}{
		{"1", []string{"alpha"}},
		{"2,4", []string{"beta", "delta"}},
		{"3-", []string{"gamma", "delta"}},
		{"-1", []string{"delta"}},
		{"*", []string{"alpha", "beta", "gamma", "delta"}},
		{"9", []string{}},
	}
	for _, item := range cases {
		parsed, err := Parse(item.expression)
		if err != nil {
			t.Fatalf("Parse(%q): %v", item.expression, err)
		}
		got := parsed.Apply(fields)
		if !reflect.DeepEqual(got, item.want) {
			t.Fatalf("Parse(%q).Apply = %v, want %v", item.expression, got, item.want)
		}
	}
}

func TestApplyLeavesTheInputAlone(t *testing.T) {
	fields := []string{"alpha", "beta", "gamma"}
	parsed, err := Parse("3,1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_ = parsed.Apply(fields)
	if !reflect.DeepEqual(fields, []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("the input record was modified: %v", fields)
	}
}

func TestComplement(t *testing.T) {
	parsed, err := Parse("1,3")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := parsed.Complement(4); !reflect.DeepEqual(got, []int{1, 3}) {
		t.Fatalf("Complement = %v, want [1 3]", got)
	}
	star, err := Parse("*")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := star.Complement(3); !reflect.DeepEqual(got, []int{}) {
		t.Fatalf("Complement of * = %v, want nothing", got)
	}
}

func TestDescribe(t *testing.T) {
	parsed, err := Parse("1,3")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := parsed.Describe(4), "1,3 over 4 column(s) selects 1,3"; got != want {
		t.Fatalf("Describe = %q, want %q", got, want)
	}
	narrow, err := Parse("9")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := narrow.Describe(3), "9 over 3 column(s) selects nothing"; got != want {
		t.Fatalf("Describe = %q, want %q", got, want)
	}
}

func TestWidest(t *testing.T) {
	cases := map[string]int{
		"1":      1,
		"2-7":    7,
		"3-":     3,
		"1,9,4":  9,
		"*":      0,
		"-1":     0,
		"2,-1,5": 5,
	}
	for expression, want := range cases {
		parsed, err := Parse(expression)
		if err != nil {
			t.Fatalf("Parse(%q): %v", expression, err)
		}
		if got := parsed.Widest(); got != want {
			t.Fatalf("Parse(%q).Widest() = %d, want %d", expression, got, want)
		}
	}
}

func TestSortedReturnsIncreasingIndices(t *testing.T) {
	parsed, err := Parse("-1,1,3")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := parsed.Sorted(4); !reflect.DeepEqual(got, []int{0, 2, 3}) {
		t.Fatalf("Sorted = %v, want [0 2 3]", got)
	}
	if got := parsed.Resolve(4); !reflect.DeepEqual(got, []int{3, 0, 2}) {
		t.Fatalf("Resolve = %v, want selection order [3 0 2]", got)
	}
}
