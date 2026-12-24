package semver

import (
	"slices"
	"testing"
)

var (
	benchInt  int
	benchBool bool
	benchVer  Version
	benchReq  VersionReq
	benchCmp  Comparator
)

var (
	benchVersionTexts = []string{
		"1.0.0",
		"1.2.3",
		"1.2.4",
		"1.2.3-alpha.1",
		"2.0.0-rc.1+build.42",
		"0.9.12",
		"10.20.30",
		"1.2.3+20130313144700",
	}
	benchReqTexts = []string{
		"^1.2.3",
		"~1.2",
		">=1.0.0, <2.0.0",
		"=1.2.3",
		"1.*",
		"*",
		"^0.2.3",
		">=1.2.3-alpha.1, <2.0.0",
	}

	benchVersions = mustBenchVersions(benchVersionTexts)
	benchReqs     = mustBenchReqs(benchReqTexts)
)

func mustBenchVersions(texts []string) []Version {
	out := make([]Version, len(texts))
	for i, s := range texts {
		v, err := ParseVersion(s)
		if err != nil {
			panic(err)
		}
		out[i] = v
	}
	return out
}

func mustBenchReqs(texts []string) []VersionReq {
	out := make([]VersionReq, len(texts))
	for i, s := range texts {
		r, err := ParseVersionReq(s)
		if err != nil {
			panic(err)
		}
		out[i] = r
	}
	return out
}

func mustBenchVersion(s string) Version {
	v, err := ParseVersion(s)
	if err != nil {
		panic(err)
	}
	return v
}

func mustBenchReq(s string) VersionReq {
	r, err := ParseVersionReq(s)
	if err != nil {
		panic(err)
	}
	return r
}

// --- Version comparison only (pre-parsed) ---------------------------------

func BenchmarkVersionCompare(b *testing.B) {
	v123 := benchVersions[1] // 1.2.3
	v124 := benchVersions[2] // 1.2.4
	pre1 := benchVersions[3] // 1.2.3-alpha.1
	pre2 := mustBenchVersion("1.2.3-alpha.2")
	rc1build := benchVersions[4]  // 2.0.0-rc.1+build.42
	buildSame := benchVersions[7] // 1.2.3+20130313144700
	v200rc1build42 := mustBenchVersion("2.0.0-rc.1+build.42")
	v200rc1build7 := mustBenchVersion("2.0.0-rc.1+build.7")
	v150 := mustBenchVersion("1.5.0")
	v1200 := mustBenchVersion("1.20.0")
	// Allocate a second backing string so Equal compares equal text rather
	// than the identical string headers.
	buildSameOther := mustBenchVersion(string([]byte("1.2.3+20130313144700")))

	cases := []struct {
		name string
		fn   func() int
	}{
		{"DifferentPatch", func() int { return v123.Compare(v124) }},
		{"Equal", func() int { return v123.Compare(v123) }},
		{"BuildTiebreak", func() int { return v123.Compare(buildSame) }},
		{"PreVsRelease", func() int { return pre1.Compare(v123) }},
		{"PreVsPre", func() int { return pre1.Compare(pre2) }},
		{"DifferentMajor", func() int { return v123.Compare(rc1build) }},
		{"BuildTiebreakWithPre", func() int { return v200rc1build42.Compare(v200rc1build7) }},
		{"DifferentMinor", func() int { return v150.Compare(v1200) }},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchInt = tc.fn()
			}
		})
	}

	b.Run("ComparePrecedenceBuildOnly", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchInt = buildSame.ComparePrecedence(v123)
		}
	})
	b.Run("EqualDistinct", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchBool = buildSame.Equal(buildSameOther)
		}
	})
	b.Run("Sort8", func(b *testing.B) {
		buf := make([]Version, len(benchVersions))
		b.ReportAllocs()
		for b.Loop() {
			copy(buf, benchVersions)
			slices.SortFunc(buf, func(x, y Version) int { return x.Compare(y) })
			benchInt = len(buf)
		}
	})
}

// --- Requirement matching only (pre-parsed) -------------------------------

func BenchmarkReqMatches(b *testing.B) {
	exact := mustBenchReq("=1.2.3")
	caret := mustBenchReq("^1.2.3")
	tilde := mustBenchReq("~1.2")
	wildcard := mustBenchReq("1.*")
	star := mustBenchReq("*")
	rangeReq := mustBenchReq(">=1.0.0, <2.0.0")
	compound := mustBenchReq(">=1.2.3-alpha.1, <2.0.0")
	caretPre := mustBenchReq("^1.2.3-alpha.1")

	v123 := benchVersions[1] // 1.2.3
	v124 := benchVersions[2] // 1.2.4
	v123alpha2 := mustBenchVersion("1.2.3-alpha.2")
	rc1 := benchVersions[4] // 2.0.0-rc.1+build.42
	v200 := mustBenchVersion("2.0.0")
	v150rc1 := mustBenchVersion("1.5.0-rc.1")
	multiPre := mustBenchReq(">=1.2.3-alpha.1, <2.0.0-rc.5")
	v200rc4 := mustBenchVersion("2.0.0-rc.4")

	cases := []struct {
		name string
		fn   func() bool
	}{
		{"ExactHit", func() bool { return exact.Matches(v123) }},
		{"CaretHit", func() bool { return caret.Matches(v124) }},
		{"CaretMajorMissRelease", func() bool { return caret.Matches(v200) }},
		{"CaretMajorMissPrerelease", func() bool { return caret.Matches(rc1) }},
		{"TildeHit", func() bool { return tilde.Matches(v124) }},
		{"WildcardHit", func() bool { return wildcard.Matches(v124) }},
		{"StarHitRelease", func() bool { return star.Matches(v124) }},
		{"StarPrereleaseRejected", func() bool { return star.Matches(rc1) }},
		{"SimpleRangeHit", func() bool { return rangeReq.Matches(v124) }},
		{"SimpleRangeMissRelease", func() bool { return rangeReq.Matches(v200) }},
		{"CompoundSameBaseHit", func() bool { return compound.Matches(v123alpha2) }},
		{"CompoundDifferentBaseMiss", func() bool { return compound.Matches(v150rc1) }},
		{"CompoundUpperMiss", func() bool { return compound.Matches(rc1) }},
		{"CaretPreSameBaseHit", func() bool { return caretPre.Matches(v123alpha2) }},
		{"MultiPreComparatorHit", func() bool { return multiPre.Matches(v200rc4) }},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchBool = tc.fn()
			}
		})
	}

	b.Run("OneCompoundAll8", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			hits := 0
			for i := range benchVersions {
				if compound.Matches(benchVersions[i]) {
					hits++
				}
			}
			benchInt = hits
		}
	})

	b.Run("All8ReqsAll8Versions", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			hits := 0
			for i := range benchReqs {
				for j := range benchVersions {
					if benchReqs[i].Matches(benchVersions[j]) {
						hits++
					}
				}
			}
			benchInt = hits
		}
	})
}

// --- Parsing ---------------------------------------------------------------

func BenchmarkParse(b *testing.B) {
	b.Run("VersionSimple", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			v, err := ParseVersion("1.2.3")
			if err != nil {
				b.Fatal(err)
			}
			benchVer = v
		}
	})
	b.Run("VersionPreBuild", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			v, err := ParseVersion("2.0.0-rc.1+build.42")
			if err != nil {
				b.Fatal(err)
			}
			benchVer = v
		}
	})
	for _, text := range benchReqTexts {
		b.Run("Req/"+text, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r, err := ParseVersionReq(text)
				if err != nil {
					b.Fatal(err)
				}
				benchReq = r
			}
		})
	}
	b.Run("Comparator", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			c, err := ParseComparator(">=1.2.3-alpha.1")
			if err != nil {
				b.Fatal(err)
			}
			benchCmp = c
		}
	})
}

// --- Full pipelines --------------------------------------------------------

func BenchmarkPipeline(b *testing.B) {
	v124 := benchVersions[2]

	b.Run("ParseTwoThenCompare", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			a, err := ParseVersion("1.2.3")
			if err != nil {
				b.Fatal(err)
			}
			c, err := ParseVersion("1.2.4")
			if err != nil {
				b.Fatal(err)
			}
			benchInt = a.Compare(c)
		}
	})
	b.Run("ParseThenComparePreparsed", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			a, err := ParseVersion("1.2.3")
			if err != nil {
				b.Fatal(err)
			}
			benchInt = a.Compare(v124)
		}
	})
	b.Run("ParseReqThenMatchPreparsed", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			r, err := ParseVersionReq("^1.2.3")
			if err != nil {
				b.Fatal(err)
			}
			benchBool = r.Matches(v124)
		}
	})
	b.Run("CaretParseBothThenMatch", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			r, err := ParseVersionReq("^1.2.3")
			if err != nil {
				b.Fatal(err)
			}
			v, err := ParseVersion("1.2.4")
			if err != nil {
				b.Fatal(err)
			}
			benchBool = r.Matches(v)
		}
	})
	b.Run("CompoundParseBothThenMatch", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			r, err := ParseVersionReq(">=1.2.3-alpha.1, <2.0.0")
			if err != nil {
				b.Fatal(err)
			}
			v, err := ParseVersion("1.2.3-alpha.2")
			if err != nil {
				b.Fatal(err)
			}
			benchBool = r.Matches(v)
		}
	})
}

func TestBenchmarkFixtures(t *testing.T) {
	// Pin the expected match totals for the shared benchmark fixtures. They
	// are useful sanity checks when changing matching fast paths.
	if got := mustBenchReq(">=1.2.3-alpha.1, <2.0.0").Matches(mustBenchVersion("1.5.0-rc.1")); got {
		t.Fatal("compound requirement must reject different-base prerelease 1.5.0-rc.1")
	}
	if got := mustBenchReq("*").Matches(mustBenchVersion("2.0.0-rc.1+build.42")); got {
		t.Fatal("star must reject prerelease")
	}
	if !mustBenchReq(">=1.2.3-alpha.1, <2.0.0-rc.5").Matches(mustBenchVersion("2.0.0-rc.4")) {
		t.Fatal("multi-prerelease comparator range should match 2.0.0-rc.4")
	}
}
