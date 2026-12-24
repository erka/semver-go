package semver

import (
	"fmt"
	"math"
	"unicode/utf8"
)

// Position identifies the part of a version or requirement being parsed.
// It is used in ParseError messages.
type Position uint8

const (
	PositionMajor Position = iota
	PositionMinor
	PositionPatch
	PositionPre
	PositionBuild
)

func (p Position) String() string {
	switch p {
	case PositionMajor:
		return "major version number"
	case PositionMinor:
		return "minor version number"
	case PositionPatch:
		return "patch version number"
	case PositionPre:
		return "pre-release identifier"
	case PositionBuild:
		return "build metadata"
	default:
		return "unknown position"
	}
}

type errorKind uint8

const (
	kindEmpty errorKind = iota
	kindUnexpectedEnd
	kindUnexpectedChar
	kindUnexpectedCharAfter
	kindExpectedCommaFound
	kindLeadingZero
	kindOverflow
	kindEmptySegment
	kindIllegalCharacter
	kindWildcardNotTheOnlyComparator
	kindUnexpectedAfterWildcard
	kindExcessiveComparators
)

// ParseError is returned for invalid versions, requirements, comparators, and
// identifiers. Its message matches the corresponding Rust semver error.
//
// ParseError is also available under the alias Error.
type ParseError struct {
	kind errorKind
	pos  Position
	ch   rune
}

// Error is an alias for ParseError, matching the name used by the Rust crate.
type Error = ParseError

func newParseError(kind errorKind, pos Position, ch rune) error {
	return &ParseError{kind: kind, pos: pos, ch: ch}
}

func (e *ParseError) Error() string {
	switch e.kind {
	case kindEmpty:
		return "empty string, expected a semver version"
	case kindUnexpectedEnd:
		return "unexpected end of input while parsing " + e.pos.String()
	case kindUnexpectedChar:
		return "unexpected character " + quoteChar(e.ch) + " while parsing " + e.pos.String()
	case kindUnexpectedCharAfter:
		return "unexpected character " + quoteChar(e.ch) + " after " + e.pos.String()
	case kindExpectedCommaFound:
		return "expected comma after " + e.pos.String() + ", found " + quoteChar(e.ch)
	case kindLeadingZero:
		return "invalid leading zero in " + e.pos.String()
	case kindOverflow:
		return "value of " + e.pos.String() + " exceeds u64::MAX"
	case kindEmptySegment:
		return "empty identifier segment in " + e.pos.String()
	case kindIllegalCharacter:
		return "unexpected character in " + e.pos.String()
	case kindWildcardNotTheOnlyComparator:
		return fmt.Sprintf("wildcard req (%c) must be the only comparator in the version req", e.ch)
	case kindUnexpectedAfterWildcard:
		return "unexpected character after wildcard in version req"
	case kindExcessiveComparators:
		return "excessive number of version comparators"
	default:
		return "invalid semver"
	}
}

// quoteChar formats a rune like Rust's Debug implementation for char, which is
// what the semver crate uses in its error messages.
func quoteChar(r rune) string {
	switch r {
	case '\x00':
		return `'\0'`
	case '\t':
		return `'\t'`
	case '\r':
		return `'\r'`
	case '\n':
		return `'\n'`
	case '\\':
		return `'\\'`
	case '\'':
		return `'\''`
	}
	if r < 0x20 || r == 0x7f {
		return fmt.Sprintf(`'\u{%x}'`, r)
	}
	return "'" + string(r) + "'"
}

func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// ParseVersion parses a strict SemVer 2.0.0 version (Rust's Version::parse).
//
// It requires exactly major.minor.patch, rejects leading zeroes in numeric
// core fields and numeric pre-release identifiers, and checks that every
// numeric core field fits in uint64. On success, Pre and Build are substrings
// of text and no heap allocation is performed.
func ParseVersion(text string) (Version, error) {
	if text == "" {
		return Version{}, newParseError(kindEmpty, 0, 0)
	}

	pos := PositionMajor
	major, rest, err := parseNumericIdentifier(text, pos)
	if err != nil {
		return Version{}, err
	}
	rest, err = parseDot(rest, pos)
	if err != nil {
		return Version{}, err
	}

	pos = PositionMinor
	minor, rest, err := parseNumericIdentifier(rest, pos)
	if err != nil {
		return Version{}, err
	}
	rest, err = parseDot(rest, pos)
	if err != nil {
		return Version{}, err
	}

	pos = PositionPatch
	patch, rest, err := parseNumericIdentifier(rest, pos)
	if err != nil {
		return Version{}, err
	}

	if rest == "" {
		return Version{Major: major, Minor: minor, Patch: patch}, nil
	}

	var pre Prerelease
	if rest[0] == '-' {
		pos = PositionPre
		var id string
		id, rest, err = parseIdentifier(rest[1:], pos)
		if err != nil {
			return Version{}, err
		}
		if id == "" {
			return Version{}, newParseError(kindEmptySegment, pos, 0)
		}
		pre = Prerelease(id)
	}

	var build BuildMetadata
	if rest != "" && rest[0] == '+' {
		pos = PositionBuild
		var id string
		id, rest, err = parseIdentifier(rest[1:], pos)
		if err != nil {
			return Version{}, err
		}
		if id == "" {
			return Version{}, newParseError(kindEmptySegment, pos, 0)
		}
		build = BuildMetadata(id)
	}

	if rest != "" {
		return Version{}, newParseError(kindUnexpectedCharAfter, pos, firstRune(rest))
	}

	return Version{
		Major: major,
		Minor: minor,
		Patch: patch,
		Pre:   pre,
		Build: build,
	}, nil
}

// NewPrerelease validates text as a pre-release identifier, like Rust's
// Prerelease::new. The empty string is valid and produces the empty
// identifier.
func NewPrerelease(text string) (Prerelease, error) {
	id, rest, err := parseIdentifier(text, PositionPre)
	if err != nil {
		return "", err
	}
	if rest != "" {
		return "", newParseError(kindIllegalCharacter, PositionPre, 0)
	}
	return Prerelease(id), nil
}

// NewBuildMetadata validates text as build metadata, like Rust's
// BuildMetadata::new. The empty string is valid and produces the empty
// identifier.
func NewBuildMetadata(text string) (BuildMetadata, error) {
	id, rest, err := parseIdentifier(text, PositionBuild)
	if err != nil {
		return "", err
	}
	if rest != "" {
		return "", newParseError(kindIllegalCharacter, PositionBuild, 0)
	}
	return BuildMetadata(id), nil
}

func parseNumericIdentifier(input string, pos Position) (uint64, string, error) {
	var value uint64
	length := 0

	for length < len(input) {
		digit := input[length]
		if digit < '0' || digit > '9' {
			break
		}
		if value == 0 && length > 0 {
			return 0, "", newParseError(kindLeadingZero, pos, 0)
		}
		d := uint64(digit - '0')
		if value > (math.MaxUint64-d)/10 {
			return 0, "", newParseError(kindOverflow, pos, 0)
		}
		value = value*10 + d
		length++
	}

	if length > 0 {
		return value, input[length:], nil
	}
	if input != "" {
		return 0, "", newParseError(kindUnexpectedChar, pos, firstRune(input))
	}
	return 0, "", newParseError(kindUnexpectedEnd, pos, 0)
}

func parseDot(input string, pos Position) (string, error) {
	if input != "" && input[0] == '.' {
		return input[1:], nil
	}
	if input != "" {
		return "", newParseError(kindUnexpectedCharAfter, pos, firstRune(input))
	}
	return "", newParseError(kindUnexpectedEnd, pos, 0)
}

// parseIdentifier ports the identifier scanner used for both pre-release and
// build metadata. It returns the longest valid dot-separated identifier prefix
// and the unconsumed suffix. At the start of input, a non-identifier first
// character yields an empty prefix with no error; callers decide whether an
// empty identifier is allowed.
func parseIdentifier(input string, pos Position) (string, string, error) {
	accumulated := 0
	segmentLen := 0
	segmentHasNonDigit := false

	for {
		idx := accumulated + segmentLen
		var boundary byte
		hasBoundary := idx < len(input)
		if hasBoundary {
			boundary = input[idx]
			switch {
			case boundary >= 'A' && boundary <= 'Z',
				boundary >= 'a' && boundary <= 'z',
				boundary == '-':
				segmentLen++
				segmentHasNonDigit = true
				continue
			case boundary >= '0' && boundary <= '9':
				segmentLen++
				continue
			}
		}

		if segmentLen == 0 {
			if accumulated == 0 && !(hasBoundary && boundary == '.') {
				return "", input, nil
			}
			return "", "", newParseError(kindEmptySegment, pos, 0)
		}

		if pos == PositionPre && segmentLen > 1 && !segmentHasNonDigit && input[accumulated] == '0' {
			return "", "", newParseError(kindLeadingZero, pos, 0)
		}

		accumulated += segmentLen
		if hasBoundary && boundary == '.' {
			accumulated++
			segmentLen = 0
			segmentHasNonDigit = false
			continue
		}
		return input[:accumulated], input[accumulated:], nil
	}
}

// trimSpaces removes leading ASCII spaces, matching Rust's
// trim_start_matches(' '). Unlike strings.TrimSpace it does not remove tabs,
// newlines, or other Unicode whitespace.
func trimSpaces(s string) string {
	for len(s) > 0 && s[0] == ' ' {
		s = s[1:]
	}
	return s
}

// wildcard matches Rust's wildcard helper: one of '*', 'x', or 'X'.
func wildcard(s string) (byte, string, bool) {
	if s == "" {
		return 0, s, false
	}
	switch s[0] {
	case '*', 'x', 'X':
		return s[0], s[1:], true
	default:
		return 0, s, false
	}
}
