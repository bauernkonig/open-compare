// Package service shares comparison and redline generation between
// the CLI and desktop app. The GUI also keeps a single reviewed preview.
package service

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/extract"
	"github.com/bauernkonig/open-compare/internal/model"
	"github.com/bauernkonig/open-compare/internal/render"
	"github.com/bauernkonig/open-compare/internal/report"
)

// ErrUnknownEngine marks a bad engine name, so the CLI can map it to
// exit code 2 (usage). Input and output failures use exit code 3.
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
// Return the strategy actually used, including cross-format fallback.
func Compare(leftPath, rightPath, engineName string) (*model.ChangeSet, diff.Strategy, error) {
	return compareWith(leftPath, rightPath, engineName, extract.Extract)
}

func compareWith(leftPath, rightPath, engineName string, read func(string) (*model.Document, error)) (*model.ChangeSet, diff.Strategy, error) {
	strategies := diff.Strategies()
	strategy, ok := strategies[engineName]
	if !ok {
		return nil, nil, fmt.Errorf("%w %q (available: structural, text)", ErrUnknownEngine, engineName)
	}

	left, err := read(leftPath)
	if err != nil {
		return nil, nil, err
	}
	right, err := read(rightPath)
	if err != nil {
		return nil, nil, err
	}
	// Reports only describe body blocks. Refuse an incomplete comparison
	// before either interface can publish a report or plan a redline.
	if left.Format == "docx" && right.Format == "docx" {
		for _, doc := range []*model.Document{left, right} {
			if doc.WordStoryError != nil {
				return nil, nil, fmt.Errorf("unsupported Word comparison: %w", doc.WordStoryError)
			}
		}
		for _, kind := range []string{"header", "footer", "footnote", "endnote"} {
			if !slices.Equal(left.WordStories[kind], right.WordStories[kind]) {
				return nil, nil, fmt.Errorf("unsupported Word comparison: %s text differs outside the document body", kind)
			}
		}
	}
	cs := diff.Compare(left, right, strategy)
	return cs, strategies[cs.Engine], nil
}

// GenerateRedline compares the two documents and writes a tracked-changes
// .docx derived from the verified original Word package.
func GenerateRedline(leftPath, rightPath, engineName, outPath string) error {
	_, export, err := CompareForExport(leftPath, rightPath, engineName)
	if err != nil {
		return err
	}
	return export(outPath)
}

// Report attaches the desktop export state to the shared comparison.
type Report struct {
	PreviewID    string                    `json:"previewId"`
	RedlineError string                    `json:"redlineError"`
	Left         report.DocumentInfo       `json:"left"`
	Right        report.DocumentInfo       `json:"right"`
	Engine       string                    `json:"engine"`
	Differ       bool                      `json:"differ"`
	Stats        report.Stats              `json:"stats"`
	Changes      []report.Change           `json:"changes"`
	Redline      []render.PreviewParagraph `json:"redline"`
}

// ToReport converts a ChangeSet into the GUI-facing Report.
func ToReport(cs *model.ChangeSet, engine string) Report {
	// Wails v2 needs explicit fields to generate typed bindings for
	// cross-package structs. Embedding report.Data produces missing types.
	d := report.From(cs, engine)
	return Report{Left: d.Left, Right: d.Right, Engine: d.Engine, Differ: d.Differ, Stats: d.Stats, Changes: d.Changes}
}
