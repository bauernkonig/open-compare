package service

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/bauernkonig/open-compare/internal/extract"
)

func previewFiles(t *testing.T) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	copyFile := func(name string) string {
		data, err := os.ReadFile(fixture(t, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return copyFile("original.docx"), copyFile("modified.docx"), filepath.Join(dir, "redline.docx")
}

func TestPreviewBindsExport(t *testing.T) {
	var s PreviewSession
	left, right, out := previewFiles(t)
	if err := s.Export("", out); !errors.Is(err, ErrStalePreview) {
		t.Fatal("export without preview", err)
	}
	rep, err := s.Compare(left, right, "structural")
	if err != nil || rep.PreviewID == "" || rep.RedlineError != "" {
		t.Fatalf("invalid preview %v %v", rep, err)
	}
	if err := s.Export(rep.PreviewID, right); err == nil {
		t.Fatal("overwrote input")
	}
	for range 2 {
		if err := s.Export(rep.PreviewID, out); err != nil {
			t.Fatal(err)
		}
		got, err := extract.Extract(out)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Blocks) != rep.Right.Blocks {
			t.Fatal("block count differs")
		}
		for _, ch := range rep.Changes {
			if ch.RightIndex >= 0 && got.Blocks[ch.RightIndex].Text != ch.RightText {
				t.Fatal("export does not match preview", ch)
			}
		}
	}
	next, err := s.Compare(left, right, "text")
	if err != nil || next.PreviewID == rep.PreviewID {
		t.Fatal("preview wasn't replaced", err)
	}
	if err := s.Export(rep.PreviewID, out); !errors.Is(err, ErrStalePreview) {
		t.Fatal("superseded preview", err)
	}
	s.Discard(rep.PreviewID)
	if err := s.Export(next.PreviewID, out); err != nil {
		t.Fatal("stale discard affected newer preview", err)
	}
	s.Discard(next.PreviewID)
	if err := s.Export(next.PreviewID, out); !errors.Is(err, ErrStalePreview) {
		t.Fatal("discarded preview", err)
	}
}

func TestPreviewRejectsChangedSources(t *testing.T) {
	for _, side := range []string{"left", "right", "missing"} {
		t.Run(side, func(t *testing.T) {
			var s PreviewSession
			left, right, out := previewFiles(t)
			rep, err := s.Compare(left, right, "structural")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(out, []byte("previous output"), 0600); err != nil {
				t.Fatal(err)
			}
			path := left
			if side == "right" {
				path = right
			}
			if side == "missing" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else {
				// Same length and timestamp. A metadata check would miss this.
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				data[10] ^= 1
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Export(rep.PreviewID, out); !errors.Is(err, ErrStalePreview) || !strings.Contains(err.Error(), path) {
				t.Fatalf("stale %s not reported: %v", side, err)
			}
			if prev, err := os.ReadFile(out); err != nil || string(prev) != "previous output" {
				t.Fatal("stale export changed destination")
			}
		})
	}
}

func TestPreviewInvalidation(t *testing.T) {
	left, right, out := previewFiles(t)
	var s PreviewSession
	rep, err := s.Compare(left, right, "text")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Compare(left, right, "bad-engine"); err == nil {
		t.Fatal("expected failure")
	}
	if err := s.Export(rep.PreviewID, out); !errors.Is(err, ErrStalePreview) {
		t.Fatal("failed comparison left active preview", err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			rep, err := s.Compare(left, right, "structural")
			if err != nil {
				t.Error(err)
				return
			}
			if err := s.Export(rep.PreviewID, out); err != nil && !errors.Is(err, ErrStalePreview) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func TestPreviewUsesReviewedEngine(t *testing.T) {
	left := fixture(t, "original.docx")
	right := fixture(t, "format-only.docx")
	var session PreviewSession
	for _, engine := range []string{"structural", "text"} {
		rep, err := session.Compare(left, right, engine)
		if err != nil || rep.Differ != (engine == "structural") {
			t.Fatalf("%s: %+v, %v", engine, rep, err)
		}
		out := filepath.Join(t.TempDir(), "redline.docx")
		if err := session.Export(rep.PreviewID, out); err != nil {
			t.Fatal(err)
		}
		want := left
		if rep.Differ {
			want = right
		}
		// Verify the actual run formatting even for a text-only preview.
		cs, _, err := Compare(out, want, "structural")
		if err != nil || cs.Stats.Kept != rep.Right.Blocks {
			t.Fatalf("wrong exported formatting for %s: %v, %v", engine, cs, err)
		}
	}
}

func TestPreviewCrossFormat(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	left, _, out := previewFiles(t)
	pdf := samplePDF(t, textPage)
	var s PreviewSession
	rep, err := s.Compare(left, pdf, "structural")
	if err != nil || rep.Engine != "text" || rep.RedlineError != "" {
		t.Fatalf("unexpected PDF preview: %+v %v", rep, err)
	}
	// Export must use the reviewed changes even if Poppler is no longer available.
	t.Run("no re-extraction", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if err := s.Export(rep.PreviewID, out); err != nil {
			t.Fatal(err)
		}
	})
	other, err := s.Compare(pdf, left, "structural")
	if err != nil || other.RedlineError == "" {
		t.Fatalf("expected DOCX-only restriction: %+v %v", other, err)
	}
	if err := s.Export(rep.PreviewID, out); !errors.Is(err, ErrStalePreview) {
		t.Fatal("blocked comparison retained previous export", err)
	}
}
