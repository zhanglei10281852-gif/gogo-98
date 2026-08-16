package globmatch

import (
	"reflect"
	"testing"
)

func TestCompileRejectsBadPatterns(t *testing.T) {
	for _, text := range []string{"", "a\\", "[abc", "[z-a]", "prefix[", "[]"} {
		if _, err := Compile(text); err == nil {
			t.Fatalf("Compile(%q) = nil error, want a failure", text)
		}
	}
}

func TestMatchLiterals(t *testing.T) {
	pattern, err := Compile("report.tsv")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !pattern.Match("report.tsv") {
		t.Fatalf("a literal pattern must match itself")
	}
	if pattern.Match("report.tsv.bak") {
		t.Fatalf("a literal pattern must match the whole name")
	}
	if pattern.Match("report") {
		t.Fatalf("a literal pattern must not match a prefix of itself")
	}
	if !pattern.Literal() {
		t.Fatalf("Literal = false, want true")
	}
	if got := pattern.Prefix(); got != "report.tsv" {
		t.Fatalf("Prefix = %q, want the whole text", got)
	}
}

func TestMatchStarStopsAtTheSeparator(t *testing.T) {
	pattern, err := Compile("a*")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	cases := map[string]bool{
		"a":       true,
		"abc":     true,
		"a/bc":    false,
		"ba":      false,
		"abc/def": false,
	}
	for name, want := range cases {
		if got := pattern.Match(name); got != want {
			t.Fatalf("a* against %q = %t, want %t", name, got, want)
		}
	}
	if pattern.AnyDepth {
		t.Fatalf("a single star must not set AnyDepth")
	}
}

func TestMatchDoubleStarCrossesTheSeparator(t *testing.T) {
	pattern, err := Compile("**/*_test.go")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !pattern.AnyDepth {
		t.Fatalf("AnyDepth = false, want true")
	}
	cases := map[string]bool{
		"internal/cli/cli_test.go": true,
		"internal/cli_test.go":     true,
		"cli_test.go":              false,
		"internal/cli/cli.go":      false,
	}
	for name, want := range cases {
		if got := pattern.Match(name); got != want {
			t.Fatalf("**/*_test.go against %q = %t, want %t", name, got, want)
		}
	}
}

func TestMatchAnySingleCharacter(t *testing.T) {
	pattern, err := Compile("a?c")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !pattern.Match("abc") {
		t.Fatalf("a?c must match abc")
	}
	if pattern.Match("ac") {
		t.Fatalf("? must consume exactly one character")
	}
	if pattern.Match("a/c") {
		t.Fatalf("? must not match the separator")
	}
	if pattern.Literal() {
		t.Fatalf("Literal = true, want false for a pattern with a wildcard")
	}
}

func TestMatchCharacterClasses(t *testing.T) {
	class, err := Compile("[a-c]x")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	for name, want := range map[string]bool{"ax": true, "bx": true, "cx": true, "dx": false, "x": false} {
		if got := class.Match(name); got != want {
			t.Fatalf("[a-c]x against %q = %t, want %t", name, got, want)
		}
	}
	negated, err := Compile("[!ab]z")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	for name, want := range map[string]bool{"cz": true, "az": false, "bz": false, "/z": false} {
		if got := negated.Match(name); got != want {
			t.Fatalf("[!ab]z against %q = %t, want %t", name, got, want)
		}
	}
	mixed, err := Compile("[abx-z]")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	for name, want := range map[string]bool{"a": true, "b": true, "y": true, "c": false} {
		if got := mixed.Match(name); got != want {
			t.Fatalf("[abx-z] against %q = %t, want %t", name, got, want)
		}
	}
}

func TestMatchEscapes(t *testing.T) {
	pattern, err := Compile("a\\*b")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !pattern.Match("a*b") {
		t.Fatalf("an escaped star must match a literal star")
	}
	if pattern.Match("axxb") {
		t.Fatalf("an escaped star must not act as a wildcard")
	}
	if !pattern.Literal() {
		t.Fatalf("an escaped wildcard leaves the pattern literal")
	}
}

func TestPrefix(t *testing.T) {
	cases := map[string]string{
		"internal/*.go": "internal/",
		"*.go":          "",
		"exact":         "exact",
		"a?b":           "a",
	}
	for text, want := range cases {
		pattern, err := Compile(text)
		if err != nil {
			t.Fatalf("Compile(%q): %v", text, err)
		}
		if got := pattern.Prefix(); got != want {
			t.Fatalf("Compile(%q).Prefix() = %q, want %q", text, got, want)
		}
	}
}

func TestFilterKeepsInputOrder(t *testing.T) {
	pattern, err := Compile("*.tsv")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	names := []string{"b.tsv", "a.csv", "a.tsv", "notes.txt"}
	if got := pattern.Filter(names); !reflect.DeepEqual(got, []string{"b.tsv", "a.tsv"}) {
		t.Fatalf("Filter = %v, want [b.tsv a.tsv]", got)
	}
}

func TestCompileAllAndMatchAny(t *testing.T) {
	patterns, err := CompileAll([]string{"*.tsv", "*.csv"})
	if err != nil {
		t.Fatalf("CompileAll: %v", err)
	}
	if len(patterns) != 2 {
		t.Fatalf("patterns = %d, want 2", len(patterns))
	}
	if !MatchAny(patterns, "a.csv") {
		t.Fatalf("MatchAny must match the second pattern")
	}
	if MatchAny(patterns, "a.txt") {
		t.Fatalf("MatchAny must not match an unrelated name")
	}
	if MatchAny(nil, "a.csv") {
		t.Fatalf("MatchAny of no patterns must be false")
	}
	if _, err := CompileAll([]string{"*.tsv", "[bad"}); err == nil {
		t.Fatalf("CompileAll must report a bad pattern")
	}
}

func TestDescribe(t *testing.T) {
	pattern, err := Compile("a?*/**[x-z]")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	want := "literal(a) any star literal(/) double-star class[x-z]"
	if got := pattern.Describe(); got != want {
		t.Fatalf("Describe = %q, want %q", got, want)
	}
	negated, err := Compile("[!ab]")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if got, want := negated.Describe(), "negated-class[ab]"; got != want {
		t.Fatalf("Describe = %q, want %q", got, want)
	}
}
