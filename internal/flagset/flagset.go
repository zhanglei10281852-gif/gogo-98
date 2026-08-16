// Package flagset is the argument parser the whole toolkit is built on.
//
// It is written from scratch because the behaviour a command line tool needs is
// mostly about the awkward cases, and those are the ones a parser has to get
// exactly right: short flags cluster, a cluster may end in a flag that takes a
// value, a long flag accepts either a space or an equals sign, a bare "--" ends
// option parsing for good, and an unknown flag is an error rather than a
// positional argument. Every one of those rules is a decision that silently
// changes what the user asked for if it is wrong.
package flagset

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Kind is the type of value a flag carries.
type Kind string

// The flag kinds.
const (
	KindBool   Kind = "bool"
	KindString Kind = "string"
	KindInt    Kind = "int"
	KindFloat  Kind = "float"
	KindList   Kind = "list"
)

// Flag is one declared option.
type Flag struct {
	Long     string
	Short    rune
	Kind     Kind
	Usage    string
	Env      string
	Required bool
	Default  string
	// Placeholder names the value in the usage line, for example FILE or N.
	Placeholder string

	set    bool
	source string
	raw    []string
}

// Name renders the flag for messages, preferring the long form.
func (f *Flag) Name() string {
	if f.Long != "" {
		return "--" + f.Long
	}
	return "-" + string(f.Short)
}

// TakesValue reports whether the flag consumes a value.
func (f *Flag) TakesValue() bool { return f.Kind != KindBool }

// Set reports whether the flag was given on the command line or by environment.
func (f *Flag) Set() bool { return f.set }

// Source names where the effective value came from.
func (f *Flag) Source() string {
	if f.source == "" {
		return "default"
	}
	return f.source
}

// ErrorKind classifies a parse failure so a caller can react without matching on
// message text.
type ErrorKind string

// The parse failure kinds.
const (
	ErrUnknownFlag  ErrorKind = "unknown_flag"
	ErrMissingValue ErrorKind = "missing_value"
	ErrBadValue     ErrorKind = "bad_value"
	ErrRequired     ErrorKind = "required_flag"
	ErrRepeated     ErrorKind = "repeated_flag"
	ErrDeclaration  ErrorKind = "declaration"
)

// ParseError is the error every failure in this package produces.
type ParseError struct {
	Kind    ErrorKind
	Flag    string
	Value   string
	Message string
}

// Error renders the failure.
func (e *ParseError) Error() string {
	if e.Flag == "" {
		return fmt.Sprintf("%s: %s", e.Kind, e.Message)
	}
	if e.Value == "" {
		return fmt.Sprintf("%s: %s", e.Flag, e.Message)
	}
	return fmt.Sprintf("%s: %s: %s", e.Flag, e.Message, e.Value)
}

// Set is a declared collection of flags for one command.
type Set struct {
	name       string
	summary    string
	flags      []*Flag
	byLong     map[string]*Flag
	byShort    map[rune]*Flag
	positional []string
	terminated bool
	lookupEnv  func(string) (string, bool)
}

// New returns an empty set for a named command.
func New(name, summary string) *Set {
	return &Set{
		name:      name,
		summary:   summary,
		byLong:    map[string]*Flag{},
		byShort:   map[rune]*Flag{},
		lookupEnv: os.LookupEnv,
	}
}

// Name and Summary describe the command.
func (s *Set) Name() string { return s.name }

// Summary is the one line description of the command.
func (s *Set) Summary() string { return s.summary }

// SetEnvLookup replaces the environment source, which is what makes the
// environment fallback testable without touching the real environment.
func (s *Set) SetEnvLookup(lookup func(string) (string, bool)) {
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}
	s.lookupEnv = lookup
}

// Declare adds a flag. A duplicate long name or short letter is a programming
// mistake and is reported as one.
func (s *Set) Declare(flag Flag) error {
	if flag.Long == "" && flag.Short == 0 {
		return &ParseError{Kind: ErrDeclaration, Message: "a flag needs a long name or a short letter"}
	}
	switch flag.Kind {
	case KindBool, KindString, KindInt, KindFloat, KindList:
	default:
		return &ParseError{Kind: ErrDeclaration, Flag: flag.Name(),
			Message: fmt.Sprintf("unsupported kind %q", flag.Kind)}
	}
	if flag.Long != "" {
		if _, taken := s.byLong[flag.Long]; taken {
			return &ParseError{Kind: ErrDeclaration, Flag: flag.Name(), Message: "long name is declared twice"}
		}
	}
	if flag.Short != 0 {
		if _, taken := s.byShort[flag.Short]; taken {
			return &ParseError{Kind: ErrDeclaration, Flag: flag.Name(), Message: "short letter is declared twice"}
		}
	}
	stored := flag
	if flag.Kind == KindBool && stored.Default == "" {
		stored.Default = "false"
	}
	s.flags = append(s.flags, &stored)
	if stored.Long != "" {
		s.byLong[stored.Long] = &stored
	}
	if stored.Short != 0 {
		s.byShort[stored.Short] = &stored
	}
	return nil
}

// MustDeclare is Declare for static declarations, panicking on a programming
// mistake because there is no sensible way to continue.
func (s *Set) MustDeclare(flag Flag) {
	if err := s.Declare(flag); err != nil {
		panic(err)
	}
}

// Flags returns the declared flags in usage order: long name, then short letter.
func (s *Set) Flags() []*Flag {
	out := append([]*Flag(nil), s.flags...)
	sort.SliceStable(out, func(a, b int) bool {
		left, right := out[a], out[b]
		if left.Long != right.Long {
			return left.Long < right.Long
		}
		return left.Short < right.Short
	})
	return out
}

// Lookup finds a declared flag by long name.
func (s *Set) Lookup(long string) (*Flag, bool) {
	flag, ok := s.byLong[long]
	return flag, ok
}

// Args returns the positional arguments left after parsing.
func (s *Set) Args() []string { return append([]string(nil), s.positional...) }

// Terminated reports whether a bare "--" was seen.
func (s *Set) Terminated() bool { return s.terminated }

// Parse consumes the arguments. Everything that is not a flag or a flag value
// becomes a positional argument, in the order it appeared.
func (s *Set) Parse(args []string) error {
	s.positional = nil
	s.terminated = false
	for _, flag := range s.flags {
		flag.set = false
		flag.source = ""
		flag.raw = nil
	}
	index := 0
	for index < len(args) {
		argument := args[index]
		switch {
		case s.terminated:
			s.positional = append(s.positional, argument)
			index++
		case argument == "--":
			// Everything after this is positional, even if it looks like a flag.
			s.terminated = true
			index++
		case strings.HasPrefix(argument, "--"):
			consumed, err := s.parseLong(args, index)
			if err != nil {
				return err
			}
			index += consumed
		case len(argument) > 1 && argument[0] == '-':
			consumed, err := s.parseShort(args, index)
			if err != nil {
				return err
			}
			index += consumed
		default:
			// A bare "-" is a conventional name for standard input, so it is a
			// positional argument rather than an empty cluster.
			s.positional = append(s.positional, argument)
			index++
		}
	}
	return s.applyEnvironment()
}

// parseLong handles one --name or --name=value argument and returns how many
// arguments it consumed.
func (s *Set) parseLong(args []string, index int) (int, error) {
	argument := strings.TrimPrefix(args[index], "--")
	name := argument
	inline := ""
	hasInline := false
	if position := strings.IndexByte(argument, '='); position >= 0 {
		name = argument[:position]
		inline = argument[position+1:]
		hasInline = true
	}
	flag, known := s.byLong[name]
	if !known {
		return 0, &ParseError{Kind: ErrUnknownFlag, Flag: "--" + name, Message: "unknown flag"}
	}
	if !flag.TakesValue() {
		if hasInline {
			if err := s.assign(flag, inline, "flag"); err != nil {
				return 0, err
			}
			return 1, nil
		}
		if err := s.assign(flag, "true", "flag"); err != nil {
			return 0, err
		}
		return 1, nil
	}
	if hasInline {
		if err := s.assign(flag, inline, "flag"); err != nil {
			return 0, err
		}
		return 1, nil
	}
	if index+1 >= len(args) {
		return 0, &ParseError{Kind: ErrMissingValue, Flag: flag.Name(), Message: "expected a value"}
	}
	if err := s.assign(flag, args[index+1], "flag"); err != nil {
		return 0, err
	}
	return 2, nil
}

// parseShort handles one cluster of short flags and returns how many arguments it
// consumed. A cluster may end in a flag that takes a value, and that value may be
// glued to the letter or given as the next argument.
func (s *Set) parseShort(args []string, index int) (int, error) {
	cluster := args[index][1:]
	for position, letter := range cluster {
		flag, known := s.byShort[letter]
		if !known {
			return 0, &ParseError{Kind: ErrUnknownFlag, Flag: "-" + string(letter), Message: "unknown flag"}
		}
		if !flag.TakesValue() {
			if err := s.assign(flag, "true", "flag"); err != nil {
				return 0, err
			}
			continue
		}
		rest := cluster[position+len(string(letter)):]
		if rest != "" {
			rest = strings.TrimPrefix(rest, "=")
			if err := s.assign(flag, rest, "flag"); err != nil {
				return 0, err
			}
			return 1, nil
		}
		if index+1 >= len(args) {
			return 0, &ParseError{Kind: ErrMissingValue, Flag: flag.Name(), Message: "expected a value"}
		}
		if err := s.assign(flag, args[index+1], "flag"); err != nil {
			return 0, err
		}
		return 2, nil
	}
	return 1, nil
}

// assign validates and records one value.
func (s *Set) assign(flag *Flag, value, source string) error {
	if flag.Kind != KindList && flag.set && source == "flag" {
		return &ParseError{Kind: ErrRepeated, Flag: flag.Name(), Message: "given more than once"}
	}
	if err := validate(flag, value); err != nil {
		return err
	}
	flag.raw = append(flag.raw, value)
	flag.set = true
	flag.source = source
	return nil
}

// validate checks a raw value against the flag kind.
func validate(flag *Flag, value string) error {
	switch flag.Kind {
	case KindBool:
		switch strings.ToLower(value) {
		case "true", "false", "1", "0", "yes", "no":
			return nil
		}
		return &ParseError{Kind: ErrBadValue, Flag: flag.Name(), Value: value, Message: "expected a boolean"}
	case KindInt:
		if _, err := strconv.Atoi(value); err != nil {
			return &ParseError{Kind: ErrBadValue, Flag: flag.Name(), Value: value, Message: "expected an integer"}
		}
	case KindFloat:
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return &ParseError{Kind: ErrBadValue, Flag: flag.Name(), Value: value, Message: "expected a number"}
		}
	case KindString, KindList:
		return nil
	}
	return nil
}

// applyEnvironment fills unset flags from the environment and then checks that
// every required flag has a value. The precedence is flag, then environment, then
// declared default.
func (s *Set) applyEnvironment() error {
	for _, flag := range s.flags {
		if flag.set || flag.Env == "" {
			continue
		}
		value, present := s.lookupEnv(flag.Env)
		if !present {
			continue
		}
		if err := s.assign(flag, value, "environment"); err != nil {
			return err
		}
	}
	for _, flag := range s.flags {
		if flag.Required && !flag.set && flag.Default == "" {
			return &ParseError{Kind: ErrRequired, Flag: flag.Name(), Message: "is required"}
		}
	}
	return nil
}

// values returns the effective raw values of a flag, falling back to its default.
func (s *Set) values(long string) []string {
	flag, ok := s.byLong[long]
	if !ok {
		return nil
	}
	if len(flag.raw) > 0 {
		return flag.raw
	}
	if flag.Default == "" {
		return nil
	}
	if flag.Kind == KindList {
		return strings.Split(flag.Default, ",")
	}
	return []string{flag.Default}
}

// Bool returns the effective value of a boolean flag.
func (s *Set) Bool(long string) bool {
	values := s.values(long)
	if len(values) == 0 {
		return false
	}
	switch strings.ToLower(values[len(values)-1]) {
	case "true", "1", "yes":
		return true
	}
	return false
}

// String returns the effective value of a string flag.
func (s *Set) String(long string) string {
	values := s.values(long)
	if len(values) == 0 {
		return ""
	}
	return values[len(values)-1]
}

// Int returns the effective value of an integer flag.
func (s *Set) Int(long string) int {
	values := s.values(long)
	if len(values) == 0 {
		return 0
	}
	parsed, err := strconv.Atoi(values[len(values)-1])
	if err != nil {
		return 0
	}
	return parsed
}

// Float returns the effective value of a floating point flag.
func (s *Set) Float(long string) float64 {
	values := s.values(long)
	if len(values) == 0 {
		return 0
	}
	parsed, err := strconv.ParseFloat(values[len(values)-1], 64)
	if err != nil {
		return 0
	}
	return parsed
}

// List returns every value given for a repeatable flag, in order.
func (s *Set) List(long string) []string {
	return append([]string(nil), s.values(long)...)
}

// Usage renders the flag table for a help screen.
func (s *Set) Usage() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%s - %s\n\n", s.name, s.summary)
	builder.WriteString("flags:\n")
	rows := make([][2]string, 0, len(s.flags))
	widest := 0
	for _, flag := range s.Flags() {
		left := ""
		switch {
		case flag.Long != "" && flag.Short != 0:
			left = fmt.Sprintf("-%s, --%s", string(flag.Short), flag.Long)
		case flag.Long != "":
			left = fmt.Sprintf("    --%s", flag.Long)
		default:
			left = fmt.Sprintf("-%s", string(flag.Short))
		}
		if flag.TakesValue() {
			placeholder := flag.Placeholder
			if placeholder == "" {
				placeholder = strings.ToUpper(string(flag.Kind))
			}
			left += " " + placeholder
		}
		right := flag.Usage
		notes := []string{}
		if flag.Required {
			notes = append(notes, "required")
		}
		if flag.Default != "" && flag.Kind != KindBool {
			notes = append(notes, "default "+flag.Default)
		}
		if flag.Env != "" {
			notes = append(notes, "env "+flag.Env)
		}
		if len(notes) > 0 {
			right += " (" + strings.Join(notes, ", ") + ")"
		}
		if len(left) > widest {
			widest = len(left)
		}
		rows = append(rows, [2]string{left, right})
	}
	for _, row := range rows {
		fmt.Fprintf(&builder, "  %s%s  %s\n", row[0], strings.Repeat(" ", widest-len(row[0])), row[1])
	}
	return builder.String()
}

// Explain renders where each effective value came from, which is what makes a
// precedence bug visible instead of merely wrong.
func (s *Set) Explain() string {
	var builder strings.Builder
	for _, flag := range s.Flags() {
		long := flag.Long
		if long == "" {
			long = string(flag.Short)
		}
		value := ""
		switch flag.Kind {
		case KindList:
			value = strings.Join(s.List(long), ",")
		default:
			value = s.String(long)
		}
		fmt.Fprintf(&builder, "%s=%s (%s)\n", flag.Name(), value, flag.Source())
	}
	return builder.String()
}
