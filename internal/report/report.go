// Package report renders a ChangeSet for the CLI and desktop app.
package report

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
	"github.com/bauernkonig/open-compare/internal/render"
)

// JSON writes one versioned comparison, including unchanged blocks.
func JSON(w io.Writer, cs *model.ChangeSet) error {
	return json.NewEncoder(w).Encode(struct {
		Version int `json:"version"`
		Data
	}{Version: 1, Data: From(cs, cs.Engine)})
}

//go:embed report.html
var htmlSource string

var htmlReport = template.Must(template.New("report").Funcs(template.FuncMap{
	"percent":  func(value float64) string { return fmt.Sprintf("%.1f%%", 100*value) },
	"pieces":   reviewPieces,
	"font":     validFont.MatchString,
	"color":    validColor.MatchString,
	"cellRuns": cellRuns,
}).Parse(htmlSource))

// JSON v1 keeps the original block totals. In human-readable summaries
// a whole paragraph move replaces the two one-sided entries.
func wholeMove(text string, moves []model.MoveRange) bool {
	return len(moves) == 1 && strings.TrimSpace(text[:moves[0].Start]) == "" && strings.TrimSpace(text[moves[0].End:]) == ""
}

func reviewStats(cs *model.ChangeSet) model.Stats {
	st := cs.Stats
	for _, op := range cs.Ops {
		if op.Kind == model.OpDelete && wholeMove(cs.Left.Blocks[op.Left].Text, op.MovedFrom) {
			st.Deleted--
		}
		if op.Kind == model.OpInsert && wholeMove(cs.Right.Blocks[op.Right].Text, op.MovedTo) {
			st.Inserted--
		}
	}
	return st
}

// HTML writes a standalone changes-only report. Keep all document content
// in text contexts so html/template escapes it, including the input paths.
func HTML(w io.Writer, cs *model.ChangeSet) error {
	data := From(cs, cs.Engine)
	_, preview := render.Preview(cs)
	original := make([]render.PreviewParagraph, len(cs.Left.Blocks))
	revised := make([]render.PreviewParagraph, len(cs.Right.Blocks))
	for _, p := range preview {
		if p.LeftIndex >= 0 {
			original[p.LeftIndex] = p
		}
		if p.RightIndex >= 0 {
			revised[p.RightIndex] = p
		}
	}
	st := reviewStats(cs)
	data.Stats.Inserted, data.Stats.Deleted = st.Inserted, st.Deleted
	return htmlReport.Execute(w, struct {
		Data
		Original, Revised []model.Block
		Before, After     []render.PreviewParagraph
	}{data, cs.Left.Blocks, cs.Right.Blocks, original, revised})
}

// Text renders the change set as a plain-text report.
func Text(cs *model.ChangeSet, engine string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Document comparison report\n")
	fmt.Fprintf(&b, "=========================\n\n")
	fmt.Fprintf(&b, "Left:   %s (%s, %d blocks)\n", cs.Left.Path, cs.Left.Format, len(cs.Left.Blocks))
	fmt.Fprintf(&b, "Right:  %s (%s, %d blocks)\n", cs.Right.Path, cs.Right.Format, len(cs.Right.Blocks))
	fmt.Fprintf(&b, "Engine: %s\n\n", engine)

	st := reviewStats(cs)
	fmt.Fprintf(&b, "Summary\n")
	fmt.Fprintf(&b, "-------\n")
	fmt.Fprintf(&b, "kept: %d  modified: %d  inserted: %d  deleted: %d\n",
		st.Kept, st.Modified, st.Inserted, st.Deleted)
	if st.Moves > 0 {
		fmt.Fprintf(&b, "moves: %d (paired across the changes below)\n", st.Moves)
	}
	fmt.Fprintf(&b, "unchanged blocks: %.1f%%\n\n", st.Similarity*100)

	fmt.Fprintf(&b, "Changes\n")
	fmt.Fprintf(&b, "-------\n")
	shown := 0
	for _, op := range cs.Ops {
		if op.Kind == model.OpKeep {
			continue
		}
		shown++
		for _, m := range op.MovedFrom {
			fmt.Fprintf(&b, "\n[>] Move %d · paragraph #%d -> #%d\n    %s\n",
				m.ID, op.Left, m.OtherBlock, oneLine(cs.Left.Blocks[op.Left].Text[m.Start:m.End]))
		}
		switch op.Kind {
		case model.OpModify:
			lb := cs.Left.Blocks[op.Left]
			rb := cs.Right.Blocks[op.Right]
			fmt.Fprintf(&b, "\n[~] %s #%d -> #%d (similarity %.0f%%)\n",
				kindLabel(lb.Kind), op.Left, op.Right, op.Similarity*100)
			if len(op.Rows) > 0 {
				writeCellChanges(&b, lb.Table, rb.Table, op.Rows, cs.Engine, "    ")
			} else {
				fmt.Fprintf(&b, "    - %s\n", oneLine(lb.Text))
				fmt.Fprintf(&b, "    + %s\n", oneLine(rb.Text))
			}
		case model.OpDelete:
			lb := cs.Left.Blocks[op.Left]
			if wholeMove(lb.Text, op.MovedFrom) {
				continue
			}
			fmt.Fprintf(&b, "\n[-] %s #%d deleted\n", kindLabel(lb.Kind), op.Left)
			fmt.Fprintf(&b, "    - %s\n", oneLine(lb.Text))
		case model.OpInsert:
			rb := cs.Right.Blocks[op.Right]
			if wholeMove(rb.Text, op.MovedTo) {
				continue
			}
			fmt.Fprintf(&b, "\n[+] %s #%d inserted\n", kindLabel(rb.Kind), op.Right)
			fmt.Fprintf(&b, "    + %s\n", oneLine(rb.Text))
		}
	}
	if shown == 0 {
		b.WriteString("\nNo changes found. The documents are equivalent under this engine.\n")
	}
	return b.String()
}

func writeCellChanges(b *strings.Builder, left, right *model.Table, rows []model.RowOp, engine, indent string) {
	for _, op := range rows {
		switch op.Kind {
		case model.OpKeep:
			continue
		case model.OpDelete:
			writeRow(b, indent, "deleted", op.Left, left.Rows[op.Left])
			continue
		case model.OpInsert:
			writeRow(b, indent, "inserted", op.Right, right.Rows[op.Right])
			continue
		}
		i := op.Right
		for j, cell := range left.Rows[op.Left] {
			if engine != "text" && cell.Container != right.Rows[i][j].Container {
				fmt.Fprintf(b, "%sRow %d, column %d, content control changed\n", indent, i+1, j+1)
			}
			for _, edit := range op.CellEdits(left, right, j) {
				a, z := edit.Before, edit.After
				k := edit.Right
				if edit.Kind == model.OpInsert || edit.Kind == model.OpDelete {
					item, action := z, "inserted"
					if a != nil {
						item, action, k = a, "deleted", edit.Left
					}
					fmt.Fprintf(b, "%sRow %d, column %d, nested table at block %d %s  %q\n", indent, i+1, j+1, k+1, action, item.Text)
					continue
				}
				if diff.CellKind(edit, engine) == model.OpKeep {
					continue
				}
				if a.Table != nil {
					fmt.Fprintf(b, "%sRow %d, column %d, nested table at block %d\n", indent, i+1, j+1, k+1)
					if a.Container != z.Container {
						fmt.Fprintf(b, "%s  Content control changed\n", indent)
					}
					writeCellChanges(b, a.Table, z.Table, edit.Rows, engine, indent+"  ")
					continue
				}
				fmt.Fprintf(b, "%sRow %d, column %d, paragraph %d\n", indent, i+1, j+1, k+1)
				if a.Text == z.Text {
					fmt.Fprintf(b, "%s  Formatting or markup changed · %s\n", indent, oneLine(a.Text))
				} else {
					fmt.Fprintf(b, "%s  - %q\n%s  + %q\n", indent, a.Text, indent, z.Text)
				}
			}
		}
	}
}

func writeRow(b *strings.Builder, indent, action string, i int, row []model.Cell) {
	fmt.Fprintf(b, "%sRow %d %s\n", indent, i+1, action)
	for j, cell := range row {
		for _, p := range cell.Blocks {
			fmt.Fprintf(b, "%s  Column %d  %q\n", indent, j+1, p.Text)
		}
	}
}

func kindLabel(k model.BlockKind) string {
	switch k {
	case model.BlockParagraph:
		return "paragraph"
	case model.BlockTable:
		return "table"
	default:
		return "block"
	}
}

// oneLine collapses whitespace and truncates long texts for console output.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	const max = 200
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}
