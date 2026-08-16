package sortkey

import (
	"reflect"
	"testing"
)

// TestReverseModifierOrdersOneKeyDownwards checks that the r modifier reverses the
// key it is attached to, both in a single comparison and in a whole sort.
func TestReverseModifierOrdersOneKeyDownwards(t *testing.T) {
	spec, err := Parse("2nr")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := spec.Compare([]string{"a", "7"}, []string{"b", "120"}); got <= 0 {
		t.Fatalf("Compare of 7 against 120 under 2nr = %d, want a positive result", got)
	}
	rows := [][]string{{"a", "7"}, {"b", "1200"}, {"c", "120"}}
	want := [][]string{{"b", "1200"}, {"c", "120"}, {"a", "7"}}
	if got := spec.Sorted(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("Sorted = %v, want %v", got, want)
	}
	if !spec.IsSorted(want) {
		t.Fatalf("IsSorted reported the descending rows as out of order")
	}
}
