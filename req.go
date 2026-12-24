package semver

import (
	"slices"
	"strconv"
)

// Op is a SemVer comparison operator. The constant order matches the Rust
// enum's declaration order, which is also its derived ordering.
type Op uint8

const (
	OpExact Op = iota
	OpGreater
	OpGreaterEq
	OpLess
	OpLessEq
	OpTilde
	OpCaret
	OpWildcard
)

func (op Op) String() string {
	switch op {
	case OpExact:
		return "Exact"
	case OpGreater:
		return "Greater"
	case OpGreaterEq:
		return "GreaterEq"
	case OpLess:
		return "Less"
	case OpLessEq:
		return "LessEq"
	case OpTilde:
		return "Tilde"
	case OpCaret:
		return "Caret"
	case OpWildcard:
		return "Wildcard"
	default:
		return "Op(" + strconv.Itoa(int(op)) + ")"
	}
}

// Comparator is one operator plus a partial version, such as ">=1.2" or
// "1.*". Minor, Patch, and Pre are only meaningful when HasMinor, HasPatch,
// and HasPatch are true respectively.
//
// Fields are exported to mirror Rust's public Comparator fields. Values
// produced by ParseComparator and ParseVersionReq always satisfy the
// invariants: HasPatch implies HasMinor, and a non-empty Pre implies
// HasPatch. Hand-constructed values with other combinations follow the same
// matching branches as Rust's implementation.
type Comparator struct {
	Op       Op
	HasMinor bool
	HasPatch bool
	Major    uint64
	Minor    uint64
	Patch    uint64
	Pre      Prerelease
}

// String formats the comparator using Rust's normalized Display form.
func (c Comparator) String() string {
	b := c.appendString(make([]byte, 0, 24))
	return string(b)
}

func (c Comparator) appendString(b []byte) []byte {
	switch c.Op {
	case OpExact:
		b = append(b, '=')
	case OpGreater:
		b = append(b, '>')
	case OpGreaterEq:
		b = append(b, '>', '=')
	case OpLess:
		b = append(b, '<')
	case OpLessEq:
		b = append(b, '<', '=')
	case OpTilde:
		b = append(b, '~')
	case OpCaret:
		b = append(b, '^')
	case OpWildcard:
		// No operator prefix.
	}
	b = strconv.AppendUint(b, c.Major, 10)
	if c.HasMinor {
		b = append(b, '.')
		b = strconv.AppendUint(b, c.Minor, 10)
		if c.HasPatch {
			b = append(b, '.')
			b = strconv.AppendUint(b, c.Patch, 10)
			if c.Pre != "" {
				b = append(b, '-')
				b = append(b, c.Pre...)
			}
		} else if c.Op == OpWildcard {
			b = append(b, '.', '*')
		}
	} else if c.Op == OpWildcard {
		b = append(b, '.', '*')
	}
	return b
}

// VersionReq is a Rust/Cargo-style version requirement: the intersection
// (AND) of comma-separated comparators. The zero value is STAR and matches
// every version without a pre-release.
type VersionReq struct {
	comparators []Comparator
}

// Star is the requirement equivalent to "*". It matches every release version
// and rejects every pre-release version, matching Rust's VersionReq::STAR.
// The zero VersionReq is equivalent and preferred.
var Star = VersionReq{}

// StarRequirement returns the "*" requirement. It is equivalent to the zero
// VersionReq.
func StarRequirement() VersionReq { return VersionReq{} }

// IsStar reports whether r is the "*" requirement.
func (r VersionReq) IsStar() bool { return len(r.comparators) == 0 }

// Len returns the number of comparators. A star requirement has length zero.
func (r VersionReq) Len() int { return len(r.comparators) }

// Equal reports whether r and other contain identical comparators in the same
// order. It is the Go equivalent of Rust's derived PartialEq for VersionReq;
// VersionReq itself is not comparable with == because it owns a slice.
func (r VersionReq) Equal(other VersionReq) bool {
	return slices.Equal(r.comparators, other.comparators)
}

// Comparators returns a copy of r's comparators in source order.
func (r VersionReq) Comparators() []Comparator {
	return slices.Clone(r.comparators)
}

// ComparatorAt returns the i'th comparator in source order.
func (r VersionReq) ComparatorAt(i int) Comparator { return r.comparators[i] }

// String formats the requirement in Rust's normalized Display form, joining
// comparators with ", ". The zero requirement formats as "*".
func (r VersionReq) String() string {
	if len(r.comparators) == 0 {
		return "*"
	}
	b := make([]byte, 0, len(r.comparators)*16)
	for i := range r.comparators {
		if i > 0 {
			b = append(b, ',', ' ')
		}
		b = r.comparators[i].appendString(b)
	}
	return string(b)
}

// MustParseVersionReq is ParseVersionReq that panics on error.
func MustParseVersionReq(text string) VersionReq {
	r, err := ParseVersionReq(text)
	if err != nil {
		panic(err)
	}
	return r
}

// MustParseComparator is ParseComparator that panics on error.
func MustParseComparator(text string) Comparator {
	c, err := ParseComparator(text)
	if err != nil {
		panic(err)
	}
	return c
}

const maxComparators = 32

// ParseVersionReq parses a Rust/Cargo version requirement, like Rust's
// VersionReq::parse.
//
// Requirements use comma-separated AND comparators. Whitespace is ASCII space
// only and is allowed around operators and commas. "*", "x", and "X" are
// accepted as the sole wildcard requirement; partial versions, wildcards such
// as "1.*", and the default caret operator follow Rust's grammar. Build
// metadata may appear on a comparator and is ignored.
//
// Parsing a non-star requirement allocates one slice sized for its
// comparators. On error, no VersionReq is returned.
func ParseVersionReq(text string) (VersionReq, error) {
	text = trimSpaces(text)
	if ch, rest, ok := wildcard(text); ok {
		rest = trimSpaces(rest)
		if rest == "" {
			return VersionReq{}, nil
		}
		if rest[0] == ',' {
			return VersionReq{}, newParseError(kindWildcardNotTheOnlyComparator, PositionMajor, rune(ch))
		}
		return VersionReq{}, newParseError(kindUnexpectedAfterWildcard, PositionMajor, 0)
	}

	// Up to four comparators are collected in a stack buffer, then copied once
	// into an exactly sized slice. This is one heap allocation (matching Rust's
	// single reserve_exact) and avoids slice growth allocations.
	var local [4]Comparator
	var overflow []Comparator
	count := 0

	for {
		cmp, pos, rest, err := parseComparator(text)
		if err != nil {
			if ch, afterWildcard, ok := wildcard(text); ok {
				afterWildcard = trimSpaces(afterWildcard)
				if afterWildcard == "" || afterWildcard[0] == ',' {
					err = newParseError(kindWildcardNotTheOnlyComparator, pos, rune(ch))
				}
			}
			return VersionReq{}, err
		}

		if count < len(local) {
			local[count] = cmp
		} else {
			overflow = append(overflow, cmp)
		}
		count++
		if rest == "" {
			break
		}
		if rest[0] != ',' {
			return VersionReq{}, newParseError(kindExpectedCommaFound, pos, firstRune(rest))
		}
		// Rust checks this before parsing the next comparator, so a trailing
		// comma after exactly 32 comparators is also "excessive".
		if count == maxComparators {
			return VersionReq{}, newParseError(kindExcessiveComparators, pos, 0)
		}
		text = trimSpaces(rest[1:])
	}

	comparators := make([]Comparator, count)
	n := copy(comparators, local[:min(count, len(local))])
	copy(comparators[n:], overflow)
	return VersionReq{comparators: comparators}, nil
}

// ParseComparator parses one comparator, like Rust's Comparator::parse. The
// whole string must be consumed; leading ASCII spaces are allowed. A missing
// operator defaults to caret.
func ParseComparator(text string) (Comparator, error) {
	text = trimSpaces(text)
	cmp, pos, rest, err := parseComparator(text)
	if err != nil {
		return Comparator{}, err
	}
	if rest != "" {
		return Comparator{}, newParseError(kindUnexpectedCharAfter, pos, firstRune(rest))
	}
	return cmp, nil
}

// parseOp ports the rust semver operator scanner. defaultOp is true when no
// explicit operator was present.
func parseOp(input string) (op Op, rest string, defaultOp bool) {
	if input == "" {
		return OpCaret, input, true
	}
	switch input[0] {
	case '=':
		return OpExact, input[1:], false
	case '>':
		if len(input) > 1 && input[1] == '=' {
			return OpGreaterEq, input[2:], false
		}
		return OpGreater, input[1:], false
	case '<':
		if len(input) > 1 && input[1] == '=' {
			return OpLessEq, input[2:], false
		}
		return OpLess, input[1:], false
	case '~':
		return OpTilde, input[1:], false
	case '^':
		return OpCaret, input[1:], false
	default:
		return OpCaret, input, true
	}
}

// parseComparator ports Rust's comparator parser. It returns the comparator,
// the last position reached (for diagnostics), the unconsumed suffix after
// trimming spaces, and any error.
func parseComparator(input string) (Comparator, Position, string, error) {
	op, text, defaultOp := parseOp(input)
	text = trimSpaces(text)

	pos := PositionMajor
	major, text, err := parseNumericIdentifier(text, pos)
	if err != nil {
		return Comparator{}, pos, "", err
	}

	hasWildcard := false
	var minor uint64
	hasMinor := false
	if text != "" && text[0] == '.' {
		pos = PositionMinor
		text = text[1:]
		if _, after, ok := wildcard(text); ok {
			hasWildcard = true
			if defaultOp {
				op = OpWildcard
			}
			text = after
		} else {
			minor, text, err = parseNumericIdentifier(text, pos)
			if err != nil {
				return Comparator{}, pos, "", err
			}
			hasMinor = true
		}
	}

	var patch uint64
	hasPatch := false
	if text != "" && text[0] == '.' {
		pos = PositionPatch
		text = text[1:]
		if _, after, ok := wildcard(text); ok {
			if defaultOp {
				op = OpWildcard
			}
			text = after
		} else if hasWildcard {
			return Comparator{}, pos, "", newParseError(kindUnexpectedAfterWildcard, pos, 0)
		} else {
			patch, text, err = parseNumericIdentifier(text, pos)
			if err != nil {
				return Comparator{}, pos, "", err
			}
			hasPatch = true
		}
	}

	var pre Prerelease
	if hasPatch && text != "" && text[0] == '-' {
		pos = PositionPre
		var id string
		id, text, err = parseIdentifier(text[1:], pos)
		if err != nil {
			return Comparator{}, pos, "", err
		}
		if id == "" {
			return Comparator{}, pos, "", newParseError(kindEmptySegment, pos, 0)
		}
		pre = Prerelease(id)
	}

	if hasPatch && text != "" && text[0] == '+' {
		pos = PositionBuild
		var id string
		id, text, err = parseIdentifier(text[1:], pos)
		if err != nil {
			return Comparator{}, pos, "", err
		}
		if id == "" {
			return Comparator{}, pos, "", newParseError(kindEmptySegment, pos, 0)
		}
		// Build metadata is validated and then discarded, as in Rust.
	}

	text = trimSpaces(text)
	return Comparator{
		Op:       op,
		HasMinor: hasMinor,
		HasPatch: hasPatch,
		Major:    major,
		Minor:    minor,
		Patch:    patch,
		Pre:      pre,
	}, pos, text, nil
}

// Matches reports whether version v satisfies r, using Rust's
// VersionReq::matches algorithm. A pre-release version only matches when at
// least one comparator with the same major.minor.patch has a non-empty
// pre-release and all comparators match.
func (r VersionReq) Matches(v Version) bool {
	if v.Pre == "" {
		for i := range r.comparators {
			if !matchesImpl(&r.comparators[i], &v) {
				return false
			}
		}
		return true
	}

	// A pre-release is only eligible if, in addition to every comparator
	// matching, at least one comparator with the same major.minor.patch
	// explicitly carries a pre-release identifier. Tracking compatibility
	// during the same pass is equivalent to Rust's second loop and avoids
	// revisiting the comparators.
	compatible := false
	for i := range r.comparators {
		cmp := &r.comparators[i]
		if !matchesImpl(cmp, &v) {
			return false
		}
		if preIsCompatible(cmp, &v) {
			compatible = true
		}
	}
	return compatible
}

// Matches reports whether v satisfies this single comparator, like Rust's
// Comparator::matches. For pre-release versions it additionally requires the
// comparator to have the same major.minor.patch and a non-empty pre-release.
func (c Comparator) Matches(v Version) bool {
	if !matchesImpl(&c, &v) {
		return false
	}
	return v.Pre == "" || preIsCompatible(&c, &v)
}

func matchesImpl(cmp *Comparator, ver *Version) bool {
	switch cmp.Op {
	case OpExact, OpWildcard:
		return matchesExact(cmp, ver)
	case OpGreater:
		return matchesGreater(cmp, ver)
	case OpGreaterEq:
		return matchesExact(cmp, ver) || matchesGreater(cmp, ver)
	case OpLess:
		return matchesLess(cmp, ver)
	case OpLessEq:
		return matchesExact(cmp, ver) || matchesLess(cmp, ver)
	case OpTilde:
		return matchesTilde(cmp, ver)
	case OpCaret:
		return matchesCaret(cmp, ver)
	default:
		return false
	}
}

func matchesExact(cmp *Comparator, ver *Version) bool {
	if ver.Major != cmp.Major {
		return false
	}
	if cmp.HasMinor && ver.Minor != cmp.Minor {
		return false
	}
	if cmp.HasPatch && ver.Patch != cmp.Patch {
		return false
	}
	return ver.Pre == cmp.Pre
}

func matchesGreater(cmp *Comparator, ver *Version) bool {
	if ver.Major != cmp.Major {
		return ver.Major > cmp.Major
	}
	if !cmp.HasMinor {
		return false
	}
	if ver.Minor != cmp.Minor {
		return ver.Minor > cmp.Minor
	}
	if !cmp.HasPatch {
		return false
	}
	if ver.Patch != cmp.Patch {
		return ver.Patch > cmp.Patch
	}
	return comparePrerelease(string(ver.Pre), string(cmp.Pre)) > 0
}

func matchesLess(cmp *Comparator, ver *Version) bool {
	if ver.Major != cmp.Major {
		return ver.Major < cmp.Major
	}
	if !cmp.HasMinor {
		return false
	}
	if ver.Minor != cmp.Minor {
		return ver.Minor < cmp.Minor
	}
	if !cmp.HasPatch {
		return false
	}
	if ver.Patch != cmp.Patch {
		return ver.Patch < cmp.Patch
	}
	return comparePrerelease(string(ver.Pre), string(cmp.Pre)) < 0
}

func matchesTilde(cmp *Comparator, ver *Version) bool {
	if ver.Major != cmp.Major {
		return false
	}
	if cmp.HasMinor && ver.Minor != cmp.Minor {
		return false
	}
	if cmp.HasPatch && ver.Patch != cmp.Patch {
		return ver.Patch > cmp.Patch
	}
	return comparePrerelease(string(ver.Pre), string(cmp.Pre)) >= 0
}

func matchesCaret(cmp *Comparator, ver *Version) bool {
	if ver.Major != cmp.Major {
		return false
	}
	if !cmp.HasMinor {
		return true
	}

	minor := cmp.Minor
	if !cmp.HasPatch {
		if cmp.Major > 0 {
			return ver.Minor >= minor
		}
		return ver.Minor == minor
	}

	patch := cmp.Patch
	if cmp.Major > 0 {
		if ver.Minor != minor {
			return ver.Minor > minor
		}
		if ver.Patch != patch {
			return ver.Patch > patch
		}
	} else if minor > 0 {
		if ver.Minor != minor {
			return false
		}
		if ver.Patch != patch {
			return ver.Patch > patch
		}
	} else if ver.Minor != minor || ver.Patch != patch {
		return false
	}

	return comparePrerelease(string(ver.Pre), string(cmp.Pre)) >= 0
}

func preIsCompatible(cmp *Comparator, ver *Version) bool {
	return cmp.Major == ver.Major &&
		cmp.HasMinor && cmp.Minor == ver.Minor &&
		cmp.HasPatch && cmp.Patch == ver.Patch &&
		cmp.Pre != ""
}
