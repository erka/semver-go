package semver

import (
	"math"
	"slices"
	"sort"
	"strings"
	"testing"
)

func mustVersion(t *testing.T, s string) Version {
	t.Helper()
	v, err := ParseVersion(s)
	if err != nil {
		t.Fatalf("ParseVersion(%q): %v", s, err)
	}
	return v
}

func TestParseVersionSuccess(t *testing.T) {
	tests := []struct {
		in   string
		want Version
	}{
		{"1.2.3", Version{Major: 1, Minor: 2, Patch: 3}},
		{"1.2.3-alpha1", Version{Major: 1, Minor: 2, Patch: 3, Pre: "alpha1"}},
		{"1.2.3+build5", Version{Major: 1, Minor: 2, Patch: 3, Build: "build5"}},
		{"1.2.3+5build", Version{Major: 1, Minor: 2, Patch: 3, Build: "5build"}},
		{"1.2.3-alpha1+build5", Version{Major: 1, Minor: 2, Patch: 3, Pre: "alpha1", Build: "build5"}},
		{"1.2.3-1.alpha1.9+build5.7.3aedf", Version{Major: 1, Minor: 2, Patch: 3, Pre: "1.alpha1.9", Build: "build5.7.3aedf"}},
		{"1.2.3-0a.alpha1.9+05build.7.3aedf", Version{Major: 1, Minor: 2, Patch: 3, Pre: "0a.alpha1.9", Build: "05build.7.3aedf"}},
		{"0.4.0-beta.1+0851523", Version{Major: 0, Minor: 4, Patch: 0, Pre: "beta.1", Build: "0851523"}},
		{"1.1.0-beta-10", Version{Major: 1, Minor: 1, Patch: 0, Pre: "beta-10"}},
		{"0.0.0", Version{}},
		{"0.0.0-0", Version{Pre: "0"}},
		{"0.0.0-0a", Version{Pre: "0a"}},
	}
	for _, tc := range tests {
		got := mustVersion(t, tc.in)
		if got != tc.want {
			t.Errorf("ParseVersion(%q) = %#v, want %#v", tc.in, got, tc.want)
		}
		if got.String() != tc.in {
			t.Errorf("Version(%q).String() = %q", tc.in, got.String())
		}
	}

	for _, in := range []string{"0.0.0+0", "0.0.0+00", "0.0.0+01", "0.0.0-00a", "0.0.0-0a.01a+00"} {
		if _, err := ParseVersion(in); err != nil {
			t.Errorf("ParseVersion(%q) unexpected error: %v", in, err)
		}
	}
}

func TestParseVersionErrors(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "empty string, expected a semver version"},
		{"  ", "unexpected character ' ' while parsing major version number"},
		{"1", "unexpected end of input while parsing major version number"},
		{"1.2", "unexpected end of input while parsing minor version number"},
		{"1.2.", "unexpected end of input while parsing patch version number"},
		{"1.2.3-", "empty identifier segment in pre-release identifier"},
		{"a.b.c", "unexpected character 'a' while parsing major version number"},
		{"1.2.3 abc", "unexpected character ' ' after patch version number"},
		{"1.2.3-01", "invalid leading zero in pre-release identifier"},
		{"1.2.3-00", "invalid leading zero in pre-release identifier"},
		{"1.2.3++", "empty identifier segment in build metadata"},
		{"1.2.3+", "empty identifier segment in build metadata"},
		{"07", "invalid leading zero in major version number"},
		{"1.02.3", "invalid leading zero in minor version number"},
		{"1.2.03", "invalid leading zero in patch version number"},
		{"111111111111111111111.0.0", "value of major version number exceeds u64::MAX"},
		{"1.111111111111111111111.0", "value of minor version number exceeds u64::MAX"},
		{"1.2.111111111111111111111", "value of patch version number exceeds u64::MAX"},
		{"8\000", `unexpected character '\0' after major version number`},
		{"1.2.3-alpha..1", "empty identifier segment in pre-release identifier"},
		{"1.2.3-alpha.", "empty identifier segment in pre-release identifier"},
		{"1.2.3+build..1", "empty identifier segment in build metadata"},
		{"1.2.3+build.", "empty identifier segment in build metadata"},
		{"1.2.3-alpha_1", "unexpected character '_' after pre-release identifier"},
		{"1.2.3+build_1", "unexpected character '_' after build metadata"},
		{"1.2.3-alpha!1", "unexpected character '!' after pre-release identifier"},
		{"1.2.3+build!1", "unexpected character '!' after build metadata"},
		{"1.2.3-al pha", "unexpected character ' ' after pre-release identifier"},
		{"1.2.3-al+pha+more", "unexpected character '+' after build metadata"},
		{"v1.2.3", "unexpected character 'v' while parsing major version number"},
		{"=1.2.3", "unexpected character '=' while parsing major version number"},
		{"1.2.3.4", "unexpected character '.' after patch version number"},
		{"1.2.3-alpha!", "unexpected character '!' after pre-release identifier"},
		{"1.2.3+build!", "unexpected character '!' after build metadata"},
		{"1.2.3+build+more", "unexpected character '+' after build metadata"},
		{"1.2.3-al+pha_build", "unexpected character '_' after build metadata"},
		{"1.2.3-\x00", "empty identifier segment in pre-release identifier"},
		{"1.2.3+\x00", "empty identifier segment in build metadata"},
		{"1.2.3+a\tb", `unexpected character '\t' after build metadata`},
	}
	for _, tc := range tests {
		_, err := ParseVersion(tc.in)
		if err == nil {
			t.Errorf("ParseVersion(%q) succeeded, want error %q", tc.in, tc.want)
			continue
		}
		if err.Error() != tc.want {
			t.Errorf("ParseVersion(%q) error = %q, want %q", tc.in, err, tc.want)
		}
	}
}

func TestParseVersionNumericBounds(t *testing.T) {
	max := uint64(math.MaxUint64)
	in := "18446744073709551615.18446744073709551615.18446744073709551615"
	got := mustVersion(t, in)
	want := Version{Major: max, Minor: max, Patch: max}
	if got != want {
		t.Fatalf("max u64 parse = %#v, want %#v", got, want)
	}
	for _, in := range []string{
		"18446744073709551616.0.0",
		"0.18446744073709551616.0",
		"0.0.18446744073709551616",
		"999999999999999999999999999999999999999.0.0",
	} {
		if _, err := ParseVersion(in); err == nil || !strings.Contains(err.Error(), "exceeds u64::MAX") {
			t.Errorf("ParseVersion(%q) error = %v, want overflow", in, err)
		}
	}
	for _, in := range []string{"000.0.0", "0.00.0", "0.0.00"} {
		if _, err := ParseVersion(in); err == nil || !strings.Contains(err.Error(), "leading zero") {
			t.Errorf("ParseVersion(%q) error = %v, want leading zero", in, err)
		}
	}
}

func TestVersionDisplay(t *testing.T) {
	for _, s := range []string{
		"1.2.3",
		"0.0.0",
		"1.2.3-alpha1",
		"1.2.3+build.42",
		"1.2.3-alpha1+42",
		"18446744073709551615.18446744073709551615.18446744073709551615-a.0+z.00",
	} {
		if got := mustVersion(t, s).String(); got != s {
			t.Errorf("String() = %q, want %q", got, s)
		}
	}
}

func TestVersionEqualityAndOrdering(t *testing.T) {
	eq := [][2]string{
		{"1.2.3", "1.2.3"},
		{"1.2.3-alpha1", "1.2.3-alpha1"},
		{"1.2.3+build.42", "1.2.3+build.42"},
		{"1.2.3-alpha1+42", "1.2.3-alpha1+42"},
	}
	for _, pair := range eq {
		a, b := mustVersion(t, pair[0]), mustVersion(t, pair[1])
		if !a.Equal(b) || a.Compare(b) != 0 || a.ComparePrecedence(b) != 0 {
			t.Errorf("%q should equal %q", pair[0], pair[1])
		}
	}

	ne := [][2]string{
		{"0.0.0", "0.0.1"},
		{"0.0.0", "0.1.0"},
		{"0.0.0", "1.0.0"},
		{"1.2.3-alpha", "1.2.3-beta"},
		{"1.2.3+23", "1.2.3+42"},
		{"1.2.3", "1.2.3-alpha"},
		{"1.2.3-alpha", "1.2.3"},
	}
	for _, pair := range ne {
		a, b := mustVersion(t, pair[0]), mustVersion(t, pair[1])
		if a.Equal(b) {
			t.Errorf("%q should not equal %q", pair[0], pair[1])
		}
	}

	// Strictly increasing chains.
	chains := [][]string{
		{
			"0.0.0", "1.0.0", "1.2.0", "1.2.3-alpha1", "1.2.3-alpha2",
			"1.2.3", "1.2.4", "1.10.0", "2.0.0-alpha2",
		},
		{
			"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta",
			"1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11",
			"1.0.0-rc.1", "1.0.0",
		},
		{
			// Build metadata is a total-order tiebreaker in Compare.
			"1.2.3", "1.2.3+0", "1.2.3+00", "1.2.3+1", "1.2.3+01",
			"1.2.3+001", "1.2.3+2", "1.2.3+10", "1.2.3+11a", "1.2.3+a", "1.2.3+b",
		},
	}
	for _, chain := range chains {
		for i := 1; i < len(chain); i++ {
			a, b := mustVersion(t, chain[i-1]), mustVersion(t, chain[i])
			if a.Compare(b) >= 0 {
				t.Errorf("%q should Compare < %q", chain[i-1], chain[i])
			}
			if b.Compare(a) <= 0 {
				t.Errorf("%q should Compare > %q", chain[i], chain[i-1])
			}
		}
	}

	// Pre-release takes priority over build metadata.
	a := mustVersion(t, "1.2.3-alpha+zzz")
	b := mustVersion(t, "1.2.3")
	if a.Compare(b) >= 0 || b.Compare(a) <= 0 {
		t.Fatal("pre-release must compare below the release regardless of build metadata")
	}
	if a.ComparePrecedence(b) >= 0 || b.ComparePrecedence(a) <= 0 {
		t.Fatal("ComparePrecedence must also place pre-release below release")
	}

	// Equal precedence, distinct build metadata.
	c := mustVersion(t, "1.2.3-alpha+23")
	d := mustVersion(t, "1.2.3-alpha+42")
	if c.ComparePrecedence(d) != 0 || d.ComparePrecedence(c) != 0 {
		t.Fatal("ComparePrecedence must ignore build metadata")
	}
	if c.Compare(d) >= 0 || d.Compare(c) <= 0 {
		t.Fatal("Compare must break ties using build metadata")
	}
}

func TestComparePrecedenceIgnoresBuildOnly(t *testing.T) {
	versions := []string{
		"1.20.0+c144a98",
		"1.20.0",
		"1.0.0",
		"1.0.0-alpha",
		"1.20.0+bc17664",
	}
	parsed := make([]Version, len(versions))
	for i, s := range versions {
		parsed[i] = mustVersion(t, s)
	}
	sort.SliceStable(parsed, func(i, j int) bool {
		return parsed[i].ComparePrecedence(parsed[j]) < 0
	})
	want := []string{
		"1.0.0-alpha",
		"1.0.0",
		"1.20.0+c144a98",
		"1.20.0",
		"1.20.0+bc17664",
	}
	for i := range want {
		if parsed[i].String() != want[i] {
			t.Fatalf("precedence sort[%d] = %s, want %s", i, parsed[i], want[i])
		}
	}

	// Full ordering ignores input stability and compares build metadata.
	raw := []string{
		"1.20.0+c144a98", "1.20.0", "1.0.0", "1.0.0-alpha", "1.20.0+bc17664",
	}
	parsed = parsed[:0]
	for _, s := range raw {
		parsed = append(parsed, mustVersion(t, s))
	}
	slices.SortFunc(parsed, func(a, b Version) int { return a.Compare(b) })
	want = []string{
		"1.0.0-alpha",
		"1.0.0",
		"1.20.0",
		"1.20.0+bc17664",
		"1.20.0+c144a98",
	}
	for i := range want {
		if parsed[i].String() != want[i] {
			t.Fatalf("full sort[%d] = %s, want %s", i, parsed[i], want[i])
		}
	}
}

func TestPrereleaseOrdering(t *testing.T) {
	chain := []string{
		"1.0.0-0", "1.0.0-1", "1.0.0-2", "1.0.0-9", "1.0.0-10",
		"1.0.0-99", "1.0.0-100", "1.0.0-0a", "1.0.0-1a0",
		"1.0.0-A", "1.0.0-Z", "1.0.0-a", "1.0.0-alpha",
		"1.0.0-alpha.0", "1.0.0-alpha.1", "1.0.0-alpha.2",
		"1.0.0-alpha.9", "1.0.0-alpha.10", "1.0.0-alpha.99",
		"1.0.0-alpha.100", "1.0.0-alpha.0a", "1.0.0-alpha.1a0",
		"1.0.0-alpha.a", "1.0.0-alpha.beta", "1.0.0-beta",
		"1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0",
	}
	for i := 1; i < len(chain); i++ {
		a, b := mustVersion(t, chain[i-1]), mustVersion(t, chain[i])
		if a.ComparePrecedence(b) >= 0 {
			t.Errorf("%q should be below %q", chain[i-1], chain[i])
		}
	}
}

func TestBuildMetadataOrdering(t *testing.T) {
	// Rust's BuildMetadata Ord tests leading-zero ordering:
	// 0 < 00 < 1 < 01 < 001 < 2 < 02 < 002 < 10.
	chain := []string{
		"1.0.0", "1.0.0+0", "1.0.0+00", "1.0.0+1", "1.0.0+01",
		"1.0.0+001", "1.0.0+2", "1.0.0+02", "1.0.0+002", "1.0.0+10",
	}
	for i := 1; i < len(chain); i++ {
		a, b := mustVersion(t, chain[i-1]), mustVersion(t, chain[i])
		if a.Compare(b) >= 0 {
			t.Errorf("%q should compare below %q", chain[i-1], chain[i])
		}
	}

	// Documentation example from Rust's BuildMetadata.
	chain = []string{
		"1.0.0+demo", "1.0.0+demo.85", "1.0.0+demo.90", "1.0.0+demo.090",
		"1.0.0+demo.200", "1.0.0+demo.1a0", "1.0.0+demo.a", "1.0.0+memo",
	}
	for i := 1; i < len(chain); i++ {
		a, b := mustVersion(t, chain[i-1]), mustVersion(t, chain[i])
		if a.Compare(b) >= 0 {
			t.Errorf("%q should compare below %q", chain[i-1], chain[i])
		}
	}
}

func TestPrereleaseAndBuildConstructors(t *testing.T) {
	validPre := []string{"", "0", "1", "alpha", "alpha1", "alpha-1", "0a", "a.0", "a.b.c", "alpha.01a", "x-y.z9"}
	for _, s := range validPre {
		p, err := NewPrerelease(s)
		if err != nil {
			t.Errorf("NewPrerelease(%q): %v", s, err)
			continue
		}
		if p.String() != s || p.Len() != len(s) || p.IsEmpty() != (s == "") {
			t.Errorf("NewPrerelease(%q) = %q len=%d empty=%v", s, p, p.Len(), p.IsEmpty())
		}
	}
	invalidPre := map[string]string{
		"01":         "invalid leading zero in pre-release identifier",
		"a.01":       "invalid leading zero in pre-release identifier",
		".":          "empty identifier segment in pre-release identifier",
		"a..b":       "empty identifier segment in pre-release identifier",
		"a.":         "empty identifier segment in pre-release identifier",
		"1.b\x00":    "unexpected character in pre-release identifier",
		"alpha_1":    "unexpected character in pre-release identifier",
		"alpha+meta": "unexpected character in pre-release identifier",
		"alpha beta": "unexpected character in pre-release identifier",
		"01.alpha":   "invalid leading zero in pre-release identifier",
		"alpha.00b1": "",
	}
	for s, want := range invalidPre {
		if want == "" {
			continue
		}
		_, err := NewPrerelease(s)
		if err == nil || err.Error() != want {
			t.Errorf("NewPrerelease(%q) error = %v, want %q", s, err, want)
		}
	}

	for _, s := range []string{"", "0", "00", "01", "01a", "build.001", "a-b.c"} {
		b, err := NewBuildMetadata(s)
		if err != nil {
			t.Errorf("NewBuildMetadata(%q): %v", s, err)
			continue
		}
		if b.String() != s || b.Len() != len(s) || b.IsEmpty() != (s == "") {
			t.Errorf("NewBuildMetadata(%q) = %q len=%d empty=%v", s, b, b.Len(), b.IsEmpty())
		}
	}
	for _, s := range []string{".", "a..b", "a.", "+meta", "a+b", "a b", "a_b"} {
		if _, err := NewBuildMetadata(s); err == nil {
			t.Errorf("NewBuildMetadata(%q) succeeded, want error", s)
		}
	}
}

func TestVersionJSONLikeComparableStruct(t *testing.T) {
	// Version is comparable and usable as a map key, since its fields are.
	a := mustVersion(t, "1.2.3-alpha.1+build.5")
	b := mustVersion(t, "1.2.3-alpha.1+build.5")
	if a != b {
		t.Fatal("equal parsed versions should be == comparable")
	}
	m := map[Version]int{a: 42}
	if m[b] != 42 {
		t.Fatal("Version should work as a map key")
	}
}
