package sources

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOpencodeDiffFileWithABOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ses_bom0000000000000000000001.json")
	body := append([]byte{0xEF, 0xBB, 0xBF}, []byte(opencodeDiffFixture)...)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}

	sessions, err := ParseOpencodeDiff(path)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("parsed %d sessions, err %v", len(sessions), err)
	}
}

func TestOpencodeDiffKeepsHunkLinesThatLookLikeFileHeaders(t *testing.T) {
	patch := "--- a/db/cleanup.sql\n+++ b/db/cleanup.sql\n" +
		"@@ -1,3 +1,3 @@\n" +
		"--- drop the old view before the rename\n" +
		"-DROP VIEW legacy_orders;\n" +
		"+++retries_for_cleanup_job;\n" +
		"+DROP VIEW IF EXISTS legacy_orders;\n" +
		" COMMIT;\n"

	spans := unifiedDiffSpans("db/cleanup.sql", patch)
	wantSpan := "db/cleanup.sql\n-- drop the old view before the rename\nDROP VIEW legacy_orders;"
	if !slices.Equal(spans, []string{wantSpan}) {
		t.Errorf("spans = %q, want [%q]", spans, wantSpan)
	}
	if added := addedLinesOfUnifiedDiff(patch); added != "++retries_for_cleanup_job;\nDROP VIEW IF EXISTS legacy_orders;" {
		t.Errorf("added = %q", added)
	}
}

func TestOpencodeDiffSkipsFileHeadersBetweenHunks(t *testing.T) {
	patch := "--- a/one.go\n+++ b/one.go\n" +
		"@@ -1 +1 @@\n-oldFunctionName()\n+newFunctionName()\n" +
		"--- a/two.go\n+++ b/two.go\n" +
		"@@ -5 +5 @@\n-otherOldCall()\n+otherNewCall()\n"

	spans := unifiedDiffSpans("f", patch)
	wantSpans := []string{"f\noldFunctionName()", "f\notherOldCall()"}
	if !slices.Equal(spans, wantSpans) {
		t.Errorf("spans = %q, want %q", spans, wantSpans)
	}
	if added := addedLinesOfUnifiedDiff(patch); added != "newFunctionName()\notherNewCall()" {
		t.Errorf("added = %q", added)
	}
}

func TestOpencodeDiffReadsACRLFPatchLikeLF(t *testing.T) {
	lf := "--- a/q.sql\n+++ b/q.sql\n@@ -1,2 +1,2 @@\n" +
		"--- drop the old view first\n" +
		"-DROP VIEW legacy_orders;\n" +
		"+++retries_for_cleanup_job;\n" +
		"+DROP VIEW IF EXISTS legacy_orders;\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")

	if got, want := unifiedDiffSpans("q.sql", crlf), unifiedDiffSpans("q.sql", lf); !slices.Equal(got, want) {
		t.Errorf("CRLF spans = %q, want LF spans %q", got, want)
	}
	lfAdded, crlfAdded := addedLinesOfUnifiedDiff(lf), addedLinesOfUnifiedDiff(crlf)
	if crlfAdded != lfAdded {
		t.Errorf("CRLF added lines = %q, want LF lines %q", crlfAdded, lfAdded)
	}
	if got, want := WroteRecord("q.sql", crlfAdded), WroteRecord("q.sql", lfAdded); got == "" || got != want {
		t.Errorf("CRLF wrote record = %q, want LF record %q", got, want)
	}
}

func TestOpencodeDiffUsesLegacyHeaderHandlingForMalformedHunks(t *testing.T) {
	patch := "@@ malformed header @@\n--- a/x.go\n-removedLineHere()\n+++ b/x.go\n+addedLineHere()\n"
	if got, want := unifiedDiffSpans("x.go", patch), []string{"x.go\nremovedLineHere()"}; !slices.Equal(got, want) {
		t.Errorf("spans = %q, want %q", got, want)
	}
	if got := addedLinesOfUnifiedDiff(patch); got != "addedLineHere()" {
		t.Errorf("added lines = %q", got)
	}
}

func FuzzParseOpencodeDiff(f *testing.F) {
	patch := "--- a/fuzz.go\n+++ b/fuzz.go\n@@ -1,2 +1,2 @@\n-old line\n+new line\n"
	f.Add(patch, false)
	f.Add(patch, true)
	f.Add("", false)
	f.Add("@@ -1,999999999999999999999 +1,-3 @@\n-a\n+b\n", false)

	f.Fuzz(func(t *testing.T, patch string, withBOM bool) {
		_ = addedLinesOfUnifiedDiff(patch)
		_ = unifiedDiffSpans("fuzz.go", patch)

		body, err := json.Marshal([]opencodeDiffEntry{{
			File:      "fuzz.go",
			Status:    "modified",
			Additions: 1,
			Deletions: 1,
			Patch:     patch,
		}})
		if err != nil {
			t.Fatal(err)
		}
		if withBOM {
			body = append([]byte{0xEF, 0xBB, 0xBF}, body...)
		}

		path := filepath.Join(t.TempDir(), "ses_fuzz.json")
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
		sessions, err := ParseOpencodeDiff(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, session := range sessions {
			if session.ID != "ses_fuzz" || session.Harness != "opencode" {
				t.Fatalf("unexpected parsed session: %+v", session)
			}
		}
	})
}
