// Package semver is a Go implementation of the parsing, ordering, and
// requirement-matching semantics of the Rust semver crate (1.0.x).
//
// The public model closely follows Rust's Version, VersionReq, Comparator,
// Prerelease, and BuildMetadata types. In particular:
//
//   - Version parsing is strict SemVer 2.0.0 and rejects leading zeroes,
//     partial versions, and numeric overflow.
//   - Compare includes build metadata as a final tiebreaker, like Rust's Ord
//     implementation; ComparePrecedence ignores it, like cmp_precedence.
//   - VersionReq uses comma-separated AND comparators, Rust/Cargo operator
//     normalization, and Rust's prerelease gating rules.
//
// Parsed versions and requirements are value types. Parsed strings are stored
// as substrings of the input, so successful parsing performs no allocations
// for a Version and one small allocation for a non-star VersionReq.
package semver

import "strconv"

// Prerelease is the optional pre-release identifier of a Version, without
// the leading '-'. The empty string is the absence of a pre-release.
type Prerelease string

// BuildMetadata is the optional build metadata of a Version, without the
// leading '+'. The empty string is the absence of build metadata.
type BuildMetadata string

// EmptyPrerelease and EmptyBuildMetadata are the empty identifiers. They are
// the zero values and may also be written as Prerelease("") and
// BuildMetadata("").
const (
	EmptyPrerelease    Prerelease    = ""
	EmptyBuildMetadata BuildMetadata = ""
)

// Version is a strict SemVer 2.0.0 version.
//
// The zero value is the valid version 0.0.0 with no pre-release or build
// metadata. Pre and Build are normally substrings of the input passed to
// ParseVersion. Like Rust's public fields, they can also be assigned directly
// when constructing a value; use NewPrerelease and NewBuildMetadata to
// validate arbitrary text.
type Version struct {
	Major uint64
	Minor uint64
	Patch uint64
	Pre   Prerelease
	Build BuildMetadata
}

// NewVersion returns major.minor.patch with no pre-release or build metadata.
func NewVersion(major, minor, patch uint64) Version {
	return Version{Major: major, Minor: minor, Patch: patch}
}

// MustParseVersion is ParseVersion that panics on error.
func MustParseVersion(text string) Version {
	v, err := ParseVersion(text)
	if err != nil {
		panic(err)
	}
	return v
}

// IsEmpty reports whether p has no pre-release identifier.
func (p Prerelease) IsEmpty() bool { return p == "" }

// Len returns the byte length of p, like Rust's Prerelease::len.
func (p Prerelease) Len() int { return len(p) }

// String returns the identifier without a leading '-'.
func (p Prerelease) String() string { return string(p) }

// IsEmpty reports whether b has no build metadata.
func (b BuildMetadata) IsEmpty() bool { return b == "" }

// Len returns the byte length of b.
func (b BuildMetadata) Len() int { return len(b) }

// String returns the identifier without a leading '+'.
func (b BuildMetadata) String() string { return string(b) }

// Compare returns -1, 0, or +1 according to Rust's Ord for Version: major,
// minor, patch, pre-release, then build metadata. Build metadata is therefore
// a final tiebreaker.
func (v Version) Compare(other Version) int {
	if v.Major < other.Major {
		return -1
	}
	if v.Major > other.Major {
		return 1
	}
	if v.Minor < other.Minor {
		return -1
	}
	if v.Minor > other.Minor {
		return 1
	}
	if v.Patch < other.Patch {
		return -1
	}
	if v.Patch > other.Patch {
		return 1
	}
	return compareVersionTail(v.Pre, v.Build, other.Pre, other.Build)
}

// compareVersionTail compares prerelease and then build metadata. Keeping it
// out of line lets Compare's fast path for differing numeric fields inline at
// call sites.
func compareVersionTail(aPre Prerelease, aBuild BuildMetadata, bPre Prerelease, bBuild BuildMetadata) int {
	if aPre != bPre {
		return comparePrerelease(string(aPre), string(bPre))
	}
	if aBuild == bBuild {
		return 0
	}
	return compareBuildMetadata(string(aBuild), string(bBuild))
}

// ComparePrecedence compares major, minor, patch, and pre-release while
// ignoring build metadata, like Rust's Version::cmp_precedence.
func (v Version) ComparePrecedence(other Version) int {
	if v.Major < other.Major {
		return -1
	}
	if v.Major > other.Major {
		return 1
	}
	if v.Minor < other.Minor {
		return -1
	}
	if v.Minor > other.Minor {
		return 1
	}
	if v.Patch < other.Patch {
		return -1
	}
	if v.Patch > other.Patch {
		return 1
	}
	if v.Pre == other.Pre {
		return 0
	}
	return comparePrerelease(string(v.Pre), string(other.Pre))
}

// Equal reports whether every field, including build metadata, is equal.
func (v Version) Equal(other Version) bool {
	return v.Major == other.Major &&
		v.Minor == other.Minor &&
		v.Patch == other.Patch &&
		v.Pre == other.Pre &&
		v.Build == other.Build
}

// String formats the version as major.minor.patch[-pre][+build].
func (v Version) String() string {
	var buf [64]byte
	b := buf[:0]
	b = strconv.AppendUint(b, v.Major, 10)
	b = append(b, '.')
	b = strconv.AppendUint(b, v.Minor, 10)
	b = append(b, '.')
	b = strconv.AppendUint(b, v.Patch, 10)
	if v.Pre != "" {
		b = append(b, '-')
		b = append(b, v.Pre...)
	}
	if v.Build != "" {
		b = append(b, '+')
		b = append(b, v.Build...)
	}
	return string(b)
}

// CompareComparator returns -1, 0, or +1 according to Rust's derived Ord for
// Comparator: op, major, optional minor, optional patch, then pre-release.
// It is primarily useful for deterministic ordering and diagnostics; matching
// uses VersionReq.Matches, not comparator ordering.
func (c Comparator) CompareComparator(other Comparator) int {
	if c.Op != other.Op {
		if c.Op < other.Op {
			return -1
		}
		return 1
	}
	if x := compareUint64(c.Major, other.Major); x != 0 {
		return x
	}
	if c.HasMinor != other.HasMinor {
		if !c.HasMinor {
			return -1
		}
		return 1
	}
	if c.HasMinor {
		if x := compareUint64(c.Minor, other.Minor); x != 0 {
			return x
		}
	}
	if c.HasPatch != other.HasPatch {
		if !c.HasPatch {
			return -1
		}
		return 1
	}
	if c.HasPatch {
		if x := compareUint64(c.Patch, other.Patch); x != 0 {
			return x
		}
	}
	return comparePrerelease(string(c.Pre), string(other.Pre))
}

func compareUint64(a, b uint64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// comparePrerelease ports Prerelease::cmp. An empty identifier (a release)
// sorts after every non-empty pre-release. Dot-separated segments are compared
// numerically when both consist solely of digits; otherwise numeric segments
// sort before non-numeric segments and non-numeric segments use ASCII byte
// order. A longer set of equal-prefix segments has higher precedence.
func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}

	ai, bi := 0, 0
	for {
		// Scan both current dot-separated segments and record whether each
		// consists solely of ASCII digits in the same pass.
		ae, an := ai, true
		for ae < len(a) {
			c := a[ae]
			if c == '.' {
				break
			}
			if c < '0' || c > '9' {
				an = false
			}
			ae++
		}
		be, bn := bi, true
		for be < len(b) {
			c := b[be]
			if c == '.' {
				break
			}
			if c < '0' || c > '9' {
				bn = false
			}
			be++
		}

		as, bs := a[ai:ae], b[bi:be]
		switch {
		case an && bn:
			// Valid pre-release numeric identifiers have no leading zeroes,
			// so length then bytes is numeric order. This also mirrors Rust's
			// Ord implementation for arbitrary strings.
			if len(as) != len(bs) {
				if len(as) < len(bs) {
					return -1
				}
				return 1
			}
			if as != bs {
				if as < bs {
					return -1
				}
				return 1
			}
		case an:
			return -1
		case bn:
			return 1
		default:
			if as != bs {
				if as < bs {
					return -1
				}
				return 1
			}
		}

		aMore := ae < len(a)
		bMore := be < len(b)
		if !aMore {
			// All segments of a matched the prefix of b.
			if bMore {
				return -1
			}
			return 0
		}
		if !bMore {
			return 1
		}
		ai = ae + 1
		bi = be + 1
	}
}

// compareBuildMetadata ports BuildMetadata::cmp. Dot-separated numeric
// segments are compared after trimming leading zeroes, with the original
// segment length as a final tiebreaker. Non-numeric segments use ASCII order,
// numeric segments sort first, and a longer set wins after equal prefixes.
func compareBuildMetadata(a, b string) int {
	if a == b {
		return 0
	}

	ai, bi := 0, 0
	for {
		ae, an := ai, true
		for ae < len(a) {
			c := a[ae]
			if c == '.' {
				break
			}
			if c < '0' || c > '9' {
				an = false
			}
			ae++
		}
		be, bn := bi, true
		for be < len(b) {
			c := b[be]
			if c == '.' {
				break
			}
			if c < '0' || c > '9' {
				bn = false
			}
			be++
		}

		as, bs := a[ai:ae], b[bi:be]
		switch {
		case an && bn:
			at := ai
			for at < ae && a[at] == '0' {
				at++
			}
			bt := bi
			for bt < be && b[bt] == '0' {
				bt++
			}
			av, bv := a[at:ae], b[bt:be]
			if len(av) != len(bv) {
				if len(av) < len(bv) {
					return -1
				}
				return 1
			}
			if av != bv {
				if av < bv {
					return -1
				}
				return 1
			}
			if len(as) != len(bs) {
				if len(as) < len(bs) {
					return -1
				}
				return 1
			}
		case an:
			return -1
		case bn:
			return 1
		default:
			if as != bs {
				if as < bs {
					return -1
				}
				return 1
			}
		}

		aMore := ae < len(a)
		bMore := be < len(b)
		if !aMore {
			if bMore {
				return -1
			}
			return 0
		}
		if !bMore {
			return 1
		}
		ai = ae + 1
		bi = be + 1
	}
}
