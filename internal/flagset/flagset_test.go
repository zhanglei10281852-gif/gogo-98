package flagset

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func newSet(t *testing.T) *Set {
	t.Helper()
	set := New("demo", "a set for the tests")
	set.SetEnvLookup(func(string) (string, bool) { return "", false })
	set.MustDeclare(Flag{Long: "header", Short: 'H', Kind: KindBool, Usage: "read a header"})
	set.MustDeclare(Flag{Long: "delimiter", Short: 'd', Kind: KindString,
		Usage: "field delimiter", Default: "\t", Placeholder: "CHAR"})
	set.MustDeclare(Flag{Long: "count", Short: 'n', Kind: KindInt, Usage: "how many", Default: "3"})
	set.MustDeclare(Flag{Long: "ratio", Kind: KindFloat, Usage: "a ratio"})
	set.MustDeclare(Flag{Long: "pattern", Short: 'p', Kind: KindList, Usage: "a repeatable pattern"})
	return set
}

func parseError(t *testing.T, err error) *ParseError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected a failure, got nil")
	}
	var parsed *ParseError
	if !errors.As(err, &parsed) {
		t.Fatalf("error %v is not a *ParseError", err)
	}
	return parsed
}

func TestNameAndSummary(t *testing.T) {
	set := newSet(t)
	if set.Name() != "demo" || set.Summary() != "a set for the tests" {
		t.Fatalf("Name and Summary = %q and %q", set.Name(), set.Summary())
	}
}

func TestDeclareRejectsProgrammingMistakes(t *testing.T) {
	set := New("demo", "")
	if err := set.Declare(Flag{Kind: KindBool}); parseError(t, err).Kind != ErrDeclaration {
		t.Fatalf("a flag with no name must be a declaration failure")
	}
	if err := set.Declare(Flag{Long: "weird", Kind: Kind("colour")}); parseError(t, err).Kind != ErrDeclaration {
		t.Fatalf("an unsupported kind must be a declaration failure")
	}
	set.MustDeclare(Flag{Long: "one", Short: 'o', Kind: KindBool})
	if err := set.Declare(Flag{Long: "one", Kind: KindBool}); parseError(t, err).Kind != ErrDeclaration {
		t.Fatalf("a repeated long name must be a declaration failure")
	}
	if err := set.Declare(Flag{Long: "other", Short: 'o', Kind: KindBool}); parseError(t, err).Kind != ErrDeclaration {
		t.Fatalf("a repeated short letter must be a declaration failure")
	}
}

func TestMustDeclarePanicsOnAMistake(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("MustDeclare must panic on a bad declaration")
		}
	}()
	set := New("demo", "")
	set.MustDeclare(Flag{Kind: KindBool})
}

func TestParseLongFlagWithASeparateValue(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"--delimiter", ",", "notes.tsv"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("delimiter"); got != "," {
		t.Fatalf("delimiter = %q, want a comma", got)
	}
	if got := set.Args(); !reflect.DeepEqual(got, []string{"notes.tsv"}) {
		t.Fatalf("Args = %v", got)
	}
}

func TestParseLongFlagWithAnInlineValue(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"--delimiter=;", "--count=7"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("delimiter"); got != ";" {
		t.Fatalf("delimiter = %q, want a semicolon", got)
	}
	if got := set.Int("count"); got != 7 {
		t.Fatalf("count = %d, want 7", got)
	}
}

func TestParseBooleanFlags(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"--header"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !set.Bool("header") {
		t.Fatalf("--header did not set the flag")
	}
	inline := newSet(t)
	if err := inline.Parse([]string{"--header=no"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if inline.Bool("header") {
		t.Fatalf("--header=no must turn the flag off")
	}
	unset := newSet(t)
	if err := unset.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if unset.Bool("header") {
		t.Fatalf("an unset boolean must be false")
	}
}

func TestParseShortCluster(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"-Hd", ",", "notes.tsv"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !set.Bool("header") {
		t.Fatalf("the clustered boolean was not set")
	}
	if got := set.String("delimiter"); got != "," {
		t.Fatalf("delimiter = %q, want a comma", got)
	}
	if got := set.Args(); !reflect.DeepEqual(got, []string{"notes.tsv"}) {
		t.Fatalf("Args = %v", got)
	}
}

func TestParseShortValueGluedToTheLetter(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"-d,", "-n5"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("delimiter"); got != "," {
		t.Fatalf("delimiter = %q, want a comma", got)
	}
	if got := set.Int("count"); got != 5 {
		t.Fatalf("count = %d, want 5", got)
	}
	equals := newSet(t)
	if err := equals.Parse([]string{"-d=;"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := equals.String("delimiter"); got != ";" {
		t.Fatalf("delimiter = %q, want a semicolon", got)
	}
}

func TestParseTerminatorEndsFlagParsing(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"--header", "--", "--delimiter", "-x", "file.tsv"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !set.Terminated() {
		t.Fatalf("Terminated = false, want true")
	}
	if !set.Bool("header") {
		t.Fatalf("the flag before the terminator was not set")
	}
	want := []string{"--delimiter", "-x", "file.tsv"}
	if got := set.Args(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Args = %v, want %v", got, want)
	}
	if got := set.String("delimiter"); got != "\t" {
		t.Fatalf("delimiter = %q, want the default after the terminator", got)
	}
}

func TestParseTreatsABareDashAsPositional(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"-"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.Args(); !reflect.DeepEqual(got, []string{"-"}) {
		t.Fatalf("Args = %v, want a bare dash", got)
	}
	if set.Terminated() {
		t.Fatalf("a bare dash is not the terminator")
	}
}

func TestParseRejectsAnUnknownShortFlag(t *testing.T) {
	set := newSet(t)
	failure := parseError(t, set.Parse([]string{"-z"}))
	if failure.Kind != ErrUnknownFlag {
		t.Fatalf("kind = %q, want %q", failure.Kind, ErrUnknownFlag)
	}
	if failure.Flag != "-z" {
		t.Fatalf("flag = %q, want -z", failure.Flag)
	}
	clustered := newSet(t)
	if got := parseError(t, clustered.Parse([]string{"-Hz"})).Kind; got != ErrUnknownFlag {
		t.Fatalf("kind = %q, want %q", got, ErrUnknownFlag)
	}
}

func TestParseRejectsAMissingValue(t *testing.T) {
	set := newSet(t)
	failure := parseError(t, set.Parse([]string{"--delimiter"}))
	if failure.Kind != ErrMissingValue {
		t.Fatalf("kind = %q, want %q", failure.Kind, ErrMissingValue)
	}
	short := newSet(t)
	if got := parseError(t, short.Parse([]string{"-d"})).Kind; got != ErrMissingValue {
		t.Fatalf("kind = %q, want %q", got, ErrMissingValue)
	}
}

func TestParseRejectsABadValue(t *testing.T) {
	cases := [][]string{
		{"--count", "many"},
		{"--ratio", "half"},
		{"--header=maybe"},
	}
	for _, args := range cases {
		set := newSet(t)
		failure := parseError(t, set.Parse(args))
		if failure.Kind != ErrBadValue {
			t.Fatalf("Parse(%v) kind = %q, want %q", args, failure.Kind, ErrBadValue)
		}
		if failure.Value == "" {
			t.Fatalf("Parse(%v) lost the offending value", args)
		}
	}
}

func TestParseRejectsARepeatedFlag(t *testing.T) {
	set := newSet(t)
	failure := parseError(t, set.Parse([]string{"--count", "1", "--count", "2"}))
	if failure.Kind != ErrRepeated {
		t.Fatalf("kind = %q, want %q", failure.Kind, ErrRepeated)
	}
}

func TestParseCollectsARepeatableList(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"-p", "a*", "--pattern", "b?", "--pattern=c"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.List("pattern"); !reflect.DeepEqual(got, []string{"a*", "b?", "c"}) {
		t.Fatalf("List = %v", got)
	}
}

func TestParseResetsBetweenCalls(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"--header", "first.tsv"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := set.Parse([]string{"second.tsv"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if set.Bool("header") {
		t.Fatalf("the second parse kept the flag from the first")
	}
	if got := set.Args(); !reflect.DeepEqual(got, []string{"second.tsv"}) {
		t.Fatalf("Args = %v", got)
	}
}

func TestEnvironmentFallback(t *testing.T) {
	set := newSet(t)
	set.SetEnvLookup(func(name string) (string, bool) {
		if name == "DEMO_DELIMITER" {
			return ";", true
		}
		return "", false
	})
	set.MustDeclare(Flag{Long: "region", Kind: KindString, Env: "DEMO_DELIMITER"})
	if err := set.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("region"); got != ";" {
		t.Fatalf("region = %q, want the environment value", got)
	}
	flag, ok := set.Lookup("region")
	if !ok {
		t.Fatalf("Lookup(region) failed")
	}
	if got := flag.Source(); got != "environment" {
		t.Fatalf("Source = %q, want environment", got)
	}
}

func TestAFlagBeatsTheEnvironment(t *testing.T) {
	set := New("demo", "")
	set.SetEnvLookup(func(string) (string, bool) { return "from-env", true })
	set.MustDeclare(Flag{Long: "region", Kind: KindString, Env: "DEMO_REGION", Default: "from-default"})
	if err := set.Parse([]string{"--region", "from-flag"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("region"); got != "from-flag" {
		t.Fatalf("region = %q, want the flag value", got)
	}
	flag, _ := set.Lookup("region")
	if got := flag.Source(); got != "flag" {
		t.Fatalf("Source = %q, want flag", got)
	}
}

func TestTheDefaultIsTheLastResort(t *testing.T) {
	set := New("demo", "")
	set.SetEnvLookup(func(string) (string, bool) { return "", false })
	set.MustDeclare(Flag{Long: "region", Kind: KindString, Env: "DEMO_REGION", Default: "from-default"})
	set.MustDeclare(Flag{Long: "tags", Kind: KindList, Default: "a,b"})
	if err := set.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("region"); got != "from-default" {
		t.Fatalf("region = %q, want the default", got)
	}
	flag, _ := set.Lookup("region")
	if got := flag.Source(); got != "default" {
		t.Fatalf("Source = %q, want default", got)
	}
	if flag.Set() {
		t.Fatalf("a flag that fell back to its default is not set")
	}
	if got := set.List("tags"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("List = %v, want the default split on commas", got)
	}
}

func TestRequiredFlags(t *testing.T) {
	set := New("demo", "")
	set.SetEnvLookup(func(string) (string, bool) { return "", false })
	set.MustDeclare(Flag{Long: "fields", Short: 'f', Kind: KindString, Required: true})
	failure := parseError(t, set.Parse(nil))
	if failure.Kind != ErrRequired {
		t.Fatalf("kind = %q, want %q", failure.Kind, ErrRequired)
	}
	if err := set.Parse([]string{"-f", "1,3"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	withDefault := New("demo", "")
	withDefault.SetEnvLookup(func(string) (string, bool) { return "", false })
	withDefault.MustDeclare(Flag{Long: "fields", Kind: KindString, Required: true, Default: "1"})
	if err := withDefault.Parse(nil); err != nil {
		t.Fatalf("a required flag with a default needs no value: %v", err)
	}
}

func TestAccessorsOfUndeclaredFlagsAreZero(t *testing.T) {
	set := newSet(t)
	if err := set.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("nothing"); got != "" {
		t.Fatalf("String = %q, want the empty string", got)
	}
	if got := set.Int("nothing"); got != 0 {
		t.Fatalf("Int = %d, want 0", got)
	}
	if got := set.Float("nothing"); got != 0 {
		t.Fatalf("Float = %v, want 0", got)
	}
	if set.Bool("nothing") {
		t.Fatalf("Bool = true, want false")
	}
	if got := set.List("nothing"); len(got) != 0 {
		t.Fatalf("List = %v, want nothing", got)
	}
	if _, ok := set.Lookup("nothing"); ok {
		t.Fatalf("Lookup found an undeclared flag")
	}
}

func TestFloatAndIntAccessors(t *testing.T) {
	set := newSet(t)
	if err := set.Parse([]string{"--ratio", "0.25"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.Float("ratio"); got != 0.25 {
		t.Fatalf("Float = %v, want 0.25", got)
	}
	if got := set.Int("count"); got != 3 {
		t.Fatalf("Int = %d, want the declared default of 3", got)
	}
}

func TestFlagsAreListedInUsageOrder(t *testing.T) {
	set := newSet(t)
	names := []string{}
	for _, flag := range set.Flags() {
		names = append(names, flag.Long)
	}
	want := []string{"count", "delimiter", "header", "pattern", "ratio"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("Flags = %v, want %v", names, want)
	}
}

func TestUsageDescribesEveryFlag(t *testing.T) {
	set := newSet(t)
	set.MustDeclare(Flag{Long: "region", Kind: KindString, Required: true,
		Env: "DEMO_REGION", Usage: "which region"})
	usage := set.Usage()
	for _, fragment := range []string{
		"demo - a set for the tests",
		"-H, --header",
		"-d, --delimiter CHAR",
		"    --ratio FLOAT",
		"which region (required, env DEMO_REGION)",
		"default 3",
	} {
		if !strings.Contains(usage, fragment) {
			t.Fatalf("Usage is missing %q:\n%s", fragment, usage)
		}
	}
}

func TestExplainNamesTheSourceOfEveryValue(t *testing.T) {
	set := newSet(t)
	set.SetEnvLookup(func(name string) (string, bool) {
		if name == "DEMO_RATIO" {
			return "0.5", true
		}
		return "", false
	})
	set.MustDeclare(Flag{Long: "region", Kind: KindString, Env: "DEMO_RATIO"})
	if err := set.Parse([]string{"--header", "-p", "a*", "-p", "b*"}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	explained := set.Explain()
	for _, fragment := range []string{
		"--header=true (flag)",
		"--delimiter=\t (default)",
		"--pattern=a*,b* (flag)",
		"--region=0.5 (environment)",
	} {
		if !strings.Contains(explained, fragment) {
			t.Fatalf("Explain is missing %q:\n%s", fragment, explained)
		}
	}
}

func TestParseErrorMessages(t *testing.T) {
	cases := []struct {
		failure *ParseError
		want    string
	}{
		{&ParseError{Kind: ErrDeclaration, Message: "broken"}, "declaration: broken"},
		{&ParseError{Kind: ErrRequired, Flag: "--fields", Message: "is required"}, "--fields: is required"},
		{&ParseError{Kind: ErrBadValue, Flag: "--count", Value: "x", Message: "expected an integer"},
			"--count: expected an integer: x"},
	}
	for _, item := range cases {
		if got := item.failure.Error(); got != item.want {
			t.Fatalf("Error = %q, want %q", got, item.want)
		}
	}
}

func TestFlagNameAndTakesValue(t *testing.T) {
	long := Flag{Long: "header", Short: 'H', Kind: KindBool}
	if got := long.Name(); got != "--header" {
		t.Fatalf("Name = %q, want --header", got)
	}
	if long.TakesValue() {
		t.Fatalf("a boolean flag takes no value")
	}
	short := Flag{Short: 'x', Kind: KindString}
	if got := short.Name(); got != "-x" {
		t.Fatalf("Name = %q, want -x", got)
	}
	if !short.TakesValue() {
		t.Fatalf("a string flag takes a value")
	}
}

func TestSetEnvLookupAcceptsNil(t *testing.T) {
	set := New("demo", "")
	set.SetEnvLookup(nil)
	set.MustDeclare(Flag{Long: "region", Kind: KindString, Env: "DEMO_REGION"})
	if err := set.Parse(nil); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := set.String("region"); got != "" {
		t.Fatalf("region = %q, want the empty string", got)
	}
}
