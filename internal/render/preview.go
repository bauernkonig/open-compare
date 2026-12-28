package render

import (
	"strconv"
	"strings"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
)

// A Redline keeps the reviewed edit script for modified paragraphs.
// Word and the desktop view consume the same spans. CLI exports can
// compute them one paragraph at a time without retaining a preview.
type Redline struct {
	cs              *model.ChangeSet
	ops             []model.Op
	edits           map[*model.Block][]region
	movedParagraphs map[*model.Block]*model.Block // revised paragraph -> original layout
}

// A region ends at an inline marker or the paragraph end. The visible
// contents of fields and controls stay inside their original wrappers.
type region struct {
	content []span
	inside  []span
}

func visibleRuns(b model.Block) []model.Run {
	// Unsupported table layouts are text-only. They can still
	// appear in the document view when Word export is unavailable.
	if len(b.Runs) == 0 && b.Text != "" {
		return []model.Run{{Text: b.Text}}
	}
	return b.Runs
}

func (plan *Redline) paragraphRegions(left, right model.Block) []region {
	regionSpans := func(a, b []model.Run) []span {
		spans, inherit := alignRuns(a, b, plan.cs.Engine == "text")
		formatSpans(spans, a, inherit)
		return spans
	}
	if checkInline(left, right) != nil {
		// Preview text even for a change CheckRedline refuses to export.
		return []region{{content: regionSpans(visibleRuns(left), visibleRuns(right))}}
	}
	regions := make([]region, 0, len(left.Inline)+1)
	li, ri := 0, 0
	for i, a := range left.Inline {
		b := right.Inline[i]
		reg := region{content: regionSpans(left.Runs[li:a.At], right.Runs[ri:b.At])}
		li, ri = a.At, b.At
		// Text controls have explicit start/end markers. Only a
		// simple field consumes its complete result in one step.
		if a.Kind == "fldSimple" {
			li += a.Count
			ri += b.Count
			reg.inside = regionSpans(left.Runs[a.At:li], right.Runs[b.At:ri])
		}
		regions = append(regions, reg)
	}
	return append(regions, region{content: regionSpans(visibleRuns(left)[li:], visibleRuns(right)[ri:])})
}

// PreviewRun exposes only text and display attributes. Relationship
// targets and raw Word XML never become markup in the web view.
type PreviewRun struct {
	MoveID    int          `json:"moveId,omitempty"`
	Grid      *PreviewGrid `json:"grid,omitempty"`
	Separator string       `json:"separator,omitempty"`
	Kind      string       `json:"kind"`
	Text      string       `json:"text"`
	Bold      bool         `json:"bold,omitempty"`
	Italic    bool         `json:"italic,omitempty"`
	Underline bool         `json:"underline,omitempty"`
	Strike    bool         `json:"strike,omitempty"`
	Font      string       `json:"font,omitempty"`
	Size      float64      `json:"size,omitempty"` // points
	Color     string       `json:"color,omitempty"`
}

type PreviewMerge struct {
	Row        int `json:"row"`
	Column     int `json:"column"`
	ColumnSpan int `json:"columnSpan"`
	RowSpan    int `json:"rowSpan"`
}

// A tableStart run opens a new grid with its own row and merge indexes.
// Zero-width markers leave both text readings and search offsets intact.
type PreviewGrid struct {
	RowKinds []string       `json:"rowKinds"`
	Merges   []PreviewMerge `json:"merges,omitempty"`
}

type PreviewParagraph struct {
	Layout      *PreviewLayout `json:"layout,omitempty"`
	Merges      []PreviewMerge `json:"merges,omitempty"`
	RowKinds    []string       `json:"rowKinds,omitempty"`
	Table       bool           `json:"table,omitempty"`
	LeftIndex   int            `json:"leftIndex"`
	RightIndex  int            `json:"rightIndex"`
	Style       string         `json:"style"`
	StyleChange string         `json:"styleChange"`
	Break       string         `json:"break"`
	Runs        []PreviewRun   `json:"runs"`
}

// Direct paragraph measurements are in twentieths of a point in Word.
// The preview uses points, leaving inherited values to its style sheet.
type PreviewLayout struct {
	Align     string  `json:"align,omitempty"`
	Left      float64 `json:"left,omitempty"`
	Right     float64 `json:"right,omitempty"`
	FirstLine float64 `json:"firstLine,omitempty"`
	Before    float64 `json:"before,omitempty"`
	After     float64 `json:"after,omitempty"`
}

func previewLayout(b *model.Block) *PreviewLayout {
	var layout PreviewLayout
	for _, group := range b.Properties {
		for _, prop := range group.Children {
			for _, a := range prop.Attrs {
				n, _ := strconv.Atoi(a.Value)
				points := float64(n) / 20
				switch prop.Name + "." + a.Name.Local {
				case "jc.val":
					switch a.Value {
					case "both", "distribute":
						layout.Align = "justify"
					case "left", "right", "start", "end", "center":
						layout.Align = a.Value
					}
				case "ind.left", "ind.start":
					layout.Left = points
				case "ind.right", "ind.end":
					layout.Right = points
				case "ind.firstLine":
					layout.FirstLine = points
				case "ind.hanging":
					layout.FirstLine = -points
				case "spacing.before":
					layout.Before = points
				case "spacing.after":
					layout.After = points
				}
			}
		}
	}
	if layout == (PreviewLayout{}) {
		return nil
	}
	return &layout
}

func (p *PreviewParagraph) appendSpans(spans []span) {
	for _, sp := range spans {
		kind := [...]string{spanKeep: "keep", spanDel: "delete", spanIns: "insert"}[sp.kind]
		for _, r := range sp.runs {
			if r.Text != "" {
				size, _ := strconv.Atoi(r.Size)
				p.Runs = append(p.Runs, PreviewRun{Kind: kind, MoveID: sp.moveID, Text: r.Text, Bold: r.Bold,
					Italic: r.Italic, Underline: r.Underline, Strike: r.Strike,
					Font: r.Font, Size: float64(size) / 2, Color: r.Color})
			}
		}
	}
}

// Preview uses Word's paragraph order, including the shared final
// paragraph for a trailing deletion and insertion. Each original and
// revised index still points to exactly one rendered paragraph.
func Preview(cs *model.ChangeSet) (*Redline, []PreviewParagraph) {
	plan := newRedline(cs)
	paragraphs := make([]PreviewParagraph, 0, len(plan.ops))
	marks := paragraphBreaks(plan.ops)
	for i, op := range plan.ops {
		p := PreviewParagraph{LeftIndex: op.Left, RightIndex: op.Right, Runs: []PreviewRun{}}
		var left, right *model.Block
		if op.Left >= 0 {
			left = &cs.Left.Blocks[op.Left]
		}
		if op.Right >= 0 {
			right = &cs.Right.Blocks[op.Right]
		}
		src := left
		if src == nil {
			src = right
		}
		if moved := plan.movedParagraphs[right]; moved != nil {
			src = moved
		}
		if src.Table != nil {
			p.Table = true
			var grid PreviewGrid
			p.StyleChange = plan.previewTable(&p, &grid, op.Rows, left, right)
			p.RowKinds, p.Merges = grid.RowKinds, grid.Merges
		} else {
			p.Style = src.Style
			p.Layout = previewLayout(src)
			p.StyleChange = plan.appendParagraph(&p, op.Kind, left, right)
			if p.StyleChange != "" {
				p.Style = plan.paragraphStyle(left, right)
			}
			if src.Kind == model.BlockParagraph {
				p.Break = marks[i]
			}
		}
		paragraphs = append(paragraphs, p)
	}
	return plan, paragraphs
}

func (plan *Redline) appendParagraph(p *PreviewParagraph, kind model.OpKind, left, right *model.Block) string {
	key := left
	if key == nil {
		key = right
	}
	regions := plan.edits[key]
	switch kind {
	case model.OpKeep:
		p.appendSpans([]span{{kind: spanKeep, runs: visibleRuns(*left)}})
	case model.OpDelete:
		if regions == nil {
			p.appendSpans([]span{{kind: spanDel, runs: visibleRuns(*left)}})
		}
	case model.OpInsert:
		if regions == nil {
			p.appendSpans([]span{{kind: spanIns, runs: visibleRuns(*right)}})
		}
	case model.OpModify:
		if regions == nil {
			regions = plan.paragraphRegions(*left, *right)
			plan.edits[left] = regions
		}
	}
	for _, reg := range regions {
		p.appendSpans(reg.content)
		p.appendSpans(reg.inside)
	}
	if kind == model.OpModify && left.Style != plan.paragraphStyle(left, right) {
		return styleName(left.Style) + " → " + styleName(plan.paragraphStyle(left, right))
	}
	return ""
}

// Separators are explicit: literal tabs or newlines in a run must never
// create cells. Both readings still reconstruct the full report text.
func (plan *Redline) previewTable(p *PreviewParagraph, grid *PreviewGrid, rows []model.RowOp, left, right *model.Block) string {
	var a, b *model.Table
	if left != nil {
		a = left.Table
	}
	if right != nil {
		b = right.Table
	}
	var styles []string
	for i, row := range rows {
		grid.RowKinds = append(grid.RowKinds, row.Kind.String())
		src, index := a, row.Left
		if index < 0 {
			src, index = b, row.Right
		}
		for j, c := range src.Rows[index] {
			if c.ColumnSpan > 1 || c.RowSpan > 1 || c.RowSpan < 0 {
				grid.Merges = append(grid.Merges, PreviewMerge{Row: i, Column: j, ColumnSpan: c.ColumnSpan, RowSpan: c.RowSpan})
			}
		}
		kind := row.Kind
		if kind == model.OpModify {
			kind = model.OpKeep
		}
		if i > 0 {
			p.Runs = append(p.Runs, boundary("row", row.Left, row.Right))
		}
		walkRow(a, b, row, func(pos cellPosition, edit model.CellEdit) error {
			l, r := edit.Before, edit.After
			switch {
			case pos.block > 0:
				p.Runs = append(p.Runs, boundary("paragraph", edit.Left, edit.Right))
			case pos.col > 0:
				p.Runs = append(p.Runs, PreviewRun{Kind: kind.String(), Separator: "cell", Text: "\t"})
			}
			if pos.nested {
				inner := &PreviewGrid{}
				kind := edit.Kind
				if kind == model.OpModify {
					kind = model.OpKeep
				}
				p.Runs = append(p.Runs, PreviewRun{Kind: kind.String(), Separator: "tableStart", Grid: inner})
				if change := plan.previewTable(p, inner, edit.Rows, l, r); change != "" {
					styles = append(styles, pos.String()+" · "+change)
				}
				p.Runs = append(p.Runs, PreviewRun{Kind: kind.String(), Separator: "tableEnd"})
				return nil
			}
			if change := plan.appendParagraph(p, diff.CellKind(edit, plan.cs.Engine), l, r); change != "" {
				styles = append(styles, pos.String()+" · "+change)
			}
			return nil
		})
	}
	return strings.Join(styles, " · ")
}

// Only a reading with a preceding row or block needs a line break.
func boundary(separator string, left, right int) PreviewRun {
	run := PreviewRun{Separator: separator, Kind: "keep", Text: "\n"}
	switch {
	case left <= 0 && right <= 0:
		run.Text = ""
	case left <= 0:
		run.Kind = "insert"
	case right <= 0:
		run.Kind = "delete"
	}
	return run
}

func styleName(style string) string {
	if style == "" {
		return "Default"
	}
	return style
}
