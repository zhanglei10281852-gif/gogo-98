# Cutlass

Cutlass is a small command line toolkit for delimited text: it cuts fields, sorts
records by several keys at once, drops duplicates, matches glob patterns, chains all
of that into a pipeline, and lays text out for a terminal. It is written in Go with
the standard library only, builds offline, and runs as a single static binary.

This is an independent study project. It is not affiliated with, sponsored by, or
endorsed by any company, product, or organisation, and it is not a clone of any
particular existing tool. It exists to make the awkward parts of command line
plumbing explicit and testable: flag clustering, value precedence, quoting, sort
stability, and the difference between "no answer" and "could not answer".

Everything under `examples/` is invented for illustration. The names, regions,
counts, and notes describe nothing real.

## Quick start

```
go build -o cutlass ./cmd/cutlass

./cutlass help
./cutlass cut -H -f 1,3 examples/shipments.tsv
./cutlass sort -H -k 3n,1 examples/shipments.tsv
./cutlass pipe -H -s "cut 1-3 | sort 3n | uniq | head 3" -e examples/shipments.tsv
```

Or with Docker, which builds and tests offline and produces a `scratch` image:

```
docker build -t cutlass .
docker run --rm --network none cutlass cut -H -f 1,3 /examples/shipments.tsv
```

## Commands

| command   | what it does                                           |
| --------- | ------------------------------------------------------ |
| `cut`     | keep the fields a selection names, or their complement |
| `sort`    | order records by one or more keys, or check the order  |
| `uniq`    | drop repeated records, optionally counting them        |
| `match`   | keep the records whose field matches a glob pattern    |
| `pipe`    | apply a chain of stages and explain what each one did  |
| `wrap`    | wrap text to a width, with hanging indents or bullets  |
| `explain` | show where every flag value came from                  |
| `stats`   | describe the shape of the input                        |
| `version` | print the version                                      |
| `help`    | print the command surface                              |

Input comes from a named file or from standard input; a bare `-` means standard
input as well.

## Exit codes

| code | meaning                                 |
| ---- | --------------------------------------- |
| `0`  | the command ran and produced its answer |
| `1`  | the command could not run               |
| `2`  | the command ran and selected nothing    |

The third code is the reason the tool exists in this shape: a filter that finds no
match is not a failure, but a script that cannot tell "no matches" from "matched
everything" is a script waiting to go wrong.

## Shared input flags

| flag                | meaning                                                            |
| ------------------- | ------------------------------------------------------------------ |
| `-d`, `--delimiter` | field delimiter, `tab` or `\t` for a tab (env `CUTLASS_DELIMITER`) |
| `-q`, `--quote`     | quote character, or `none` to disable quoting                      |
| `--trim`            | trim spaces around every field after splitting                     |
| `-H`, `--header`    | treat the first record as column names                             |
| `-h`, `--help`      | print the usage of the command                                     |

`cut` adds `-f/--fields` and `-c/--complement`. `sort` adds `-k/--key` and
`--check`. `uniq` adds `-f/--fields` and `-c/--count`. `match` adds `-p/--pattern`
(repeatable), `-n/--field`, and `-x/--invert`. `pipe` adds `-s/--stages` and
`-e/--explain`. `wrap` adds `-w/--width` (env `CUTLASS_WIDTH`), `-i/--indent`, and
`-b/--bullets`. `stats` adds `-n/--column`.

## The expression languages

**Field selections** (`-f`) are comma separated terms, one based: `1` is a single
column, `3-5` a closed range, `7-` runs to the end of the record, `-1` counts from
the end, and `*` is every column. Columns come out in the order the expression named
them, duplicates removed. An index past the end of a record is dropped rather than
reported, because a ragged file is normal.

**Sort keys** (`-k`) are comma separated too: a column index followed by modifiers,
written either as `2nr` or `2:n:r`. The modifiers are `n` numeric, `v` version-like,
`l` by length, `f` case folded, and `r` to reverse that key alone. Keys apply in the
order given and the sort is stable, so `sort -k 2` followed by `sort -k 1` means
what it looks like it means. Version mode compares dotted segments as numbers, so
`1.2` sorts before `1.9`, which sorts before `1.10`.

**Glob patterns** (`-p`) use `?` for one character, `*` for a run within a path
segment, `**` for a run that may cross `/`, `[a-z]` and `[!abc]` for character
classes, and `\` to escape any of them. A pattern matches the whole field, not a
substring.

**Pipelines** (`-s`) are stages separated by `|`, drawn from `cut`, `sort`, `uniq`,
`head`, `tail`, `drop`, and `reverse`. Every stage argument is validated before any
record is touched, so a bad pipeline fails before it changes anything. With `-e`
each stage reports how many records went in, how many came out, and what it did.

## How it is put together

| package              | what lives there                                                                                                               |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `internal/flagset`   | the argument parser: clusters, `--key=value`, `--`, repeatable flags, environment fallback, typed values, usage and provenance |
| `internal/selector`  | field selection expressions and how they resolve against a record width                                                        |
| `internal/record`    | dialects, quote and escape aware splitting, joining, reading and writing tables                                                |
| `internal/sortkey`   | multi-key specifications and the lexical, numeric, version and length comparisons                                              |
| `internal/globmatch` | pattern compilation and the backtracking matcher                                                                               |
| `internal/textwrap`  | rune-width padding, truncation, wrapping and aligned tables                                                                    |
| `internal/pipeline`  | the stage chain, applied without mutating the input table                                                                      |
| `internal/cli`       | the command surface, flag declarations and exit codes                                                                          |

Two rules shape the internals. A stage never mutates the table it was handed, so a
caller can always compare the result against the input. And a value that came from a
flag, from the environment, or from a default is always able to say which, because a
precedence bug that cannot be seen is a precedence bug that survives.

## Tests

```
go vet ./...
go test ./...
```

Every package has its own tests: the parser is exercised through its awkward cases,
the matcher through the interaction of `*` and `/`, the sort through stability and
each comparison mode, and the command surface end to end through its exit codes.

## Repository layout

```
cmd/cutlass/        the entry point
internal/           the packages listed above
examples/           invented sample data
Dockerfile          offline multi-stage build, scratch final image
RELEASE_REPORT.md   what was verified for this release
```

No license is granted or implied by this repository.
