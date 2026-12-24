package semver

import (
	"fmt"
	"strings"
	"testing"
)

func mustReq(t *testing.T, s string) VersionReq {
	t.Helper()
	r, err := ParseVersionReq(s)
	if err != nil {
		t.Fatalf("ParseVersionReq(%q): %v", s, err)
	}
	return r
}

func mustCmp(t *testing.T, s string) Comparator {
	t.Helper()
	c, err := ParseComparator(s)
	if err != nil {
		t.Fatalf("ParseComparator(%q): %v", s, err)
	}
	return c
}

func assertMatchAll(t *testing.T, r VersionReq, versions ...string) {
	t.Helper()
	for _, s := range versions {
		v := mustVersion(t, s)
		if !r.Matches(v) {
			t.Errorf("%q should match %q", r, s)
		}
	}
}

func assertMatchNone(t *testing.T, r VersionReq, versions ...string) {
	t.Helper()
	for _, s := range versions {
		v := mustVersion(t, s)
		if r.Matches(v) {
			t.Errorf("%q should not match %q", r, s)
		}
	}
}

func TestReqBasic(t *testing.T) {
	r := mustReq(t, "1.0.0")
	if got := r.String(); got != "^1.0.0" {
		t.Errorf("String() = %q, want ^1.0.0", got)
	}
	assertMatchAll(t, r, "1.0.0", "1.1.0", "1.0.1")
	assertMatchNone(t, r, "0.9.9", "0.10.0", "0.1.0", "1.0.0-pre", "1.0.1-pre")
}

func TestReqDefaultAndStar(t *testing.T) {
	var zero VersionReq
	if !zero.Equal(Star) || !zero.Equal(StarRequirement()) || !zero.IsStar() || zero.Len() != 0 {
		t.Fatal("zero VersionReq, Star, and StarRequirement must all be STAR")
	}
	if zero.String() != "*" {
		t.Errorf("STAR String() = %q", zero.String())
	}
	for _, s := range []string{"*", "x", "X", " * ", "x ", "X   "} {
		r := mustReq(t, s)
		if !r.Equal(zero) || r.String() != "*" {
			t.Errorf("ParseVersionReq(%q) = %q, want STAR", s, r)
		}
		assertMatchAll(t, r, "0.0.1", "0.1.0", "1.0.0", "9.8.7+build")
		assertMatchNone(t, r, "0.0.0-alpha", "1.0.0-pre")
	}
}

func TestReqExact(t *testing.T) {
	r := mustReq(t, "=1.0.0")
	if r.String() != "=1.0.0" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "1.0.0")
	assertMatchNone(t, r, "1.0.1", "0.9.9", "0.10.0", "0.1.0", "1.0.0-pre")

	r = mustReq(t, "=0.9.0")
	assertMatchAll(t, r, "0.9.0")
	assertMatchNone(t, r, "0.9.1", "1.9.0", "0.0.9", "0.9.0-pre")

	r = mustReq(t, "=0.0.2")
	assertMatchAll(t, r, "0.0.2")
	assertMatchNone(t, r, "0.0.1", "0.0.3", "0.0.2-pre")

	r = mustReq(t, "=0.1.0-beta2.a")
	if r.String() != "=0.1.0-beta2.a" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "0.1.0-beta2.a")
	assertMatchNone(t, r, "0.9.1", "0.1.0", "0.1.1-beta2.a", "0.1.0-beta2")

	r = mustReq(t, "=0.1.0+meta")
	if r.String() != "=0.1.0" {
		t.Errorf("build metadata should be discarded in String, got %q", r.String())
	}
	assertMatchAll(t, r, "0.1.0", "0.1.0+meta", "0.1.0+any")
	assertMatchNone(t, r, "0.1.0-pre", "0.1.1")
}

func TestReqGreaterThan(t *testing.T) {
	r := mustReq(t, ">= 1.0.0")
	if r.String() != ">=1.0.0" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "1.0.0", "2.0.0")
	assertMatchNone(t, r, "0.1.0", "0.0.1", "1.0.0-pre", "2.0.0-pre")

	r = mustReq(t, ">= 2.1.0-alpha2")
	if r.String() != ">=2.1.0-alpha2" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "2.1.0-alpha2", "2.1.0-alpha3", "2.1.0", "3.0.0")
	assertMatchNone(t, r, "2.0.0", "2.1.0-alpha1", "2.0.0-alpha2", "3.0.0-alpha2")
}

func TestReqLessThan(t *testing.T) {
	r := mustReq(t, "< 1.0.0")
	if r.String() != "<1.0.0" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "0.1.0", "0.0.1")
	assertMatchNone(t, r, "1.0.0", "1.0.0-beta", "1.0.1", "0.9.9-alpha")

	r = mustReq(t, "<= 2.1.0-alpha2")
	assertMatchAll(t, r, "2.1.0-alpha2", "2.1.0-alpha1", "2.0.0", "1.0.0")
	assertMatchNone(t, r, "2.1.0", "2.2.0-alpha1", "2.0.0-alpha2", "1.0.0-alpha2")

	r = mustReq(t, ">1.0.0-alpha, <1.0.0")
	assertMatchAll(t, r, "1.0.0-beta")

	r = mustReq(t, ">1.0.0-alpha, <1.0")
	assertMatchNone(t, r, "1.0.0-beta")

	r = mustReq(t, ">1.0.0-alpha, <1")
	assertMatchNone(t, r, "1.0.0-beta")
}

func TestReqMultiple(t *testing.T) {
	r := mustReq(t, "> 0.0.9, <= 2.5.3")
	if r.String() != ">0.0.9, <=2.5.3" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "0.0.10", "1.0.0", "2.5.3")
	assertMatchNone(t, r, "0.0.8", "2.5.4")

	r = mustReq(t, "0.3.0, 0.4.0")
	if r.String() != "^0.3.0, ^0.4.0" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchNone(t, r, "0.0.8", "0.3.0", "0.4.0")

	r = mustReq(t, "<= 0.2.0, >= 0.5.0")
	if r.String() != "<=0.2.0, >=0.5.0" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchNone(t, r, "0.0.8", "0.3.0", "0.5.1")

	r = mustReq(t, "0.1.0, 0.1.4, 0.1.6")
	if r.String() != "^0.1.0, ^0.1.4, ^0.1.6" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "0.1.6", "0.1.9")
	assertMatchNone(t, r, "0.1.0", "0.1.4", "0.2.0")

	r = mustReq(t, ">=0.5.1-alpha3, <0.6")
	if r.String() != ">=0.5.1-alpha3, <0.6" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "0.5.1-alpha3", "0.5.1-alpha4", "0.5.1-beta", "0.5.1", "0.5.5")
	assertMatchNone(t, r, "0.5.1-alpha1", "0.5.2-alpha3", "0.5.5-pre", "0.5.0-pre", "0.6.0", "0.6.0-pre")

	// A third comma comparator with prerelease behavior.
	r = mustReq(t, ">=1.2.3-alpha, <2.0.0, >=1.0.0")
	assertMatchAll(t, r, "1.2.3-alpha", "1.2.3-beta", "1.5.0+build")
	assertMatchNone(t, r, "1.2.3-0", "1.5.0-rc.1", "2.0.0")
}

func TestReqCommaErrors(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"> 0.1.0,", "unexpected end of input while parsing major version number"},
		{"> 0.3.0, ,", "unexpected character ',' while parsing major version number"},
		{"1.2.3 - 2.3.4", "expected comma after patch version number, found '-'"},
		{"> 0.0.9 <= 2.5.3", "expected comma after patch version number, found '<'"},
		{"=1.2.3 || =2.3.4", "expected comma after patch version number, found '|'"},
		{"1.1 || =1.2.3", "expected comma after minor version number, found '|'"},
		{"6.* || 8.* || >= 10.*", "expected comma after minor version number, found '|'"},
		{">=1.2.3 <2.0.0", "expected comma after patch version number, found '<'"},
		{"^1.2.3,", "unexpected end of input while parsing major version number"},
		{"^1.2.3, ", "unexpected end of input while parsing major version number"},
		{"^1.2.3,,<2.0.0", "unexpected character ',' while parsing major version number"},
		{"^1.2.3 <2.0.0", "expected comma after patch version number, found '<'"},
		{"=1.2.3 || =2.3.4", "expected comma after patch version number, found '|'"},
		{">=1.2.3, <2.0.0,", "unexpected end of input while parsing major version number"},
	}
	for _, tc := range tests {
		_, err := ParseVersionReq(tc.in)
		if err == nil || err.Error() != tc.want {
			t.Errorf("ParseVersionReq(%q) error = %v, want %q", tc.in, err, tc.want)
		}
	}
}

func TestReqTilde(t *testing.T) {
	r := mustReq(t, "~1")
	assertMatchAll(t, r, "1.0.0", "1.0.1", "1.1.1")
	assertMatchNone(t, r, "0.9.1", "2.9.0", "0.0.9")

	r = mustReq(t, "~1.2")
	assertMatchAll(t, r, "1.2.0", "1.2.1")
	assertMatchNone(t, r, "1.1.1", "1.3.0", "0.0.9")

	r = mustReq(t, "~1.2.2")
	assertMatchAll(t, r, "1.2.2", "1.2.4")
	assertMatchNone(t, r, "1.2.1", "1.9.0", "1.0.9", "2.0.1", "0.1.3")

	r = mustReq(t, "~1.2.3-beta.2")
	assertMatchAll(t, r, "1.2.3", "1.2.4", "1.2.3-beta.2", "1.2.3-beta.4")
	assertMatchNone(t, r, "1.3.3", "1.1.4", "1.2.3-beta.1", "1.2.4-beta.2")
}

func TestReqCaret(t *testing.T) {
	r := mustReq(t, "^1")
	assertMatchAll(t, r, "1.1.2", "1.1.0", "1.2.1", "1.0.1")
	assertMatchNone(t, r, "0.9.1", "2.9.0", "0.1.4", "1.0.0-beta1", "0.1.0-alpha", "1.0.1-pre")

	r = mustReq(t, "^1.1")
	assertMatchAll(t, r, "1.1.2", "1.1.0", "1.2.1")
	assertMatchNone(t, r, "0.9.1", "2.9.0", "1.0.1", "0.1.4")

	r = mustReq(t, "^1.1.2")
	assertMatchAll(t, r, "1.1.2", "1.1.4", "1.2.1")
	assertMatchNone(t, r, "0.9.1", "2.9.0", "1.1.1", "0.0.1", "1.1.2-alpha1", "1.1.3-alpha1", "2.9.0-alpha1")

	r = mustReq(t, "^0.1.2")
	assertMatchAll(t, r, "0.1.2", "0.1.4")
	assertMatchNone(t, r, "0.9.1", "2.9.0", "1.1.1", "0.0.1", "0.1.2-beta", "0.1.3-alpha", "0.2.0-pre")

	r = mustReq(t, "^0.5.1-alpha3")
	assertMatchAll(t, r, "0.5.1-alpha3", "0.5.1-alpha4", "0.5.1-beta", "0.5.1", "0.5.5")
	assertMatchNone(t, r, "0.5.1-alpha1", "0.5.2-alpha3", "0.5.5-pre", "0.5.0-pre", "0.6.0")

	r = mustReq(t, "^0.0.2")
	assertMatchAll(t, r, "0.0.2")
	assertMatchNone(t, r, "0.9.1", "2.9.0", "1.1.1", "0.0.1", "0.1.4")

	r = mustReq(t, "^0.0")
	assertMatchAll(t, r, "0.0.2", "0.0.0")
	assertMatchNone(t, r, "0.9.1", "2.9.0", "1.1.1", "0.1.4")

	r = mustReq(t, "^0")
	assertMatchAll(t, r, "0.9.1", "0.0.2", "0.0.0")
	assertMatchNone(t, r, "2.9.0", "1.1.1")

	r = mustReq(t, "^1.4.2-beta.5")
	assertMatchAll(t, r, "1.4.2", "1.4.3", "1.4.2-beta.5", "1.4.2-beta.6", "1.4.2-c")
	assertMatchNone(t, r, "0.9.9", "2.0.0", "1.4.2-alpha", "1.4.2-beta.4", "1.4.3-beta.5")

	r = mustReq(t, "^1.4.2-beta.5")
	assertMatchNone(t, r, "1.4.2-alpha", "1.4.2-beta.4", "1.4.2-0")
	// A larger set of matching pre-release fields has higher precedence.
	assertMatchAll(t, r, "1.4.2-beta.5.0")
}

func TestReqWildcard(t *testing.T) {
	r := mustReq(t, "1.*")
	if r.String() != "1.*" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "1.2.0", "1.2.1", "1.1.1", "1.3.0")
	assertMatchNone(t, r, "0.0.9", "1.2.0-pre", "2.0.0")
	for _, s := range []string{"1.x", "1.X", "1.*.*", "1.x.x", "1.x.*", "1.*.x"} {
		got := mustReq(t, s)
		if !got.Equal(r) {
			t.Errorf("ParseVersionReq(%q) = %q, want %q", s, got, r)
		}
	}

	r = mustReq(t, "1.2.*")
	if r.String() != "1.2.*" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "1.2.0", "1.2.2", "1.2.4")
	assertMatchNone(t, r, "1.9.0", "1.0.9", "2.0.1", "0.1.3", "1.2.2-pre")
	for _, s := range []string{"1.2.x", "1.2.X"} {
		got := mustReq(t, s)
		if !got.Equal(r) {
			t.Errorf("ParseVersionReq(%q) = %q, want %q", s, got, r)
		}
	}

	// Wildcards with explicit operators retain the operator.
	r = mustReq(t, ">=1.*")
	if r.String() != ">=1" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "1.0.0", "2.0.0")
	assertMatchNone(t, r, "0.9.9", "1.0.0-pre", "2.0.0-pre")

	r = mustReq(t, "0.*.*")
	if r.String() != "0.*" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "0.5.0", "0.0.0")
	assertMatchNone(t, r, "1.0.0", "0.5.0-pre")

	r = mustReq(t, "0.0.*")
	if r.String() != "0.0.*" {
		t.Errorf("String() = %q", r.String())
	}
	assertMatchAll(t, r, "0.0.0", "0.0.9")
	assertMatchNone(t, r, "0.1.0", "1.0.0")
}

func TestReqParseErrors(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "unexpected end of input while parsing major version number"},
		{"\x00", `unexpected character '\0' while parsing major version number`},
		{">= >= 0.0.2", "unexpected character '>' while parsing major version number"},
		{">== 0.0.2", "unexpected character '=' while parsing major version number"},
		{"a.0.0", "unexpected character 'a' while parsing major version number"},
		{"1.0.0-", "empty identifier segment in pre-release identifier"},
		{">=", "unexpected end of input while parsing major version number"},
		{"*.1", "unexpected character after wildcard in version req"},
		{"1.*.1", "unexpected character after wildcard in version req"},
		{">=1.*.1", "unexpected character after wildcard in version req"},
		{"1.*.", "unexpected character after wildcard in version req"},
		{"*.*", "unexpected character after wildcard in version req"},
		{"**", "unexpected character after wildcard in version req"},
		{"x1", "unexpected character after wildcard in version req"},
		{"*, 0.20.0-any", "wildcard req (*) must be the only comparator in the version req"},
		{"0.20.0-any, *", "wildcard req (*) must be the only comparator in the version req"},
		{"0.20.0-any, *, 1.0", "wildcard req (*) must be the only comparator in the version req"},
		{"x, 1.0.0", "wildcard req (x) must be the only comparator in the version req"},
		{"X, 1.0.0", "wildcard req (X) must be the only comparator in the version req"},
		{"0.20.0, x", "wildcard req (x) must be the only comparator in the version req"},
		{"1.2.3-01", "invalid leading zero in pre-release identifier"},
		{"1.2.3+4.", "empty identifier segment in build metadata"},
		{"1.2.3+", "empty identifier segment in build metadata"},
		{"1.2.3-", "empty identifier segment in pre-release identifier"},
		{"1.2.3++", "empty identifier segment in build metadata"},
		{"1.", "unexpected end of input while parsing minor version number"},
		{"1.2.", "unexpected end of input while parsing patch version number"},
		{"1.2.3.4", "expected comma after patch version number, found '.'"},
		{"@1.0.0", "unexpected character '@' while parsing major version number"},
		{"=1.2.3-alpha_1", "expected comma after pre-release identifier, found '_'"},
		{"=1.2.3+build_1", "expected comma after build metadata, found '_'"},
		{"1.2.3+4\u00ff", "expected comma after build metadata, found 'ÿ'"},
	}

	for _, tc := range tests {
		_, err := ParseVersionReq(tc.in)
		if err == nil || err.Error() != tc.want {
			t.Errorf("ParseVersionReq(%q) error = %v, want %q", tc.in, err, tc.want)
		}
	}
}

func TestComparatorParse(t *testing.T) {
	tests := []struct {
		in   string
		want string
		op   Op
	}{
		{"1.2.3-alpha", "^1.2.3-alpha", OpCaret},
		{"2.X", "2.*", OpWildcard},
		{"2", "^2", OpCaret},
		{"2.x.x", "2.*", OpWildcard},
		{"=1.2.3", "=1.2.3", OpExact},
		{">1.2", ">1.2", OpGreater},
		{">=1.2.3", ">=1.2.3", OpGreaterEq},
		{"<1", "<1", OpLess},
		{"<=1.2", "<=1.2", OpLessEq},
		{"~1.2.3", "~1.2.3", OpTilde},
		{"^1.2.3", "^1.2.3", OpCaret},
		{"1.*", "1.*", OpWildcard},
		{"1.2.*", "1.2.*", OpWildcard},
	}
	for _, tc := range tests {
		c := mustCmp(t, tc.in)
		if c.String() != tc.want || c.Op != tc.op {
			t.Errorf("ParseComparator(%q) = %q op=%v, want %q op=%v", tc.in, c, c.Op, tc.want, tc.op)
		}
	}

	errTests := []struct {
		in   string
		want string
	}{
		{"1.2.3-01", "invalid leading zero in pre-release identifier"},
		{"1.2.3+4.", "empty identifier segment in build metadata"},
		{">", "unexpected end of input while parsing major version number"},
		{"1.", "unexpected end of input while parsing minor version number"},
		{"1.*.", "unexpected character after wildcard in version req"},
		{"1.2.3+4\u00ff", "unexpected character 'ÿ' after build metadata"},
		{"1.2.3 trailing", "unexpected character 't' after patch version number"},
		{"=1.2.3 || =2.3.4", "unexpected character '|' after patch version number"},
		{"1.*.1", "unexpected character after wildcard in version req"},
	}
	for _, tc := range errTests {
		_, err := ParseComparator(tc.in)
		if err == nil || err.Error() != tc.want {
			t.Errorf("ParseComparator(%q) error = %v, want %q", tc.in, err, tc.want)
		}
	}
}

func TestReqEq(t *testing.T) {
	a, b := mustReq(t, "^1"), mustReq(t, "^1")
	if !a.Equal(b) {
		t.Fatal("equal requirements should compare equal")
	}
	if a.Equal(mustReq(t, "^2")) {
		t.Fatal("different requirements should not be equal")
	}
	if !a.Equal(mustReq(t, "1")) {
		t.Fatal("normalized ^1 and 1 should compare equal")
	}
}

func TestReqLeadingDigitInPreAndBuild(t *testing.T) {
	for _, op := range []string{"=", ">", ">=", "<", "<=", "~", "^"} {
		for _, suffix := range []string{
			"1.2.3-1a", "1.2.3+1a", "1.2.3-01a", "1.2.3+01",
			"1.2.3-1+1", "1.2.3-1-1+1-1-1", "1.2.3-1a+1a", "1.2.3-1a-1a+1a-1a-1a",
		} {
			in := fmt.Sprintf("%s %s", op, suffix)
			if _, err := ParseVersionReq(in); err != nil {
				t.Errorf("ParseVersionReq(%q): %v", in, err)
			}
		}
	}
}

func TestReqExcessiveComparators(t *testing.T) {
	parts := make([]string, 32)
	for i := range parts {
		parts[i] = fmt.Sprintf(">%d", i+1)
	}
	r := mustReq(t, strings.Join(parts, ", "))
	if r.Len() != 32 {
		t.Fatalf("32 comparators parsed as %d", r.Len())
	}
	if _, err := ParseVersionReq(strings.Join(parts, ", ") + ","); err == nil || err.Error() != "excessive number of version comparators" {
		t.Errorf("trailing comma after 32 comparators error = %v", err)
	}
	parts = append(parts, ">33")
	if _, err := ParseVersionReq(strings.Join(parts, ", ")); err == nil || err.Error() != "excessive number of version comparators" {
		t.Errorf("33 comparators error = %v", err)
	}
	// >33 from the Rust test.
	var b strings.Builder
	for i := 1; i <= 34; i++ {
		if i > 1 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, ">%d", i)
	}
	if _, err := ParseVersionReq(b.String()); err == nil || err.Error() != "excessive number of version comparators" {
		t.Errorf("34 comparators error = %v", err)
	}
}

func TestReqPrereleaseQuirks(t *testing.T) {
	// Multiple pre-release comparators are enabled by any comparator sharing
	// the same major.minor.patch, not just the first one.
	r := mustReq(t, ">=1.2.3-alpha.1, <2.0.0-rc.5")
	assertMatchAll(t, r, "1.2.3-alpha.1", "1.2.3-alpha.2", "2.0.0-rc.4")
	assertMatchNone(t, r, "1.2.3-alpha.0", "2.0.0-rc.5", "2.0.0", "1.5.0-rc.1")

	r = mustReq(t, ">=1.2.3-alpha.1, <2.0.0")
	assertMatchAll(t, r, "1.2.3-alpha.1", "1.2.3-beta", "1.2.4", "1.9.9")
	assertMatchNone(t, r, "1.2.3-alpha.0", "1.5.0-rc.1", "2.0.0-rc.1", "2.0.0")

	r = mustReq(t, "^1.2.3-alpha.1")
	assertMatchAll(t, r, "1.2.3-alpha.1", "1.2.3-alpha.2", "1.2.3-beta", "1.2.3", "1.2.4", "1.9.0")
	assertMatchNone(t, r, "1.2.3-alpha.0", "1.2.4-alpha.1", "2.0.0-alpha.1")

	// Prereleases are rejected by requirements with no matching base even if
	// the numeric range would otherwise accept them.
	for _, req := range []string{"*", ">=1.0.0", ">=1.0.0, <3.0.0", "<2.0.0", ">1.0.0", "=1"} {
		r = mustReq(t, req)
		assertMatchNone(t, r, "1.2.3-alpha.1", "2.0.0-rc.1", "0.1.0-pre")
	}

	// A partial exact comparator has an empty prerelease and does not admit a
	// pre-release even at the same major.minor.
	r = mustReq(t, "=1.2")
	assertMatchAll(t, r, "1.2.0", "1.2.99")
	assertMatchNone(t, r, "1.2.0-alpha", "1.3.0", "1.1.0")

	// Explicit comparator API has the same per-comparator gating rule.
	c := mustCmp(t, ">=1.2.3-alpha.1")
	if !c.Matches(mustVersion(t, "1.2.3-alpha.2")) {
		t.Error("comparator should match same-base prerelease")
	}
	if c.Matches(mustVersion(t, "1.2.4-alpha.1")) {
		t.Error("comparator must reject a different-base prerelease")
	}
	if !c.Matches(mustVersion(t, "1.2.4")) {
		t.Error("comparator should match releases")
	}
}

func TestReqDisplay(t *testing.T) {
	tests := map[string]string{
		"*":                             "*",
		"x":                             "*",
		"^1.2.3":                        "^1.2.3",
		"1.2.3":                         "^1.2.3",
		"~ 1.2":                         "~1.2",
		">= 1.0.0, < 2.0.0":             ">=1.0.0, <2.0.0",
		"1.*":                           "1.*",
		"1.2.*":                         "1.2.*",
		"0.*.*":                         "0.*",
		"1.2.3-alpha.1+build.5, <2.0.0": "^1.2.3-alpha.1, <2.0.0",
	}
	for in, want := range tests {
		if got := mustReq(t, in).String(); got != want {
			t.Errorf("ParseVersionReq(%q).String() = %q, want %q", in, got, want)
		}
	}
}

func TestComparatorCompareOrder(t *testing.T) {
	// Check that CompareComparator follows Rust's derived field order for a
	// representative ordering: op, major, minor option/value, patch
	// option/value, pre-release.
	ordered := []string{
		"=1", "=1.0", "=1.0.0-alpha", "=1.0.0", "=1.0.1",
		"=1.1", "=1.1.0", "=2",
	}
	cs := make([]Comparator, len(ordered))
	for i, s := range ordered {
		cs[i] = mustCmp(t, s)
		if i > 0 && cs[i-1].CompareComparator(cs[i]) >= 0 {
			t.Errorf("%q should sort before %q", cs[i-1], cs[i])
		}
	}
	// Verify antisymmetry over all pairs, including different operators.
	more := append(append([]Comparator{}, cs...), mustCmp(t, ">1"), mustCmp(t, ">=1"), mustCmp(t, "<1"), mustCmp(t, "<=1"), mustCmp(t, "~1"), mustCmp(t, "^1"), mustCmp(t, "1.*"))
	for i := range more {
		for j := range more {
			ij := more[i].CompareComparator(more[j])
			ji := more[j].CompareComparator(more[i])
			if ij != -ji {
				t.Errorf("%q vs %q asymmetry: %d vs %d", more[i], more[j], ij, ji)
			}
		}
	}
	// Operator order dominates all other fields in Rust's derived Ord.
	opOrder := []string{"=999", ">0", ">=0", "<999", "<=999", "~0", "^0", "1.*"}
	for i := 1; i < len(opOrder); i++ {
		a, b := mustCmp(t, opOrder[i-1]), mustCmp(t, opOrder[i])
		if a.CompareComparator(b) >= 0 {
			t.Errorf("%q should sort before %q by Op", a, b)
		}
	}
}
