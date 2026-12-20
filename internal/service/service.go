// Package service is the shared orchestration layer used by both the CLI
// (cmd/opencompare) and the Wails GUI bindings (gui). It owns the
// extract -> diff -> render sequence so the GUI stays a thin shell over
// internal/{extract,diff,render,report} and the CLI keeps its exact
// behaviour.
//
// Errors are returned unwrapped from the underlying packages, so callers
// surface the original Go error text (e.g. extract.ErrNotImplemented,
// "pdftotext not found in PATH", render's non-.docx error) instead of
// swallowing or rewording them. The only error minted here is the
// unknown-engine error, worded exactly as the CLI printed it before the
// extraction.
//
// The package is CGO-free and stdlib-only (via internal/*), so it stays
// in the `go build ./...` / CGO_ENABLED=0 matrix. Only the Wails binding
// layer that consumes it needs CGO.
package service

import (
	"errors"
	"fmt"
	"sort"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/model"
	"github.com/bauernkonig/open-compare/internal/render"
)

// ErrUnknownEngine marks a bad engine name, so the CLI can map it to
// exit code 2 (usage) while extraction failures stay exit code 1.
var ErrUnknownEngine = errors.New("unknown engine")

// Engines returns the available diff engine names, sorted.
func Engines() []string {
	names := make([]string, 0, len(diff.Strategies()))
	for name := range diff.Strategies() {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Compare extracts both documents and diffs them with the named engine.
// The returned strategy is the one requested (cross-format matching
// falls back to text equality inside diff.Compare, as before).
func Compare(leftPath, rightPath, engineName string) (*model.ChangeSet, diff.Strategy, error) {
	strategies := diff.Strategies()
	strategy, ok := strategies[engineName]
	if !ok {
		return nil, nil, fmt.Errorf("%w %q (available: structural, text)", ErrUnknownEngine, engineName)
	}

	left, err := extract.Extract(leftPath)
	if err != nil {
		return nil, nil, err
	}
	right, err := extract.Extract(rightPath)
	if err != nil {
		return nil, nil, err
	}
	return diff.Compare(left, right, strategy), strategy, nil
}

// GenerateRedline compares the two documents and writes a tracked-changes
// .docx derived from the left document. The left document must be .docx;
// render.TrackedChanges errors otherwise and that error is surfaced as-is.
func GenerateRedline(leftPath, rightPath, engineName, outPath string) error {
	cs, _, err := Compare(leftPath, rightPath, engineName)
	if err != nil {
		return err
	}
	return render.TrackedChanges(cs.Left, cs, outPath)
}

// DocumentInfo identifies one side of a comparison for the GUI.
type DocumentInfo struct {
	Path   string `json:"path"`
	Format string `json:"format"`
	Blocks int    `json:"blocks"`
}

// Stats mirrors model.Stats in a JSON-friendly form for the GUI.
type Stats struct {
	Kept        int     `json:"kept"`
	Inserted    int     `json:"inserted"`
	Deleted     int     `json:"deleted"`
	Modified    int     `json:"modified"`
	LeftBlocks  int     `json:"leftBlocks"`
	RightBlocks int     `json:"rightBlocks"`
	Similarity  float64 `json:"similarity"`
}

// Change is one op in a comparison, with block texts resolved so the
// frontend never has to index into the documents. Kind is one of
// "keep", "insert", "delete", "modify". LeftIndex/RightIndex are -1
// when not applicable. LeftText/RightText are empty when not applicable.
type Change struct {
	Kind       string  `json:"kind"`
	LeftIndex  int     `json:"leftIndex"`
	RightIndex int     `json:"rightIndex"`
	Similarity float64 `json:"similarity"`
	LeftKind   string  `json:"leftKind"`
	RightKind  string  `json:"rightKind"`
	LeftText   string  `json:"leftText"`
	RightText  string  `json:"rightText"`
}

// Report is the GUI-facing view of a ChangeSet. It carries every op
// (including keeps) so the frontend can hide or show kept blocks with a
// toggle; it is deliberately independent of report.Text so a future
// Phase 2 JSON report can replace this shape without touching the
// binding layer. The frontend renders document text as text nodes only.
type Report struct {
	Left    DocumentInfo `json:"left"`
	Right   DocumentInfo `json:"right"`
	Engine  string       `json:"engine"`
	Differ  bool         `json:"differ"`
	Stats   Stats        `json:"stats"`
	Changes []Change     `json:"changes"`
}

// ToReport converts a ChangeSet into the GUI-facing Report.
func ToReport(cs *model.ChangeSet, engine string) Report {
	rep := Report{
		Left:   DocumentInfo{Path: cs.Left.Path, Format: cs.Left.Format, Blocks: len(cs.Left.Blocks)},
		Right:  DocumentInfo{Path: cs.Right.Path, Format: cs.Right.Format, Blocks: len(cs.Right.Blocks)},
		Engine: engine,
		Stats: Stats{
			Kept:        cs.Stats.Kept,
			Inserted:    cs.Stats.Inserted,
			Deleted:     cs.Stats.Deleted,
			Modified:    cs.Stats.Modified,
			LeftBlocks:  cs.Stats.LeftBlocks,
			RightBlocks: cs.Stats.RightBlocks,
			Similarity:  cs.Stats.Similarity,
		},
		Changes: make([]Change, 0, len(cs.Ops)),
	}
	for _, op := range cs.Ops {
		ch := Change{
			Kind:       op.Kind.String(),
			LeftIndex:  op.Left,
			RightIndex: op.Right,
			Similarity: op.Similarity,
		}
		if op.Left >= 0 {
			ch.LeftKind = blockKindLabel(cs.Left.Blocks[op.Left].Kind)
			ch.LeftText = cs.Left.Blocks[op.Left].Text
		}
		if op.Right >= 0 {
			ch.RightKind = blockKindLabel(cs.Right.Blocks[op.Right].Kind)
			ch.RightText = cs.Right.Blocks[op.Right].Text
		}
		if op.Kind != model.OpKeep {
			rep.Differ = true
		}
		rep.Changes = append(rep.Changes, ch)
	}
	return rep
}

// blockKindLabel mirrors report.kindLabel (unexported there) for DTOs.
func blockKindLabel(k model.BlockKind) string {
	switch k {
	case model.BlockParagraph:
		return "paragraph"
	case model.BlockTable:
		return "table"
	default:
		return "block"
	}
}
