package jsonparser

import (
	"strings"
	"testing"
)

// Verifies: SYS-REQ-114
func TestParsePathHintClampPreservesResults(t *testing.T) {
	for _, n := range []int{1, 2, 511, 512, 513, 2600} {
		keys := make([]string, n)
		for i := range keys {
			keys[i] = "k"
		}
		path := strings.Join(keys, ".")

		got, err := ParsePath(path)
		if err != nil {
			t.Fatalf("n=%d: unexpected error: %v", n, err)
		}
		if len(got) != n {
			t.Fatalf("n=%d: got %d components, want %d", n, len(got), n)
		}
		for i, c := range got {
			if c != "k" {
				t.Fatalf("n=%d idx=%d: got %q, want \"k\"", n, i, c)
			}
		}
	}

	// Long runs of bracket components must still parse.
	var sb strings.Builder
	sb.WriteString("a")
	for i := 0; i < 1500; i++ {
		sb.WriteString("[0]")
	}
	if got, err := ParsePath(sb.String()); err != nil {
		t.Fatalf("bracket path: %v", err)
	} else if len(got) != 1501 {
		t.Fatalf("bracket path: got %d components, want 1501", len(got))
	}

	// Malformed paths must still be rejected.
	for _, bad := range []string{"", ".", "..", ".a", "a..b", "a[", "a]"} {
		if _, err := ParsePath(bad); err == nil {
			t.Errorf("ParsePath(%q): expected an error", bad)
		}
	}
}

// Verifies: SYS-REQ-114
func TestParsePathHintDoesNotRegressDeepPaths(t *testing.T) {
	const n = 2000
	path := strings.Repeat("k.", n-1) + "k"

	// A fixed ceiling forces append to grow the result for a valid path.
	// Check the reservation directly, since coverage probes can allocate.
	if hint := pathHintCap(n, len(path)); hint != n {
		t.Fatalf("reserved %d slots for %d keys", hint, n)
	}
	got, err := ParsePath(path)
	if err != nil || len(got) != n || cap(got) != n {
		t.Fatalf("ParsePath: len=%d cap=%d err=%v, want len=cap=%d and no error", len(got), cap(got), err, n)
	}
}

// Verifies: SYS-REQ-114
func BenchmarkParsePathDeepKeys(b *testing.B) {
	path := strings.Repeat("k.", 1999) + "k"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParsePath(path); err != nil {
			b.Fatal(err)
		}
	}
}

// Verifies: SYS-REQ-114
func TestParsePathHintClampsSeparatorRun(t *testing.T) {
	dots := strings.Repeat(".", 100000)
	if _, err := ParsePath(dots); err == nil {
		t.Fatal("accepted an empty path component")
	}

	// Quoting makes the same run a valid key and exposes the reserved
	// capacity without relying on the size of a string header or timing.
	path := `"` + dots + `"`
	parts, err := ParsePath(path)
	if err != nil || len(parts) != 1 || parts[0] != dots {
		t.Fatalf("quoted dots: got %d components, err=%v", len(parts), err)
	}
	if cap(parts) > len(path)/2+1 {
		t.Fatalf("reserved %d components for a %d-byte path", cap(parts), len(path))
	}
}

// Verifies: SYS-REQ-114
func BenchmarkParsePathSeparatorRun(b *testing.B) {
	path := strings.Repeat(".", 100000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ParsePath(path)
	}
}
