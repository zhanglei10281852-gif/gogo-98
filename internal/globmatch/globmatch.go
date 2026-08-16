// Package globmatch matches shell style patterns against names.
//
// The supported syntax is the small one every command line tool needs: ? for one
// character, * for any run of characters within a path segment, ** for any run
// including separators, and [abc] or [a-z] or [!abc] for a character class. The
// matcher is written as an explicit backtracking walk rather than a translation to
// a regular expression, because the interesting behaviour is precisely how * and
// the separator interact and that is easier to state directly.
package globmatch

import (
	"fmt"
	"sort"
	"strings"
)

// Separator is the path separator patterns are aware of.
const Separator = '/'

// Pattern is a compiled pattern.
type Pattern struct {
	Text     string
	tokens   []token
	AnyDepth bool
}

// token is one compiled element.
type token struct {
	kind    tokenKind
	literal rune
	class   []classRange
	negated bool
}

type tokenKind int

const (
	tokenLiteral    tokenKind = iota
	tokenAny                  // ?
	tokenStar                 // *
	tokenDoubleStar           // **
	tokenClass                // [...]
)

// classRange is one range inside a character class.
type classRange struct {
	low  rune
	high rune
}

// Compile parses a pattern.
func Compile(text string) (*Pattern, error) {
	if text == "" {
		return nil, fmt.Errorf("a pattern cannot be empty")
	}
	out := &Pattern{Text: text}
	runes := []rune(text)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		switch character {
		case '?':
			out.tokens = append(out.tokens, token{kind: tokenAny})
		case '*':
			if index+1 < len(runes) && runes[index+1] == '*' {
				out.tokens = append(out.tokens, token{kind: tokenDoubleStar})
				out.AnyDepth = true
				index++
				continue
			}
			out.tokens = append(out.tokens, token{kind: tokenStar})
		case '[':
			consumed, parsed, err := parseClass(runes[index:])
			if err != nil {
				return nil, err
			}
			out.tokens = append(out.tokens, parsed)
			index += consumed - 1
		case '\\':
			if index+1 >= len(runes) {
				return nil, fmt.Errorf("pattern %q ends with a dangling escape", text)
			}
			index++
			out.tokens = append(out.tokens, token{kind: tokenLiteral, literal: runes[index]})
		default:
			out.tokens = append(out.tokens, token{kind: tokenLiteral, literal: character})
		}
	}
	return out, nil
}

// parseClass reads a [...] class and returns how many runes it consumed.
func parseClass(runes []rune) (int, token, error) {
	out := token{kind: tokenClass}
	index := 1
	if index < len(runes) && (runes[index] == '!' || runes[index] == '^') {
		out.negated = true
		index++
	}
	if index < len(runes) && runes[index] == ']' {
		// A leading ] is a literal member, which keeps [] from being an empty class.
		out.class = append(out.class, classRange{low: ']', high: ']'})
		index++
	}
	for index < len(runes) && runes[index] != ']' {
		low := runes[index]
		if low == '\\' {
			if index+1 >= len(runes) {
				return 0, token{}, fmt.Errorf("character class ends with a dangling escape")
			}
			index++
			low = runes[index]
		}
		if index+2 < len(runes) && runes[index+1] == '-' && runes[index+2] != ']' {
			high := runes[index+2]
			if high < low {
				return 0, token{}, fmt.Errorf("character range %q-%q is inverted", string(low), string(high))
			}
			out.class = append(out.class, classRange{low: low, high: high})
			index += 3
			continue
		}
		out.class = append(out.class, classRange{low: low, high: low})
		index++
	}
	if index >= len(runes) {
		return 0, token{}, fmt.Errorf("character class is not closed")
	}
	if len(out.class) == 0 {
		return 0, token{}, fmt.Errorf("character class is empty")
	}
	return index + 1, out, nil
}

// Match reports whether the pattern matches the whole name.
func (p *Pattern) Match(name string) bool {
	return matchTokens(p.tokens, []rune(name))
}

// matchTokens walks the tokens against the name, backtracking over the stars.
func matchTokens(tokens []token, name []rune) bool {
	if len(tokens) == 0 {
		return len(name) == 0
	}
	head := tokens[0]
	switch head.kind {
	case tokenStar:
		// A single star does not cross a separator, so the run it may consume stops
		// at the first one.
		limit := len(name)
		for offset := 0; offset < len(name); offset++ {
			if name[offset] == Separator {
				limit = offset
				break
			}
		}
		for consumed := 0; consumed <= limit; consumed++ {
			if matchTokens(tokens[1:], name[consumed:]) {
				return true
			}
		}
		return false
	case tokenDoubleStar:
		for consumed := 0; consumed <= len(name); consumed++ {
			if matchTokens(tokens[1:], name[consumed:]) {
				return true
			}
		}
		return false
	case tokenAny:
		if len(name) == 0 || name[0] == Separator {
			return false
		}
		return matchTokens(tokens[1:], name[1:])
	case tokenClass:
		if len(name) == 0 || name[0] == Separator {
			return false
		}
		if !head.matchesClass(name[0]) {
			return false
		}
		return matchTokens(tokens[1:], name[1:])
	default:
		if len(name) == 0 || name[0] != head.literal {
			return false
		}
		return matchTokens(tokens[1:], name[1:])
	}
}

// matchesClass reports whether a character satisfies a class token.
func (t token) matchesClass(character rune) bool {
	inside := false
	for _, item := range t.class {
		if character >= item.low && character <= item.high {
			inside = true
			break
		}
	}
	if t.negated {
		return !inside
	}
	return inside
}

// Literal reports whether the pattern has no wildcards, which lets a caller skip
// the matcher entirely.
func (p *Pattern) Literal() bool {
	for _, item := range p.tokens {
		if item.kind != tokenLiteral {
			return false
		}
	}
	return true
}

// Prefix returns the leading literal run of the pattern, which is the longest name
// prefix every match must share.
func (p *Pattern) Prefix() string {
	var builder strings.Builder
	for _, item := range p.tokens {
		if item.kind != tokenLiteral {
			break
		}
		builder.WriteRune(item.literal)
	}
	return builder.String()
}

// Filter returns the names the pattern matches, in the order they were given.
func (p *Pattern) Filter(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if p.Match(name) {
			out = append(out, name)
		}
	}
	return out
}

// MatchAny reports whether any of the compiled patterns matches the name.
func MatchAny(patterns []*Pattern, name string) bool {
	for _, pattern := range patterns {
		if pattern.Match(name) {
			return true
		}
	}
	return false
}

// CompileAll compiles a list of patterns.
func CompileAll(texts []string) ([]*Pattern, error) {
	out := make([]*Pattern, 0, len(texts))
	for _, text := range texts {
		pattern, err := Compile(text)
		if err != nil {
			return nil, err
		}
		out = append(out, pattern)
	}
	return out, nil
}

// Describe renders the compiled shape of a pattern for a report.
func (p *Pattern) Describe() string {
	parts := make([]string, 0, len(p.tokens))
	for _, item := range p.tokens {
		switch item.kind {
		case tokenAny:
			parts = append(parts, "any")
		case tokenStar:
			parts = append(parts, "star")
		case tokenDoubleStar:
			parts = append(parts, "double-star")
		case tokenClass:
			ranges := make([]string, 0, len(item.class))
			for _, entry := range item.class {
				if entry.low == entry.high {
					ranges = append(ranges, string(entry.low))
					continue
				}
				ranges = append(ranges, string(entry.low)+"-"+string(entry.high))
			}
			sort.Strings(ranges)
			label := "class[" + strings.Join(ranges, "") + "]"
			if item.negated {
				label = "negated-" + label
			}
			parts = append(parts, label)
		default:
			parts = append(parts, "literal("+string(item.literal)+")")
		}
	}
	return strings.Join(parts, " ")
}
