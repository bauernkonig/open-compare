//go:build wails

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bauernkonig/open-compare/internal/service"
)

func TestAgreementBackendParity(t *testing.T) {
	const original = "qa/edgar-purchase/original.docx"
	const revised = "qa/edgar-purchase/revised.docx"
	for _, path := range []string{original, revised} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}

	cli := filepath.Join(t.TempDir(), "opencompare")
	build := exec.Command("go", "build", "-o", cli, "./cmd/opencompare")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}

	// Count actual input pairs, including when -run filters out a subtest.
	checked := make(map[[3]string]bool)
	for _, engine := range []string{"structural", "text"} {
		for _, direction := range []string{"forward", "reverse"} {
			t.Run(engine+"/"+direction, func(t *testing.T) {
				left, right := original, revised
				if direction == "reverse" {
					left, right = right, left
				}
				dir := t.TempDir()
				cliPath := filepath.Join(dir, "cli.docx")
				desktopPath := filepath.Join(dir, "desktop.docx")
				cmd := exec.Command(cli, "--format=json", "--engine="+engine, "--out", cliPath, left, right)
				out, err := cmd.Output()
				if cmd.ProcessState == nil {
					t.Fatalf("run CLI: %v", err)
				}
				if code := cmd.ProcessState.ExitCode(); code != 1 {
					t.Fatalf("CLI exit %d, want 1 for differences", code)
				}

				app := NewApp()
				rep, err := app.Compare(left, right, engine)
				if err != nil {
					t.Fatalf("Compare: %v", err)
				}
				checkAgreementReport(t, out, rep)
				if rep.Engine != engine {
					t.Fatalf("report.engine: expected %s", engine)
				}
				if !rep.Differ || rep.Left.Path != left || rep.Right.Path != right {
					t.Fatal("expected different documents in the requested input order")
				}
				checkAgreementPreview(t, rep)
				result, err := app.GenerateRedline(rep.PreviewID, desktopPath)
				if err != nil || result.StaleReason != "" {
					t.Fatalf("GenerateRedline: stale=%t, err=%v", result.StaleReason != "", err)
				}
				checkAgreementPackages(t, cliPath, desktopPath)
				checked[[3]string{rep.Engine, rep.Left.Path, rep.Right.Path}] = true
			})
		}
	}
	if !t.Failed() && len(checked) != 4 {
		t.Fatalf("checked %d distinct cases, want structural and text in both directions", len(checked))
	}
}

func checkAgreementReport(t *testing.T, out []byte, rep service.Report) {
	t.Helper()
	decode := func(data []byte) map[string]any {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		var fields map[string]any
		if err := dec.Decode(&fields); err != nil || dec.Decode(new(any)) != io.EOF {
			t.Fatal("expected one JSON report")
		}
		return fields
	}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	cli, desktop := decode(out), decode(data)
	if cli["version"] != json.Number("1") {
		t.Fatal("expected CLI report.version 1")
	}
	delete(cli, "version")
	// Check desktop state separately. Removing keys on their own side only
	// also catches accidental leaks across the reporting boundary.
	for _, key := range []string{"previewId", "redlineError", "redline"} {
		if _, ok := desktop[key]; !ok {
			t.Fatalf("missing desktop report.%s", key)
		}
		delete(desktop, key)
	}
	if path := reportMismatch("report", cli, desktop); path != "" {
		t.Fatalf("CLI and desktop differ at %s", path)
	}
}

// Compare every key, including missing vs zero values, and retain array order.
// Return a deterministic field path without printing either document.
func reportMismatch(path string, cli, desktop any) string {
	switch a := cli.(type) {
	case map[string]any:
		b, ok := desktop.(map[string]any)
		if !ok {
			return path
		}
		keys := append(slices.Collect(maps.Keys(a)), slices.Collect(maps.Keys(b))...)
		slices.Sort(keys)
		for _, key := range slices.Compact(keys) {
			x, inCLI := a[key]
			y, inDesktop := b[key]
			field := path + "." + key
			if !inCLI || !inDesktop {
				return field
			}
			if diff := reportMismatch(field, x, y); diff != "" {
				return diff
			}
		}
	case []any:
		b, ok := desktop.([]any)
		if !ok {
			return path
		}
		for i := range min(len(a), len(b)) {
			if diff := reportMismatch(fmt.Sprintf("%s[%d]", path, i), a[i], b[i]); diff != "" {
				return diff
			}
		}
		if len(a) != len(b) {
			return path + " length"
		}
	default:
		if cli != desktop {
			return path
		}
	}
	return ""
}

func checkAgreementPreview(t *testing.T, rep service.Report) {
	t.Helper()
	if rep.PreviewID == "" || rep.RedlineError != "" {
		t.Fatal("missing preview ID or export blocked")
	}
	if len(rep.Redline) != 308 || len(rep.Changes) != 308 {
		t.Fatalf("got %d preview blocks and %d changes, want 308 each", len(rep.Redline), len(rep.Changes))
	}

	// Each move in this fixture spans one complete paragraph on each side.
	type move struct {
		left, right int
		text        string
	}
	from, to := make(map[int]move), make(map[int]move)
	for i, c := range rep.Changes {
		p := rep.Redline[i]
		table := c.LeftKind == "table" || c.RightKind == "table"
		if p.LeftIndex != c.LeftIndex || p.RightIndex != c.RightIndex || p.Table != table {
			t.Fatalf("preview block %d: indexes or block type differ from report", i)
		}
		moveID := 0
		for _, m := range c.MovedFrom {
			_, duplicate := from[m.ID]
			if c.Kind != "delete" || m.ID <= 0 || duplicate || moveID != 0 || m.Start != 0 || m.End != len(c.LeftText) {
				t.Fatalf("changes[%d].movedFrom: invalid source for move %d", i, m.ID)
			}
			from[m.ID] = move{c.LeftIndex, m.OtherBlock, c.LeftText}
			moveID = m.ID
		}
		for _, m := range c.MovedTo {
			_, duplicate := to[m.ID]
			if c.Kind != "insert" || m.ID <= 0 || duplicate || moveID != 0 || m.Start != 0 || m.End != len(c.RightText) {
				t.Fatalf("changes[%d].movedTo: invalid destination for move %d", i, m.ID)
			}
			to[m.ID] = move{m.OtherBlock, c.RightIndex, c.RightText}
			moveID = m.ID
		}

		var left, right strings.Builder
		for j, r := range p.Runs {
			if r.MoveID != moveID {
				t.Fatalf("preview block %d run %d: move ID %d, want %d", i, j, r.MoveID, moveID)
			}
			switch r.Kind {
			case "keep":
				left.WriteString(r.Text)
				right.WriteString(r.Text)
			case "delete":
				left.WriteString(r.Text)
			case "insert":
				right.WriteString(r.Text)
			default:
				t.Fatalf("preview block %d run %d: unknown kind", i, j)
			}
		}
		wantRight := c.RightText
		if rep.Engine == "text" && c.Kind == "keep" {
			wantRight = c.LeftText // Text mode retains ignored case and spacing.
		}
		if left.String() != c.LeftText {
			t.Fatalf("preview block %d: original reading differs from report", i)
		}
		if right.String() != wantRight {
			t.Fatalf("preview block %d: revised reading differs from report", i)
		}
	}
	if rep.Stats.Moves != 6 || len(from) != 6 || len(to) != 6 {
		t.Fatalf("want six moves, got %d reported, %d sources and %d destinations", rep.Stats.Moves, len(from), len(to))
	}
	for _, id := range slices.Sorted(maps.Keys(from)) {
		if dest, ok := to[id]; !ok || dest != from[id] {
			t.Fatalf("move %d: endpoints do not pair", id)
		}
	}
}

func checkAgreementPackages(t *testing.T, cli, desktop string) {
	t.Helper()
	open := func(path string) []*zip.File {
		z, err := zip.OpenReader(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { z.Close() })
		return z.File
	}
	a, b := open(cli), open(desktop)
	if len(a) != 19 || len(b) != 19 {
		t.Fatalf("ZIP entries: CLI %d, desktop %d, want 19 each", len(a), len(b))
	}
	seen := make(map[string]bool)
	for i, f := range a {
		if f.Name != b[i].Name || seen[f.Name] {
			t.Fatalf("ZIP entry %d: mismatched or duplicate part, CLI %q, desktop %q", i, f.Name, b[i].Name)
		}
		seen[f.Name] = true
		x, y := agreementPart(t, f), agreementPart(t, b[i])
		if !bytes.Equal(x, y) {
			at := 0
			for at < min(len(x), len(y)) && x[at] == y[at] {
				at++
			}
			t.Fatalf("%s: first differing byte at offset %d", f.Name, at)
		}
	}
	if !seen["word/document.xml"] {
		t.Fatal("missing word/document.xml")
	}
}

// Match only the renderer's revision tags and author in the clean agreement.
// Retain the original bytes (including IDs and attribute order) around dates.
var agreementRevisionDate = regexp.MustCompile(
	`(<w:(?:ins|del|moveFrom|moveTo|moveFromRangeStart|moveToRangeStart|pPrChange|tcPrChange|trPrChange)` +
		` w:id="[0-9]+" w:author="doc_compare" w:date=")\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z"`)

func agreementPart(t *testing.T, f *zip.File) []byte {
	t.Helper()
	r, err := f.Open()
	if err != nil {
		t.Fatalf("open %s: %v", f.Name, err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read %s: %v", f.Name, err)
	}
	if f.Name == "word/document.xml" {
		data = agreementRevisionDate.ReplaceAll(data, []byte(`${1}0000-00-00T00:00:00Z"`))
	}
	return data
}
