// Package pipeline chains the record stages the way a shell chains commands.
//
// A pipeline is written as "cut 1,3 | sort 2n | uniq | head 5" and applied to a
// table. Each stage takes a table and returns a new one, so a stage never mutates
// the table it was handed and a caller can keep the input to compare against. The
// stage names and their arguments are a closed set, because a pipeline that accepts
// arbitrary text would have to answer questions about quoting that have nothing to
// do with records.
package pipeline

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"Cutlass/internal/record"
	"Cutlass/internal/selector"
	"Cutlass/internal/sortkey"
)

// StageKind names one available stage.
type StageKind string

// The available stages.
const (
	StageCut     StageKind = "cut"
	StageSort    StageKind = "sort"
	StageUniq    StageKind = "uniq"
	StageHead    StageKind = "head"
	StageTail    StageKind = "tail"
	StageDrop    StageKind = "drop"
	StageReverse StageKind = "reverse"
)

// Kinds returns every stage name in report order.
func Kinds() []StageKind {
	return []StageKind{StageCut, StageDrop, StageHead, StageReverse, StageSort, StageTail, StageUniq}
}

// Names returns the stage names as strings, sorted.
func Names() []string {
	out := make([]string, 0, len(Kinds()))
	for _, kind := range Kinds() {
		out = append(out, string(kind))
	}
	sort.Strings(out)
	return out
}

// Stage is one parsed step of a pipeline.
type Stage struct {
	Kind     StageKind
	Argument string
	Text     string

	selection selector.Selection
	spec      sortkey.Spec
	count     int
}

// Pipeline is a parsed chain of stages.
type Pipeline struct {
	Stages []Stage
	Text   string
}

// Parse reads a pipeline expression.
func Parse(expression string) (Pipeline, error) {
	trimmed := strings.TrimSpace(expression)
	if trimmed == "" {
		return Pipeline{}, fmt.Errorf("a pipeline cannot be empty")
	}
	out := Pipeline{Text: trimmed}
	for _, part := range strings.Split(trimmed, "|") {
		part = strings.TrimSpace(part)
		if part == "" {
			return Pipeline{}, fmt.Errorf("pipeline %q has an empty stage", expression)
		}
		stage, err := parseStage(part)
		if err != nil {
			return Pipeline{}, err
		}
		out.Stages = append(out.Stages, stage)
	}
	return out, nil
}

// parseStage reads one stage and validates its argument up front, so a bad pipeline
// fails before any records are touched.
func parseStage(text string) (Stage, error) {
	fields := strings.Fields(text)
	stage := Stage{Text: text}
	name := fields[0]
	known := false
	for _, kind := range Kinds() {
		if string(kind) == name {
			stage.Kind = kind
			known = true
			break
		}
	}
	if !known {
		return Stage{}, fmt.Errorf("unknown stage %q; the pipeline stages are %s",
			name, strings.Join(Names(), ", "))
	}
	if len(fields) > 2 {
		return Stage{}, fmt.Errorf("stage %q takes at most one argument", name)
	}
	if len(fields) == 2 {
		stage.Argument = fields[1]
	}
	switch stage.Kind {
	case StageCut:
		if stage.Argument == "" {
			return Stage{}, fmt.Errorf("stage %q needs a field selection", name)
		}
		selection, err := selector.Parse(stage.Argument)
		if err != nil {
			return Stage{}, fmt.Errorf("stage %q: %w", name, err)
		}
		stage.selection = selection
	case StageSort:
		if stage.Argument == "" {
			stage.Argument = "1"
		}
		spec, err := sortkey.Parse(stage.Argument)
		if err != nil {
			return Stage{}, fmt.Errorf("stage %q: %w", name, err)
		}
		stage.spec = spec
	case StageUniq:
		if stage.Argument == "" {
			break
		}
		selection, err := selector.Parse(stage.Argument)
		if err != nil {
			return Stage{}, fmt.Errorf("stage %q: %w", name, err)
		}
		stage.selection = selection
	case StageHead, StageTail, StageDrop:
		if stage.Argument == "" {
			return Stage{}, fmt.Errorf("stage %q needs a count", name)
		}
		count, err := strconv.Atoi(stage.Argument)
		if err != nil {
			return Stage{}, fmt.Errorf("stage %q needs a count, got %q", name, stage.Argument)
		}
		if count < 0 {
			return Stage{}, fmt.Errorf("stage %q needs a count of 0 or more", name)
		}
		stage.count = count
	case StageReverse:
		if stage.Argument != "" {
			return Stage{}, fmt.Errorf("stage %q takes no argument", name)
		}
	}
	return stage, nil
}

// Step records what one stage did, which is what makes a pipeline explainable.
type Step struct {
	Stage       string `json:"stage"`
	RecordsIn   int    `json:"records_in"`
	RecordsOut  int    `json:"records_out"`
	WidthIn     int    `json:"width_in"`
	WidthOut    int    `json:"width_out"`
	Explanation string `json:"explanation"`
}

// Result is the outcome of a whole pipeline.
type Result struct {
	Table       record.Table `json:"-"`
	Steps       []Step       `json:"steps"`
	Explanation string       `json:"explanation"`
}

// Apply runs the pipeline over a table, leaving the input untouched.
func (p Pipeline) Apply(table record.Table) (Result, error) {
	current := table.Clone()
	result := Result{Steps: []Step{}}
	for _, stage := range p.Stages {
		before := current
		next, explanation, err := stage.apply(current)
		if err != nil {
			return Result{}, fmt.Errorf("stage %q: %w", stage.Text, err)
		}
		result.Steps = append(result.Steps, Step{
			Stage:       stage.Text,
			RecordsIn:   len(before.Records),
			RecordsOut:  len(next.Records),
			WidthIn:     before.Width(),
			WidthOut:    next.Width(),
			Explanation: explanation,
		})
		current = next
	}
	result.Table = current
	result.Explanation = fmt.Sprintf("%d stage(s) took %d record(s) to %d",
		len(p.Stages), len(table.Records), len(current.Records))
	return result, nil
}

// apply runs one stage.
func (s Stage) apply(table record.Table) (record.Table, string, error) {
	switch s.Kind {
	case StageCut:
		out := table
		out.Records = make([]record.Record, 0, len(table.Records))
		for _, item := range table.Records {
			trimmed := item
			trimmed.Fields = s.selection.Apply(item.Fields)
			out.Records = append(out.Records, trimmed)
		}
		if len(table.Header) > 0 {
			out.Header = s.selection.Apply(table.Header)
		}
		return out, fmt.Sprintf("kept the fields named by %s", s.selection.Text), nil
	case StageSort:
		out := table
		rows := make([][]string, 0, len(table.Records))
		for _, item := range table.Records {
			rows = append(rows, item.Fields)
		}
		order := make([]int, len(table.Records))
		for index := range order {
			order[index] = index
		}
		sort.SliceStable(order, func(a, b int) bool {
			return s.spec.Compare(rows[order[a]], rows[order[b]]) < 0
		})
		out.Records = make([]record.Record, 0, len(table.Records))
		for _, index := range order {
			out.Records = append(out.Records, table.Records[index])
		}
		return out, "ordered by " + s.spec.Describe(), nil
	case StageUniq:
		out := table
		out.Records = make([]record.Record, 0, len(table.Records))
		seen := map[string]bool{}
		for _, item := range table.Records {
			key := s.key(item)
			if seen[key] {
				continue
			}
			seen[key] = true
			out.Records = append(out.Records, item)
		}
		return out, "dropped repeated records", nil
	case StageHead:
		out := table
		limit := s.count
		if limit > len(table.Records) {
			limit = len(table.Records)
		}
		out.Records = append([]record.Record(nil), table.Records[:limit]...)
		return out, fmt.Sprintf("kept the first %d record(s)", limit), nil
	case StageTail:
		out := table
		limit := s.count
		if limit > len(table.Records) {
			limit = len(table.Records)
		}
		out.Records = append([]record.Record(nil), table.Records[len(table.Records)-limit:]...)
		return out, fmt.Sprintf("kept the last %d record(s)", limit), nil
	case StageDrop:
		out := table
		limit := s.count
		if limit > len(table.Records) {
			limit = len(table.Records)
		}
		out.Records = append([]record.Record(nil), table.Records[limit:]...)
		return out, fmt.Sprintf("dropped the first %d record(s)", limit), nil
	case StageReverse:
		out := table
		out.Records = make([]record.Record, 0, len(table.Records))
		for index := len(table.Records) - 1; index >= 0; index-- {
			out.Records = append(out.Records, table.Records[index])
		}
		return out, "reversed the record order", nil
	default:
		return record.Table{}, "", fmt.Errorf("unknown stage %q", s.Kind)
	}
}

// key renders the comparison key of a record for the uniq stage.
func (s Stage) key(item record.Record) string {
	if s.Argument == "" {
		return strings.Join(item.Fields, "\x00")
	}
	return strings.Join(s.selection.Apply(item.Fields), "\x00")
}

// Describe renders the pipeline for a report.
func (p Pipeline) Describe() string {
	parts := make([]string, 0, len(p.Stages))
	for _, stage := range p.Stages {
		parts = append(parts, stage.Text)
	}
	return strings.Join(parts, " | ")
}

// Widest returns the highest fixed column any stage names, which lets a caller warn
// about a pipeline that asks for more columns than the input has.
func (p Pipeline) Widest() int {
	widest := 0
	for _, stage := range p.Stages {
		switch stage.Kind {
		case StageCut, StageUniq:
			if candidate := stage.selection.Widest(); candidate > widest {
				widest = candidate
			}
		case StageSort:
			if candidate := stage.spec.Widest(); candidate > widest {
				widest = candidate
			}
		}
	}
	return widest
}
