# Cutlass release report

This report records what was checked for this release. Every result below was
produced by running the command shown, on `linux/amd64` for the container checks and
on the development host for the Go toolchain checks.

## Size

Effective lines are counted after removing blank lines and lines that are only
comments.

| part                              | effective lines |
| --------------------------------- | --------------- |
| production Go (`cmd`, `internal`) | 2310            |
| tests (`*_test.go`)               | 2186            |

Per file:

| file                              | production | tests |
| --------------------------------- | ---------- | ----- |
| `cmd/cutlass/main.go`             | 8          | –     |
| `internal/cli/cli.go`             | 539        | 440   |
| `internal/flagset/flagset.go`     | 434        | 456   |
| `internal/globmatch/globmatch.go` | 248        | 201   |
| `internal/pipeline/pipeline.go`   | 277        | 280   |
| `internal/record/record.go`       | 233        | 303   |
| `internal/selector/selector.go`   | 178        | 196   |
| `internal/sortkey/sortkey.go`     | 227        | 196   |
| `internal/textwrap/textwrap.go`   | 166        | 114   |

## Toolchain checks

| check                    | result                                                     |
| ------------------------ | ---------------------------------------------------------- |
| `gofmt -l internal cmd`  | no output                                                  |
| `go vet ./...`           | no findings                                                |
| `go test ./... -count=1` | ok for all eight packages, `cmd/cutlass` has no test files |

149 test functions in total: 41 in `cli`, 28 in `flagset`, 21 in `record`, 14 in
`pipeline`, 12 in `sortkey`, 11 each in `selector`, `globmatch` and `textwrap`.

What the packages cover:

- `flagset`: short clusters ending in a value flag, glued and `=`-separated values,
  long flags with and without `=`, the `--` terminator, a bare `-` as a positional,
  unknown short flags, missing values, bad values per kind, a repeated scalar flag,
  a repeatable list flag, reset between two parses, flag over environment over
  default precedence with the reported source of each, required flags with and
  without a default, accessors for undeclared names, usage rendering, and the
  `Explain` provenance lines.
- `selector`: every term shape, the rejections, resolution against a width including
  out of range and end-relative indices, application to a record, the complement,
  the description, the widest fixed index, and selection order versus sorted order.
- `record`: dialect validation, plain and empty fields, escapes, quote stripping,
  doubled quotes, dangling escapes, unterminated quotes, trimming, quoting turned
  off, `Join` quoting only what needs it, reading with and without a header, blank
  line skipping, line numbering, carriage return handling, per line error reporting,
  record and table cloning, width, raggedness, column names, columns, distinct
  values, counts, and writing.
- `sortkey`: key parsing including colon separated modifiers, the rejections, all
  four comparison modes, case folding, thousands separators and stray labels in
  numeric mode, dotted version segments, multi-key tie breaking, missing columns,
  stability, `Sorted` leaving its input alone, `IsSorted`, and the description.
- `globmatch`: compile failures, literal matching, `*` stopping at `/`, `**`
  crossing it, `?`, character classes and ranges and negation, escapes, the literal
  prefix, filtering, `MatchAny`, `CompileAll`, and the compiled description.
- `textwrap`: rune counted widths including multibyte text, padding both ways,
  truncation with and without room for an ellipsis, wrapping that keeps existing
  line breaks and does not cut a long word, indenting that leaves empty lines empty,
  hanging indents, table widths, rendering with a rule and right alignment, trailing
  padding removal, short rows, and bullets.
- `pipeline`: stage names, parsing and its failures, the sort default, each stage
  applied, stability of the sort stage, the input table left untouched, per stage
  reports, header preservation, an empty table, and the widest named column.
- `cli`: usage and version, per command help, `cut` and its complement, other
  delimiters, quoting turned off, trimming, named files, a missing file, too many
  files, `sort` and `--check`, `uniq` with counts and on selected fields, `match` on
  another column and inverted, `pipe` with and without `-e`, `wrap` with widths,
  indents and bullets, `explain` with the `--` terminator, `stats` with and without
  a header, and the exit code of every failure and empty result above.

## Container checks

| check                                                                                                                     | result                                                                                                 |
| ------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `docker build -t cutlass:verify .`                                                                                        | succeeded; the builder stage ran `go vet ./...` and `go test ./...` with `GOPROXY=off` and both passed |
| `docker run --rm --network none cutlass:verify`                                                                           | printed the usage screen                                                                               |
| `docker run --rm --network none cutlass:verify cut -H -f 1,3 /examples/shipments.tsv`                                     | printed the two selected columns for all six records                                                   |
| `docker run --rm --network none cutlass:verify pipe -H -s "cut 1-3 \| sort 3n \| uniq \| head 3" /examples/shipments.tsv` | printed the header and the three lowest-unit records                                                   |

The final image is `scratch` and contains only the binary and `examples/`.

## Command smoke tests

Run against the files in `examples/`. The exit code column is the observed code.

| command                                                                       | observed result                                                                                                                  | exit |
| ----------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- | ---- |
| `version`                                                                     | version line plus the study tool notice                                                                                          | 0    |
| `help`                                                                        | command table, exit codes, pipeline stages                                                                                       | 0    |
| `cut -H -f 1,3 examples/shipments.tsv`                                        | `name`/`units` columns for all six records                                                                                       | 0    |
| `cut -H -f -1 examples/shipments.tsv`                                         | the `version` column only                                                                                                        | 0    |
| `cut -H -c -f 2 examples/shipments.tsv`                                       | every column except `region`                                                                                                     | 0    |
| `cut -d , -H -f 3 examples/shipments.csv`                                     | the `note` column, re-quoted where it contains a comma or a quote                                                                | 0    |
| `cut -H --trim -f 1,2 examples/padded.tsv`                                    | the padded columns with the spaces removed                                                                                       | 0    |
| `sort -H -k 3n,1 examples/shipments.tsv`                                      | 7, 35, 120, 120, 120, 1200 with the equal rows in input order                                                                    | 0    |
| `sort -H -k 3nr examples/shipments.tsv`                                       | the same order reversed: 1200 first, 7 last                                                                                      | 0    |
| `sort -H -k 4v examples/shipments.tsv`                                        | 1.2, 1.9, 1.9, 1.9.1, 1.10, 2.0                                                                                                  | 0    |
| `sort -H -k 1 --check examples/shipments.tsv`                                 | `not ordered by column 1 (lexical)`                                                                                              | 2    |
| `uniq -H -c examples/shipments.tsv`                                           | five records, the repeated one counted 2                                                                                         | 0    |
| `uniq -H -f 2 examples/shipments.tsv`                                         | one record per region, four in total                                                                                             | 0    |
| `match -H -p 'a*' -p 'b*' examples/shipments.tsv`                             | the two `alpha` records and `beta`                                                                                               | 0    |
| `match -p '**/*_test.go' examples/paths.tsv`                                  | `internal/cli/cli_test.go` only                                                                                                  | 0    |
| `match -H -p 'zzz*' examples/shipments.tsv`                                   | the header and no records                                                                                                        | 2    |
| `pipe -H -s "cut 1-3 \| sort 3n \| uniq \| head 3" -e examples/shipments.tsv` | the four stage report: 6 in, 6, 6, 5, 3 out                                                                                      | 0    |
| `stats -H -n 2 examples/shipments.tsv`                                        | 6 records, widest 4, not ragged, column `region`, 4 distinct values, and the per value counts                                    | 0    |
| `stats examples/ragged.tsv`                                                   | 4 records, widest 5, ragged true, no header columns                                                                              | 0    |
| `wrap -w 60 < examples/notes.txt`                                             | both paragraphs wrapped at 60 columns, the blank line between them kept                                                          | 0    |
| `wrap -b -w 50 < examples/notes.txt`                                          | both paragraphs as bulleted items with hanging indents                                                                           | 0    |
| `explain -f '2-,-1' -w 4 -k '3n,1r' -- --not-a-flag`                          | the source of every flag, `positional: --not-a-flag`, `terminated: true`, the resolved selection `2,3,4`, and the described sort | 0    |
| `cut -f 0 examples/shipments.tsv`                                             | `term "0" must be 1 or more` on standard error                                                                                   | 1    |
| `sort -k 2z examples/shipments.tsv`                                           | the unknown modifier reported on standard error                                                                                  | 1    |
| `cut -d ab -f 1 examples/shipments.tsv`                                       | the one character rule reported on standard error                                                                                | 1    |
| `match -p '[bad' examples/shipments.tsv`                                      | the unclosed character class reported on standard error                                                                          | 1    |
| `pipe -s 'nope 1' examples/shipments.tsv`                                     | the unknown stage and the list of stages                                                                                         | 1    |
| `stats missing.tsv`                                                           | the open failure reported on standard error                                                                                      | 1    |
| `nope`                                                                        | `unknown command "nope"` and the usage screen on standard error                                                                  | 1    |

## Known limitations

- A selection that names only columns past the end of every record, such as
  `cut -H -f 9` on a four column file, prints one empty line per record and exits 0
  rather than 2. The records were kept, so the exit code reports records rather than
  fields. It is defensible and it is also surprising, and it is recorded here rather
  than papered over.
- `sort --check` reports the order and changes nothing, and uses exit code 2 for
  "not ordered". That reuses the "selected nothing" code for a different meaning.
- `uniq -c` counts whole records even when `-f` restricts the comparison, so the
  count column can be lower than the number of records the key actually matched.
- Reading is line oriented: a quoted field cannot span a line break. A file that
  needs multi-line fields is out of scope.
- Field widths are counted in runes. Text with combining marks or double width
  characters will line up by rune count, not by terminal cells.
- Time and locale play no part anywhere: comparisons are byte, number, or version
  based only.

## Provenance

Cutlass was written from scratch for this repository. There is no upstream project
and no upstream fix commit behind any part of it, so any process that requires a
real upstream repair as evidence does not apply here and is left for human review.
