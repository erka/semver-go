package semver

import (
	"bytes"
	"encoding/hex"
	"os"
	"strconv"
	"testing"
)

// TestRustCompatibilityFixture replays the large deterministic corpus generated
// by examples/compat_gen.rs against the real Rust semver crate 1.0.28.
// TestRustCuratedCorpus replays its readable curated companion. Both check
// exact success/failure outcomes, normalized Display strings, exact error
// messages, both Version orderings, requirement matching, and comparator
// matching.
func TestRustCompatibilityFixture(t *testing.T) {
	replayRustCorpusFile(t, "testdata/rust_compat.tsv", decodeHexField)
}

func TestRustCuratedCorpus(t *testing.T) {
	replayRustCorpusFile(t, "testdata/rust_corpus.tsv", decodeEscapedField)
}

func replayRustCorpusFile(t *testing.T, path string, decode func(*testing.T, []byte) string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read Rust corpus %s: %v", path, err)
	}

	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	mismatches := 0
	checked := 0
	skipped := 0
	report := func(format string, args ...any) {
		t.Helper()
		mismatches++
		if mismatches <= 30 {
			t.Errorf(format, args...)
		}
	}

	for lineNo, raw := range lines {
		if len(raw) == 0 || raw[0] == '#' {
			skipped++
			continue
		}
		fields := bytes.Split(raw, []byte("\t"))
		if len(fields) == 0 {
			report("line %d: empty line", lineNo+1)
			continue
		}
		kind := string(fields[0])
		checked++

		switch kind {
		case "V":
			in := decode(t, fields[1])
			wantOK := string(fields[2]) == "1"
			want := string(decode(t, fields[3]))
			got, err := ParseVersion(in)
			gotPayload := ""
			if err == nil {
				gotPayload = got.String()
			} else {
				gotPayload = err.Error()
			}
			if !checkFixtureResult(report, lineNo+1, "ParseVersion", in, err == nil, wantOK, gotPayload, want) {
				continue
			}
			if err == nil {
				roundTrip := mustVersion(t, got.String())
				if roundTrip != got {
					report("line %d: ParseVersion(%q) fields do not round-trip: %#v vs %#v", lineNo+1, in, got, roundTrip)
				}
			}

		case "P":
			in := decode(t, fields[1])
			wantOK := string(fields[2]) == "1"
			want := string(decode(t, fields[3]))
			got, err := NewPrerelease(in)
			gotPayload := ""
			if err == nil {
				gotPayload = got.String()
			} else {
				gotPayload = err.Error()
			}
			checkFixtureResult(report, lineNo+1, "NewPrerelease", in, err == nil, wantOK, gotPayload, want)

		case "B":
			in := decode(t, fields[1])
			wantOK := string(fields[2]) == "1"
			want := string(decode(t, fields[3]))
			got, err := NewBuildMetadata(in)
			gotPayload := ""
			if err == nil {
				gotPayload = got.String()
			} else {
				gotPayload = err.Error()
			}
			checkFixtureResult(report, lineNo+1, "NewBuildMetadata", in, err == nil, wantOK, gotPayload, want)

		case "C":
			in := decode(t, fields[1])
			wantOK := string(fields[2]) == "1"
			want := string(decode(t, fields[3]))
			got, err := ParseComparator(in)
			gotPayload := ""
			if err == nil {
				gotPayload = got.String()
			} else {
				gotPayload = err.Error()
			}
			checkFixtureResult(report, lineNo+1, "ParseComparator", in, err == nil, wantOK, gotPayload, want)

		case "R":
			in := decode(t, fields[1])
			wantOK := string(fields[2]) == "1"
			want := string(decode(t, fields[3]))
			got, err := ParseVersionReq(in)
			gotPayload := ""
			if err == nil {
				gotPayload = got.String()
			} else {
				gotPayload = err.Error()
			}
			checkFixtureResult(report, lineNo+1, "ParseVersionReq", in, err == nil, wantOK, gotPayload, want)

		case "O":
			aText := decode(t, fields[1])
			bText := decode(t, fields[2])
			wantCmp := parseFixtureInt(t, fields[3])
			wantPrec := parseFixtureInt(t, fields[4])
			a, aerr := ParseVersion(aText)
			b, berr := ParseVersion(bText)
			if aerr != nil || berr != nil {
				report("line %d: fixture O has unparsable version: %q (%v), %q (%v)", lineNo+1, aText, aerr, bText, berr)
				continue
			}
			if got := a.Compare(b); got != wantCmp {
				report("line %d: Compare(%q, %q) = %d, want %d", lineNo+1, aText, bText, got, wantCmp)
			}
			if got := a.ComparePrecedence(b); got != wantPrec {
				report("line %d: ComparePrecedence(%q, %q) = %d, want %d", lineNo+1, aText, bText, got, wantPrec)
			}
			if gotEq := a.Equal(b); gotEq != (wantCmp == 0) {
				report("line %d: Equal(%q, %q) = %v, want %v", lineNo+1, aText, bText, gotEq, wantCmp == 0)
			}

		case "M":
			reqText := decode(t, fields[1])
			verText := decode(t, fields[2])
			want := string(fields[3]) == "1"
			req, rerr := ParseVersionReq(reqText)
			ver, verr := ParseVersion(verText)
			if rerr != nil || verr != nil {
				report("line %d: fixture M has unparsable input: req %q (%v), version %q (%v)", lineNo+1, reqText, rerr, verText, verr)
				continue
			}
			if got := req.Matches(ver); got != want {
				report("line %d: (%q).Matches(%q) = %v, want %v", lineNo+1, reqText, verText, got, want)
			}
			// Also exercise the public slice/count accessors on each match case.
			comparators := req.Comparators()
			if len(comparators) != req.Len() {
				report("line %d: Comparators() length %d != Len() %d for %q", lineNo+1, len(comparators), req.Len(), reqText)
			}
			for i := 0; i < req.Len(); i++ {
				if got := req.ComparatorAt(i); got != comparators[i] {
					report("line %d: ComparatorAt(%d) mismatch for %q", lineNo+1, i, reqText)
					break
				}
			}

		case "MC":
			cmpText := decode(t, fields[1])
			verText := decode(t, fields[2])
			want := string(fields[3]) == "1"
			cmp, cerr := ParseComparator(cmpText)
			ver, verr := ParseVersion(verText)
			if cerr != nil || verr != nil {
				report("line %d: fixture MC has unparsable input: comparator %q (%v), version %q (%v)", lineNo+1, cmpText, cerr, verText, verr)
				continue
			}
			if got := cmp.Matches(ver); got != want {
				report("line %d: (%q).Matches(%q) = %v, want %v", lineNo+1, cmpText, verText, got, want)
			}

		default:
			report("line %d: unknown fixture record kind %q", lineNo+1, kind)
		}
	}

	if mismatches > 30 {
		t.Errorf("... and %d more mismatches", mismatches-30)
	}
	if checked == 0 {
		t.Fatal("Rust compatibility fixture was empty")
	}
	t.Logf("checked %d Rust-generated compatibility records from %s (%d comments/blank lines skipped)", checked, path, skipped)
}

func decodeHexField(t *testing.T, b []byte) string {
	t.Helper()
	if len(b)%2 != 0 {
		t.Fatalf("odd-length hex field %q", b)
	}
	out := make([]byte, len(b)/2)
	if _, err := hex.Decode(out, b); err != nil {
		t.Fatalf("decode hex field %q: %v", b, err)
	}
	return string(out)
}

// decodeEscapedField decodes the readable corpus encoding: printable ASCII is
// literal except "\\", and "\\t", "\\n", "\\r", "\\xHH" encode other bytes.
func decodeEscapedField(t *testing.T, b []byte) string {
	t.Helper()
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			out = append(out, b[i])
			continue
		}
		i++
		if i >= len(b) {
			t.Fatalf("truncated escape in fixture field %q", b)
		}
		switch b[i] {
		case '\\':
			out = append(out, '\\')
		case 't':
			out = append(out, '\t')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 'x':
			if i+2 >= len(b) {
				t.Fatalf("short \\x escape in fixture field %q", b)
			}
			hi, okHi := hexNibble(b[i+1])
			lo, okLo := hexNibble(b[i+2])
			if !okHi || !okLo {
				t.Fatalf("invalid \\x escape %q in fixture field %q", b[i-1:i+3], b)
			}
			out = append(out, hi<<4|lo)
			i += 2
		default:
			t.Fatalf("unknown escape \\%c in fixture field %q", b[i], b)
		}
	}
	return string(out)
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseFixtureInt(t *testing.T, b []byte) int {
	t.Helper()
	n, err := strconv.Atoi(string(b))
	if err != nil {
		t.Fatalf("parse fixture integer %q: %v", b, err)
	}
	return n
}

func checkFixtureResult(report func(string, ...any), line int, op, in string, gotOK, wantOK bool, got, want string) bool {
	if gotOK != wantOK {
		report("line %d: %s(%q) success = %v, want %v (got %q, want %q)", line, op, in, gotOK, wantOK, got, want)
		return false
	}
	if got != want {
		kind := "result"
		if !wantOK {
			kind = "error"
		}
		report("line %d: %s(%q) %s = %q, want %q", line, op, in, kind, got, want)
		return false
	}
	return true
}
