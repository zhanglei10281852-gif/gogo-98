package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args []string, stdin string) (int, string, string) {
	var stdout, stderr strings.Builder
	code := Run(args, strings.NewReader(stdin), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunWithoutArgumentsPrintsUsage(t *testing.T) {
	code, stdout, stderr := run(nil, "")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want nothing", stdout)
	}
	if !strings.Contains(stderr, "usage: cutlass <command>") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestRunHelp(t *testing.T) {
	for _, argument := range []string{"help", "--help", "-h"} {
		code, stdout, _ := run([]string{argument}, "")
		if code != ExitOK {
			t.Fatalf("%s: code = %d, want %d", argument, code, ExitOK)
		}
		for _, fragment := range []string{
			"usage: cutlass <command>",
			"study tool only",
			"exit codes: 0 produced output, 1 could not run, 2 ran and selected nothing",
			"pipeline stages: cut, drop, head, reverse, sort, tail, uniq",
			"cut",
			"stats",
		} {
			if !strings.Contains(stdout, fragment) {
				t.Fatalf("%s: output is missing %q:\n%s", argument, fragment, stdout)
			}
		}
	}
}

func TestRunVersion(t *testing.T) {
	for _, argument := range []string{"version", "--version", "-v"} {
		code, stdout, _ := run([]string{argument}, "")
		if code != ExitOK {
			t.Fatalf("%s: code = %d, want %d", argument, code, ExitOK)
		}
		if !strings.Contains(stdout, Version) {
			t.Fatalf("%s: output = %q, want the version", argument, stdout)
		}
	}
}

func TestSubcommandHelpFlag(t *testing.T) {
	code, stdout, _ := run([]string{"cut", "--help"}, "")
	if code != ExitOK {
		t.Fatalf("code = %d, want %d", code, ExitOK)
	}
	for _, fragment := range []string{"cut - keep the fields a selection names", "-f, --fields SPEC", "required"} {
		if !strings.Contains(stdout, fragment) {
			t.Fatalf("output is missing %q:\n%s", fragment, stdout)
		}
	}
}

func TestCut(t *testing.T) {
	code, stdout, stderr := run([]string{"cut", "-f", "1,3"}, "alpha\tbeta\tgamma\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "alpha\tgamma\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestCutComplement(t *testing.T) {
	code, stdout, stderr := run([]string{"cut", "-f", "2", "--complement"}, "alpha\tbeta\tgamma\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "alpha\tgamma\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestCutNeedsItsSelection(t *testing.T) {
	code, _, stderr := run([]string{"cut"}, "a\tb\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "--fields") {
		t.Fatalf("stderr = %q, want the missing flag named", stderr)
	}
}

func TestCutOnAnEmptyInputSelectsNothing(t *testing.T) {
	code, stdout, _ := run([]string{"cut", "-f", "1"}, "")
	if code != ExitEmpty {
		t.Fatalf("code = %d, want %d", code, ExitEmpty)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want nothing", stdout)
	}
}

func TestCutWithAnotherDelimiter(t *testing.T) {
	code, stdout, stderr := run([]string{"cut", "-d", ",", "-f", "2"}, "a,b,c\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "b\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestCutWithQuotingTurnedOff(t *testing.T) {
	code, stdout, stderr := run([]string{"cut", "-d", ",", "--quote", "none", "-f", "1"}, "\"a\",b\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "\"a\"\n" {
		t.Fatalf("stdout = %q, want the quotes kept", stdout)
	}
}

func TestCutTrimsWhenAsked(t *testing.T) {
	code, stdout, stderr := run([]string{"cut", "-d", ",", "--trim", "-f", "1"}, "  a  ,b\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "a\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestRejectsABadDelimiter(t *testing.T) {
	code, _, stderr := run([]string{"cut", "-d", "ab", "-f", "1"}, "a\tb\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "one character") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestRejectsABadSelection(t *testing.T) {
	code, _, stderr := run([]string{"cut", "-f", "0"}, "a\tb\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if stderr == "" {
		t.Fatalf("stderr = %q, want an explanation", stderr)
	}
}

func TestReadsANamedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.tsv")
	if err := os.WriteFile(path, []byte("alpha\tbeta\tgamma\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	code, stdout, stderr := run([]string{"cut", "-f", "3", path}, "")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "gamma\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestReportsAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.tsv")
	code, _, stderr := run([]string{"cut", "-f", "1", path}, "")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "open") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestRejectsMoreThanOneFile(t *testing.T) {
	code, _, stderr := run([]string{"cut", "-f", "1", "a.tsv", "b.tsv"}, "")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "at most one input file") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestSort(t *testing.T) {
	code, stdout, stderr := run([]string{"sort", "-H", "-k", "2n"}, "id\tvalue\na\t10\nb\t2\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "id\tvalue\nb\t2\na\t10\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestSortCheck(t *testing.T) {
	code, stdout, stderr := run([]string{"sort", "-k", "1n", "--check"}, "1\n2\n10\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "ordered by column 1 (numeric)") {
		t.Fatalf("stdout = %q", stdout)
	}
	code, stdout, stderr = run([]string{"sort", "-k", "1n", "--check"}, "10\n2\n")
	if code != ExitEmpty {
		t.Fatalf("code = %d, want %d, stderr = %q", code, ExitEmpty, stderr)
	}
	if !strings.Contains(stdout, "not ordered by") {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestSortRejectsABadKey(t *testing.T) {
	code, _, stderr := run([]string{"sort", "-k", "2z"}, "a\tb\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "unknown modifier") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestUniq(t *testing.T) {
	code, stdout, stderr := run([]string{"uniq"}, "a\tb\na\tb\nc\td\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "a\tb\nc\td\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestUniqCountsWithAHeader(t *testing.T) {
	code, stdout, stderr := run([]string{"uniq", "-H", "-c"}, "id\tregion\n1\teast\n1\teast\n2\twest\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	want := "count\tid\tregion\n2\t1\teast\n1\t2\twest\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestUniqOnSelectedFields(t *testing.T) {
	code, stdout, stderr := run([]string{"uniq", "-f", "1"}, "a\t1\na\t2\nb\t3\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "a\t1\nb\t3\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestMatch(t *testing.T) {
	code, stdout, stderr := run([]string{"match", "-H", "-p", "e*"}, "id\tregion\neast\t1\nwest\t2\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "id\tregion\neast\t1\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestMatchOnAnotherColumnAndInverted(t *testing.T) {
	code, stdout, stderr := run([]string{"match", "-n", "2", "-p", "2", "-x"}, "east\t1\nwest\t2\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "east\t1\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestMatchWithNoMatchesSelectsNothing(t *testing.T) {
	code, _, stderr := run([]string{"match", "-p", "q*"}, "east\t1\nwest\t2\n")
	if code != ExitEmpty {
		t.Fatalf("code = %d, want %d, stderr = %q", code, ExitEmpty, stderr)
	}
}

func TestMatchRejectsAColumnBelowOne(t *testing.T) {
	code, _, stderr := run([]string{"match", "-p", "a", "-n", "0"}, "a\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "1 or more") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestMatchRejectsABadPattern(t *testing.T) {
	code, _, stderr := run([]string{"match", "-p", "[bad"}, "a\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "class") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestPipe(t *testing.T) {
	code, stdout, stderr := run([]string{"pipe", "-s", "sort 2n | head 1"}, "x\t3\ny\t1\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "y\t1\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestPipeExplain(t *testing.T) {
	code, stdout, stderr := run([]string{"pipe", "-s", "sort 2n | head 1", "-e"}, "x\t3\ny\t1\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	for _, fragment := range []string{
		"pipeline: sort 2n | head 1",
		"widest column named: 2",
		"2 stage(s) took 2 record(s) to 1",
		"stage",
		"records in",
		"ordered by column 2 (numeric)",
		"kept the first 1 record(s)",
	} {
		if !strings.Contains(stdout, fragment) {
			t.Fatalf("output is missing %q:\n%s", fragment, stdout)
		}
	}
}

func TestPipeRejectsABadStage(t *testing.T) {
	code, _, stderr := run([]string{"pipe", "-s", "nope 1"}, "a\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "unknown stage") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestWrap(t *testing.T) {
	code, stdout, stderr := run([]string{"wrap", "-w", "20"},
		"the quick brown fox jumps over the lazy dog\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	want := "the quick brown fox\njumps over the lazy\ndog\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestWrapBullets(t *testing.T) {
	code, stdout, stderr := run([]string{"wrap", "-w", "40", "-b"}, "first item\n\nsecond item\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "- first item\n- second item\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestWrapIndents(t *testing.T) {
	code, stdout, stderr := run([]string{"wrap", "-w", "14", "-i", "4"}, "alpha beta gamma\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if stdout != "alpha beta\n    gamma\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestWrapOnEmptyInput(t *testing.T) {
	code, stdout, _ := run([]string{"wrap"}, "\n\n")
	if code != ExitEmpty {
		t.Fatalf("code = %d, want %d", code, ExitEmpty)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want nothing", stdout)
	}
	code, _, _ = run([]string{"wrap", "-b"}, "")
	if code != ExitEmpty {
		t.Fatalf("code = %d, want %d", code, ExitEmpty)
	}
}

func TestWrapRejectsAWidthBelowOne(t *testing.T) {
	code, _, stderr := run([]string{"wrap", "-w", "0"}, "text\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "must be positive") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestExplain(t *testing.T) {
	code, stdout, stderr := run([]string{"explain", "-f", "2-,-1", "-w", "4",
		"-k", "3n,1", "--", "--not-a-flag"}, "")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	for _, fragment := range []string{
		"--fields=2-,-1 (flag)",
		"--width=4 (flag)",
		"positional: --not-a-flag",
		"terminated: true",
		"selection: 2-,-1 over 4 column(s) selects 2,3,4",
		"sort: column 3 (numeric) then column 1 (lexical)",
	} {
		if !strings.Contains(stdout, fragment) {
			t.Fatalf("output is missing %q:\n%s", fragment, stdout)
		}
	}
}

func TestExplainWithoutExpressions(t *testing.T) {
	code, stdout, stderr := run([]string{"explain"}, "")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "selection:") || strings.Contains(stdout, "sort:") {
		t.Fatalf("output describes expressions that were not given:\n%s", stdout)
	}
	if !strings.Contains(stdout, "terminated: false") {
		t.Fatalf("output = %q", stdout)
	}
}

func TestStats(t *testing.T) {
	code, stdout, stderr := run([]string{"stats", "-n", "1"}, "east\nwest\neast\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	for _, fragment := range []string{"measure", "records", "widest record", "ragged", "distinct values", "east", "west"} {
		if !strings.Contains(stdout, fragment) {
			t.Fatalf("output is missing %q:\n%s", fragment, stdout)
		}
	}
}

func TestStatsNamesTheColumnFromTheHeader(t *testing.T) {
	code, stdout, stderr := run([]string{"stats", "-H", "-n", "2"}, "id\tregion\n1\teast\n2\twest\n")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "region") {
		t.Fatalf("output does not name the column:\n%s", stdout)
	}
}

func TestStatsRejectsAColumnBelowOne(t *testing.T) {
	code, _, stderr := run([]string{"stats", "-n", "0"}, "a\n")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "1 or more") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestStatsOnAnEmptyInput(t *testing.T) {
	code, stdout, _ := run([]string{"stats"}, "")
	if code != ExitEmpty {
		t.Fatalf("code = %d, want %d", code, ExitEmpty)
	}
	if !strings.Contains(stdout, "records") {
		t.Fatalf("output = %q", stdout)
	}
}
