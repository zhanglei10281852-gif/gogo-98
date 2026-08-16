package textwrap

import (
	"reflect"
	"testing"
)

func TestWidthCountsRunes(t *testing.T) {
	cases := map[string]int{"": 0, "abc": 3, "héllo": 5, "日本語": 3}
	for text, want := range cases {
		if got := Width(text); got != want {
			t.Fatalf("Width(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestPadAndPadLeft(t *testing.T) {
	if got, want := Pad("ab", 5), "ab   "; got != want {
		t.Fatalf("Pad = %q, want %q", got, want)
	}
	if got, want := PadLeft("ab", 5), "   ab"; got != want {
		t.Fatalf("PadLeft = %q, want %q", got, want)
	}
	if got, want := Pad("abcdef", 3), "abcdef"; got != want {
		t.Fatalf("Pad must leave longer text alone, got %q", got)
	}
	if got, want := PadLeft("日本語", 5), "  日本語"; got != want {
		t.Fatalf("PadLeft counts runes, got %q, want %q", got, want)
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		text  string
		width int
		want  string
	}{
		{"abcdefghijkl", 10, "abcdefg..."},
		{"abc", 10, "abc"},
		{"abcde", 3, "abc"},
		{"abcde", 0, ""},
		{"abcde", -1, ""},
		{"abcde", 5, "abcde"},
	}
	for _, item := range cases {
		if got := Truncate(item.text, item.width); got != item.want {
			t.Fatalf("Truncate(%q, %d) = %q, want %q", item.text, item.width, got, item.want)
		}
	}
}

func TestWrap(t *testing.T) {
	if got := Wrap("hello world foo", 11); !reflect.DeepEqual(got, []string{"hello world", "foo"}) {
		t.Fatalf("Wrap = %v", got)
	}
	if got := Wrap("one\n\ntwo", 40); !reflect.DeepEqual(got, []string{"one", "", "two"}) {
		t.Fatalf("Wrap must keep the line breaks the input had, got %v", got)
	}
	if got := Wrap("aaaaaa bb", 3); !reflect.DeepEqual(got, []string{"aaaaaa", "bb"}) {
		t.Fatalf("a word wider than the width goes on its own line, got %v", got)
	}
	if got := Wrap("a b", 0); !reflect.DeepEqual(got, []string{"a b"}) {
		t.Fatalf("a width of 0 falls back to the default, got %v", got)
	}
}

func TestIndentLeavesEmptyLinesEmpty(t *testing.T) {
	if got, want := Indent("x\n\ny", "> "), "> x\n\n> y"; got != want {
		t.Fatalf("Indent = %q, want %q", got, want)
	}
}

func TestWrapIndentHangsEveryLineAfterTheFirst(t *testing.T) {
	if got, want := WrapIndent("a b c", 5, 2), "a b\n  c"; got != want {
		t.Fatalf("WrapIndent = %q, want %q", got, want)
	}
}

func TestTableWidths(t *testing.T) {
	table := Table{
		Header: []string{"a", "bb"},
		Rows:   [][]string{{"ccc", "d"}, {"e", "ff", "ggg"}},
	}
	if got := table.Widths(); !reflect.DeepEqual(got, []int{3, 2, 3}) {
		t.Fatalf("Widths = %v, want [3 2 3]", got)
	}
}

func TestTableRender(t *testing.T) {
	table := Table{
		Header: []string{"a", "bb"},
		Rows:   [][]string{{"ccc", "d"}},
		Gap:    2,
	}
	want := "a    bb\n---  --\nccc  d\n"
	if got := table.Render(); got != want {
		t.Fatalf("Render = %q, want %q", got, want)
	}
}

func TestTableRenderAlignsRightAndTrimsPadding(t *testing.T) {
	table := Table{
		Rows:       [][]string{{"ccc", "d"}, {"e", "ffff"}},
		Alignments: []Alignment{AlignLeft, AlignRight},
	}
	want := "ccc     d\ne    ffff\n"
	if got := table.Render(); got != want {
		t.Fatalf("Render = %q, want %q", got, want)
	}
}

func TestTableRenderPadsShortRows(t *testing.T) {
	table := Table{Rows: [][]string{{"a", "b"}, {"c"}}}
	want := "a  b\nc\n"
	if got := table.Render(); got != want {
		t.Fatalf("Render = %q, want %q", got, want)
	}
}

func TestBullets(t *testing.T) {
	got := Bullets([]string{"hello world", "short"}, 8)
	want := "- hello\n  world\n- short\n"
	if got != want {
		t.Fatalf("Bullets = %q, want %q", got, want)
	}
}
