// Package cli is the Cutlass command surface.
//
// Exit codes are part of the contract: 0 means the command ran and produced its
// answer, 1 means the command could not run, and 2 means it ran and selected
// nothing. The third one exists because a filter that finds no match is not an
// error, but a script that cannot tell "no matches" from "matched everything" is a
// script waiting to go wrong.
package cli

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"Cutlass/internal/flagset"
	"Cutlass/internal/globmatch"
	"Cutlass/internal/pipeline"
	"Cutlass/internal/record"
	"Cutlass/internal/selector"
	"Cutlass/internal/sortkey"
	"Cutlass/internal/textwrap"
)

// Version identifies the build.
const Version = "cutlass 1.0.0"

// Exit codes.
const (
	ExitOK    = 0
	ExitError = 1
	ExitEmpty = 2
)

// Command is one subcommand.
type Command struct {
	Name    string
	Summary string
	Build   func() *flagset.Set
	Run     func(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error)
}

// Run dispatches one invocation.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return ExitError
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, Version)
		fmt.Fprintln(stdout, "study tool only: a teaching implementation of command line plumbing")
		return ExitOK
	case "help", "--help", "-h":
		usage(stdout)
		return ExitOK
	}
	command, known := commands()[args[0]]
	if !known {
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		usage(stderr)
		return ExitError
	}
	set := command.Build()
	set.MustDeclare(flagset.Flag{Long: "help", Short: 'h', Kind: flagset.KindBool,
		Usage: "print the usage of this command"})
	if wantsHelp(args[1:]) {
		fmt.Fprint(stdout, set.Usage())
		return ExitOK
	}
	if err := set.Parse(args[1:]); err != nil {
		fmt.Fprintln(stderr, err)
		return ExitError
	}
	if set.Bool("help") {
		fmt.Fprint(stdout, set.Usage())
		return ExitOK
	}
	code, err := command.Run(set, stdin, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return ExitError
	}
	return code
}

// wantsHelp reports whether the arguments ask for the usage screen. It is answered
// before the flags are parsed, because a required flag must not stand between a
// user and the help that would have explained it. A bare "--" ends the search, so a
// file actually named -h is still readable.
func wantsHelp(args []string) bool {
	for _, argument := range args {
		switch argument {
		case "--":
			return false
		case "-h", "--help":
			return true
		}
	}
	return false
}

// commands returns the subcommand table.
func commands() map[string]Command {
	out := map[string]Command{}
	for _, command := range []Command{
		{Name: "cut", Summary: "keep the fields a selection names", Build: buildCut, Run: runCut},
		{Name: "sort", Summary: "order records by one or more keys", Build: buildSort, Run: runSort},
		{Name: "uniq", Summary: "drop repeated records", Build: buildUniq, Run: runUniq},
		{Name: "match", Summary: "keep the records whose field matches a pattern", Build: buildMatch, Run: runMatch},
		{Name: "pipe", Summary: "apply a chain of stages", Build: buildPipe, Run: runPipe},
		{Name: "wrap", Summary: "wrap text to a width", Build: buildWrap, Run: runWrap},
		{Name: "explain", Summary: "show how each flag got its value", Build: buildExplain, Run: runExplain},
		{Name: "stats", Summary: "describe the shape of the input", Build: buildStats, Run: runStats},
	} {
		out[command.Name] = command
	}
	return out
}

// commonInput declares the flags every record reading command shares.
func commonInput(set *flagset.Set) {
	set.MustDeclare(flagset.Flag{Long: "delimiter", Short: 'd', Kind: flagset.KindString,
		Usage: "field delimiter", Default: "\t", Placeholder: "CHAR", Env: "CUTLASS_DELIMITER"})
	set.MustDeclare(flagset.Flag{Long: "quote", Short: 'q', Kind: flagset.KindString,
		Usage: "quote character, or none to disable quoting", Default: "\"", Placeholder: "CHAR"})
	set.MustDeclare(flagset.Flag{Long: "trim", Kind: flagset.KindBool,
		Usage: "trim spaces around every field"})
	set.MustDeclare(flagset.Flag{Long: "header", Short: 'H', Kind: flagset.KindBool,
		Usage: "treat the first record as column names"})
}

// dialect builds a dialect from the parsed flags.
func dialect(set *flagset.Set) (record.Dialect, error) {
	out := record.DefaultDialect()
	out.Trim = set.Bool("trim")
	out.Header = set.Bool("header")
	delimiter := set.String("delimiter")
	switch delimiter {
	case "\\t", "tab", "":
		out.Delimiter = '\t'
	default:
		runes := []rune(delimiter)
		if len(runes) != 1 {
			return record.Dialect{}, fmt.Errorf("the delimiter must be one character, got %q", delimiter)
		}
		out.Delimiter = runes[0]
	}
	quote := set.String("quote")
	switch quote {
	case "none", "off":
		out.Quote = 0
	case "":
		out.Quote = '"'
	default:
		runes := []rune(quote)
		if len(runes) != 1 {
			return record.Dialect{}, fmt.Errorf("the quote must be one character, got %q", quote)
		}
		out.Quote = runes[0]
	}
	if err := out.Validate(); err != nil {
		return record.Dialect{}, err
	}
	return out, nil
}

// input reads the table a command works on, from the named file or standard input.
func input(set *flagset.Set, stdin io.Reader) (record.Table, error) {
	parsed, err := dialect(set)
	if err != nil {
		return record.Table{}, err
	}
	args := set.Args()
	if len(args) == 0 || args[0] == "-" {
		return record.Read(stdin, parsed)
	}
	if len(args) > 1 {
		return record.Table{}, fmt.Errorf("expected at most one input file, got %d", len(args))
	}
	file, err := os.Open(args[0])
	if err != nil {
		// The error from os.Open already names the file and the operation, so it is
		// returned as it is rather than wrapped into a second copy of both.
		return record.Table{}, err
	}
	defer file.Close()
	return record.Read(file, parsed)
}

// verdict maps an output table onto an exit code.
func verdict(table record.Table) int {
	if len(table.Records) == 0 {
		return ExitEmpty
	}
	return ExitOK
}

func buildCut() *flagset.Set {
	set := flagset.New("cut", "keep the fields a selection names")
	commonInput(set)
	set.MustDeclare(flagset.Flag{Long: "fields", Short: 'f', Kind: flagset.KindString,
		Usage: "field selection, for example 1,3-5,-1", Required: true, Placeholder: "SPEC"})
	set.MustDeclare(flagset.Flag{Long: "complement", Short: 'c', Kind: flagset.KindBool,
		Usage: "keep the fields the selection does not name"})
	return set
}

func runCut(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error) {
	table, err := input(set, stdin)
	if err != nil {
		return ExitError, err
	}
	selection, err := selector.Parse(set.String("fields"))
	if err != nil {
		return ExitError, err
	}
	out := table
	out.Records = make([]record.Record, 0, len(table.Records))
	for _, item := range table.Records {
		trimmed := item
		if set.Bool("complement") {
			trimmed.Fields = keep(item.Fields, selection.Complement(item.Width()))
		} else {
			trimmed.Fields = selection.Apply(item.Fields)
		}
		out.Records = append(out.Records, trimmed)
	}
	if len(table.Header) > 0 {
		if set.Bool("complement") {
			out.Header = keep(table.Header, selection.Complement(len(table.Header)))
		} else {
			out.Header = selection.Apply(table.Header)
		}
	}
	if err := out.Write(stdout); err != nil {
		return ExitError, err
	}
	return verdict(out), nil
}

// keep returns the named columns of a record in index order.
func keep(fields []string, indices []int) []string {
	out := make([]string, 0, len(indices))
	for _, index := range indices {
		if index >= 0 && index < len(fields) {
			out = append(out, fields[index])
		}
	}
	return out
}

func buildSort() *flagset.Set {
	set := flagset.New("sort", "order records by one or more keys")
	commonInput(set)
	set.MustDeclare(flagset.Flag{Long: "key", Short: 'k', Kind: flagset.KindString,
		Usage: "sort specification, for example 2n,1r", Default: "1", Placeholder: "SPEC"})
	set.MustDeclare(flagset.Flag{Long: "check", Kind: flagset.KindBool,
		Usage: "report whether the input is already ordered and change nothing"})
	return set
}

func runSort(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error) {
	table, err := input(set, stdin)
	if err != nil {
		return ExitError, err
	}
	spec, err := sortkey.Parse(set.String("key"))
	if err != nil {
		return ExitError, err
	}
	rows := make([][]string, 0, len(table.Records))
	for _, item := range table.Records {
		rows = append(rows, item.Fields)
	}
	if set.Bool("check") {
		if spec.IsSorted(rows) {
			fmt.Fprintf(stdout, "ordered by %s\n", spec.Describe())
			return ExitOK, nil
		}
		fmt.Fprintf(stdout, "not ordered by %s\n", spec.Describe())
		return ExitEmpty, nil
	}
	line, err := pipeline.Parse("sort " + set.String("key"))
	if err != nil {
		return ExitError, err
	}
	result, err := line.Apply(table)
	if err != nil {
		return ExitError, err
	}
	if err := result.Table.Write(stdout); err != nil {
		return ExitError, err
	}
	return verdict(result.Table), nil
}

func buildUniq() *flagset.Set {
	set := flagset.New("uniq", "drop repeated records")
	commonInput(set)
	set.MustDeclare(flagset.Flag{Long: "fields", Short: 'f', Kind: flagset.KindString,
		Usage: "compare only the fields this selection names", Placeholder: "SPEC"})
	set.MustDeclare(flagset.Flag{Long: "count", Short: 'c', Kind: flagset.KindBool,
		Usage: "prefix each record with how often it appeared"})
	return set
}

func runUniq(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error) {
	table, err := input(set, stdin)
	if err != nil {
		return ExitError, err
	}
	expression := "uniq"
	if set.String("fields") != "" {
		expression += " " + set.String("fields")
	}
	line, err := pipeline.Parse(expression)
	if err != nil {
		return ExitError, err
	}
	result, err := line.Apply(table)
	if err != nil {
		return ExitError, err
	}
	if !set.Bool("count") {
		if err := result.Table.Write(stdout); err != nil {
			return ExitError, err
		}
		return verdict(result.Table), nil
	}
	counts := map[string]int{}
	for _, item := range table.Records {
		counts[strings.Join(item.Fields, "\x00")]++
	}
	out := result.Table
	out.Records = make([]record.Record, 0, len(result.Table.Records))
	for _, item := range result.Table.Records {
		copied := item
		copied.Fields = append([]string{fmt.Sprintf("%d", counts[strings.Join(item.Fields, "\x00")])},
			item.Fields...)
		out.Records = append(out.Records, copied)
	}
	if len(out.Header) > 0 {
		out.Header = append([]string{"count"}, out.Header...)
	}
	if err := out.Write(stdout); err != nil {
		return ExitError, err
	}
	return verdict(out), nil
}

func buildMatch() *flagset.Set {
	set := flagset.New("match", "keep the records whose field matches a pattern")
	commonInput(set)
	set.MustDeclare(flagset.Flag{Long: "pattern", Short: 'p', Kind: flagset.KindList,
		Usage: "glob pattern, repeatable", Required: true, Placeholder: "GLOB"})
	set.MustDeclare(flagset.Flag{Long: "field", Short: 'n', Kind: flagset.KindInt,
		Usage: "one based column to match against", Default: "1", Placeholder: "N"})
	set.MustDeclare(flagset.Flag{Long: "invert", Short: 'x', Kind: flagset.KindBool,
		Usage: "keep the records that do not match"})
	return set
}

func runMatch(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error) {
	table, err := input(set, stdin)
	if err != nil {
		return ExitError, err
	}
	patterns, err := globmatch.CompileAll(set.List("pattern"))
	if err != nil {
		return ExitError, err
	}
	column := set.Int("field") - 1
	if column < 0 {
		return ExitError, fmt.Errorf("the field must be 1 or more, got %d", set.Int("field"))
	}
	out := table
	out.Records = make([]record.Record, 0, len(table.Records))
	for _, item := range table.Records {
		matched := globmatch.MatchAny(patterns, item.Field(column))
		if matched == set.Bool("invert") {
			continue
		}
		out.Records = append(out.Records, item)
	}
	if err := out.Write(stdout); err != nil {
		return ExitError, err
	}
	return verdict(out), nil
}

func buildPipe() *flagset.Set {
	set := flagset.New("pipe", "apply a chain of stages")
	commonInput(set)
	set.MustDeclare(flagset.Flag{Long: "stages", Short: 's', Kind: flagset.KindString,
		Usage: "pipeline, for example \"cut 1,3 | sort 2n | head 5\"", Required: true, Placeholder: "CHAIN"})
	set.MustDeclare(flagset.Flag{Long: "explain", Short: 'e', Kind: flagset.KindBool,
		Usage: "describe what each stage did instead of printing records"})
	return set
}

func runPipe(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error) {
	table, err := input(set, stdin)
	if err != nil {
		return ExitError, err
	}
	line, err := pipeline.Parse(set.String("stages"))
	if err != nil {
		return ExitError, err
	}
	result, err := line.Apply(table)
	if err != nil {
		return ExitError, err
	}
	if !set.Bool("explain") {
		if err := result.Table.Write(stdout); err != nil {
			return ExitError, err
		}
		return verdict(result.Table), nil
	}
	layout := textwrap.Table{
		Header: []string{"stage", "records in", "records out", "width in", "width out", "explanation"},
		Alignments: []textwrap.Alignment{
			textwrap.AlignLeft, textwrap.AlignRight, textwrap.AlignRight,
			textwrap.AlignRight, textwrap.AlignRight, textwrap.AlignLeft,
		},
	}
	for _, step := range result.Steps {
		layout.Rows = append(layout.Rows, []string{
			step.Stage,
			fmt.Sprintf("%d", step.RecordsIn),
			fmt.Sprintf("%d", step.RecordsOut),
			fmt.Sprintf("%d", step.WidthIn),
			fmt.Sprintf("%d", step.WidthOut),
			step.Explanation,
		})
	}
	fmt.Fprintf(stdout, "pipeline: %s\n", line.Describe())
	fmt.Fprintf(stdout, "widest column named: %d\n", line.Widest())
	fmt.Fprintf(stdout, "%s\n", result.Explanation)
	fmt.Fprint(stdout, "\n"+layout.Render())
	return verdict(result.Table), nil
}

func buildWrap() *flagset.Set {
	set := flagset.New("wrap", "wrap text to a width")
	set.MustDeclare(flagset.Flag{Long: "width", Short: 'w', Kind: flagset.KindInt,
		Usage: "wrap column", Default: "80", Placeholder: "N", Env: "CUTLASS_WIDTH"})
	set.MustDeclare(flagset.Flag{Long: "indent", Short: 'i', Kind: flagset.KindInt,
		Usage: "indent every line after the first", Default: "0", Placeholder: "N"})
	set.MustDeclare(flagset.Flag{Long: "bullets", Short: 'b', Kind: flagset.KindBool,
		Usage: "render every input line as a bulleted item"})
	return set
}

func runWrap(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error) {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return ExitError, err
	}
	text := strings.TrimRight(string(data), "\n")
	width := set.Int("width")
	if width <= 0 {
		return ExitError, fmt.Errorf("the width must be positive, got %d", width)
	}
	if set.Bool("bullets") {
		items := []string{}
		for _, line := range strings.Split(text, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			items = append(items, line)
		}
		if len(items) == 0 {
			return ExitEmpty, nil
		}
		fmt.Fprint(stdout, textwrap.Bullets(items, width))
		return ExitOK, nil
	}
	if strings.TrimSpace(text) == "" {
		return ExitEmpty, nil
	}
	if indent := set.Int("indent"); indent > 0 {
		fmt.Fprintln(stdout, textwrap.WrapIndent(text, width, indent))
		return ExitOK, nil
	}
	for _, line := range textwrap.Wrap(text, width) {
		fmt.Fprintln(stdout, line)
	}
	return ExitOK, nil
}

func buildExplain() *flagset.Set {
	set := flagset.New("explain", "show how each flag got its value")
	commonInput(set)
	set.MustDeclare(flagset.Flag{Long: "fields", Short: 'f', Kind: flagset.KindString,
		Usage: "field selection to resolve", Placeholder: "SPEC"})
	set.MustDeclare(flagset.Flag{Long: "key", Short: 'k', Kind: flagset.KindString,
		Usage: "sort specification to describe", Placeholder: "SPEC"})
	set.MustDeclare(flagset.Flag{Long: "width", Short: 'w', Kind: flagset.KindInt,
		Usage: "record width to resolve the selection against", Default: "0", Placeholder: "N"})
	return set
}

func runExplain(set *flagset.Set, _ io.Reader, stdout io.Writer) (int, error) {
	fmt.Fprint(stdout, set.Explain())
	if positional := set.Args(); len(positional) > 0 {
		fmt.Fprintf(stdout, "positional: %s\n", strings.Join(positional, " "))
	}
	fmt.Fprintf(stdout, "terminated: %t\n", set.Terminated())
	if expression := set.String("fields"); expression != "" {
		selection, err := selector.Parse(expression)
		if err != nil {
			return ExitError, err
		}
		fmt.Fprintf(stdout, "selection: %s\n", selection.Describe(set.Int("width")))
	}
	if expression := set.String("key"); expression != "" {
		spec, err := sortkey.Parse(expression)
		if err != nil {
			return ExitError, err
		}
		fmt.Fprintf(stdout, "sort: %s\n", spec.Describe())
	}
	return ExitOK, nil
}

func buildStats() *flagset.Set {
	set := flagset.New("stats", "describe the shape of the input")
	commonInput(set)
	set.MustDeclare(flagset.Flag{Long: "column", Short: 'n', Kind: flagset.KindInt,
		Usage: "one based column to summarise", Default: "1", Placeholder: "N"})
	return set
}

func runStats(set *flagset.Set, stdin io.Reader, stdout io.Writer) (int, error) {
	table, err := input(set, stdin)
	if err != nil {
		return ExitError, err
	}
	column := set.Int("column") - 1
	if column < 0 {
		return ExitError, fmt.Errorf("the column must be 1 or more, got %d", set.Int("column"))
	}
	layout := textwrap.Table{
		Header:     []string{"measure", "value"},
		Alignments: []textwrap.Alignment{textwrap.AlignLeft, textwrap.AlignRight},
	}
	layout.Rows = append(layout.Rows,
		[]string{"records", fmt.Sprintf("%d", len(table.Records))},
		[]string{"widest record", fmt.Sprintf("%d", table.Width())},
		[]string{"ragged", fmt.Sprintf("%t", table.Ragged())},
		[]string{"header columns", fmt.Sprintf("%d", len(table.Header))},
		[]string{"column", table.ColumnName(column)},
		[]string{"distinct values", fmt.Sprintf("%d", len(table.Distinct(column)))},
	)
	fmt.Fprint(stdout, layout.Render())
	counts := table.Counts(column)
	if len(counts) > 0 {
		values := textwrap.Table{
			Header:     []string{"value", "count"},
			Alignments: []textwrap.Alignment{textwrap.AlignLeft, textwrap.AlignRight},
		}
		for _, key := range record.SortedKeys(counts) {
			values.Rows = append(values.Rows, []string{key, fmt.Sprintf("%d", counts[key])})
		}
		fmt.Fprint(stdout, "\n"+values.Render())
	}
	return verdict(table), nil
}

// usage prints the command surface.
func usage(writer io.Writer) {
	fmt.Fprintln(writer, Version)
	fmt.Fprintln(writer, "study tool only: a teaching implementation of command line plumbing")
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "usage: cutlass <command> [flags] [file]")
	fmt.Fprintln(writer, "")
	names := make([]string, 0, len(commands()))
	for name := range commands() {
		names = append(names, name)
	}
	sort.Strings(names)
	table := textwrap.Table{Gap: 2}
	for _, name := range names {
		table.Rows = append(table.Rows, []string{"  " + name, commands()[name].Summary})
	}
	fmt.Fprint(writer, table.Render())
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "exit codes: 0 produced output, 1 could not run, 2 ran and selected nothing")
	fmt.Fprintln(writer, "pipeline stages: "+strings.Join(pipeline.Names(), ", "))
}
