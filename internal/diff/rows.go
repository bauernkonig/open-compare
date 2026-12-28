package diff

import (
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

// Keep a single block for navigation and statistics. Its ordered row
// script is shared by preflight, both previews and the Word writer.
func alignRows(a, b *model.Table, kind model.OpKind, strategy Strategy) []model.RowOp {
	rows := pairRows(a, b, kind, strategy)
	for i := range rows {
		op := &rows[i]
		var left, right []model.Cell
		if op.Left >= 0 {
			left = a.Rows[op.Left]
		}
		if op.Right >= 0 {
			right = b.Rows[op.Right]
		}
		for j := range max(len(left), len(right)) {
			var l, r []model.Block
			if left != nil {
				l = left[j].Blocks
			}
			if right != nil {
				r = right[j].Blocks
			}
			if !hasTable(l) && !hasTable(r) {
				continue
			}
			if op.Cells == nil {
				op.Cells = make(map[int][]model.Op)
			}
			op.Cells[j] = alignCell(l, r, op.Kind, strategy)
		}
	}
	return rows
}

func hasTable(blocks []model.Block) bool {
	for i := range blocks {
		if blocks[i].Table != nil {
			return true
		}
	}
	return false
}

// Keep surrounding paragraphs in place when a nested table is added,
// removed or replaced. Each gap between paragraphs owns its own tables.
func alignCell(left, right []model.Block, kind model.OpKind, strategy Strategy) []model.Op {
	var ops []model.Op
	for i, j := 0, 0; i < len(left) || j < len(right); {
		startL, startR := i, j
		for i < len(left) && left[i].Table != nil {
			i++
		}
		for j < len(right) && right[j].Table != nil {
			j++
		}
		if startL != i || startR != j {
			a := &model.Document{Blocks: left[startL:i]}
			b := &model.Document{Blocks: right[startR:j]}
			pairs := alignBlocks(a, b, keys(a, strategy), keys(b, strategy))
			for _, pair := range pairs {
				var l, r *model.Table
				if pair.Left >= 0 {
					pair.Left += startL
					l = left[pair.Left].Table
				}
				if pair.Right >= 0 {
					pair.Right += startR
					r = right[pair.Right].Table
				}
				if kind == model.OpModify && pair.Kind == model.OpKeep && left[pair.Left].Text != right[pair.Right].Text {
					pair.Kind = model.OpModify
				}
				pair.Rows = alignRows(l, r, pair.Kind, strategy)
				ops = append(ops, pair)
			}
		}
		if i < len(left) || j < len(right) {
			op := model.Op{Kind: kind, Left: -1, Right: -1}
			if i < len(left) {
				op.Left = i
				i++
			}
			if j < len(right) {
				op.Right = j
				j++
			}
			ops = append(ops, op)
		}
	}
	return ops
}

func pairRows(a, b *model.Table, kind model.OpKind, strategy Strategy) []model.RowOp {
	if kind != model.OpModify || !a.Uniform() || (len(a.Rows) == 1 && a.SameLayout(b)) {
		source := a
		if source == nil {
			source = b
		}
		rows := make([]model.RowOp, len(source.Rows))
		for i := range rows {
			rows[i] = model.RowOp{Kind: kind, Left: i, Right: i}
			if kind == model.OpInsert {
				rows[i].Left = -1
			}
			if kind == model.OpDelete {
				rows[i].Right = -1
			}
		}
		return rows
	}
	// Reuse the bounded block aligner with one-row tables. Exact rows
	// anchor insertions, and intervening edits pair by word overlap.
	left, right := rowDocument(a), rowDocument(b)
	// Even in text mode never let an identical new plain row steal
	// the match from a row with an existing content control.
	rowKeys := func(doc *model.Document) []string {
		k := keys(doc, strategy)
		if strategy.Name() == "text" {
			for i, block := range doc.Blocks {
				if block.Container != "" {
					k[i] = block.Container + k[i]
				}
			}
		}
		return k
	}
	ops := alignBlocks(left, right, rowKeys(left), rowKeys(right))
	rows := make([]model.RowOp, 0, len(ops))
	for _, op := range ops {
		// A kept row in a changed table still needs to reconstruct
		// the exact revised reading (including case and spaces).
		if op.Kind == model.OpKeep && strategy.Name() == "text" {
			op.Kind = model.OpModify
		}
		if op.Kind == model.OpModify && !left.Blocks[op.Left].Table.SameLayout(right.Blocks[op.Right].Table) {
			// Replace a row when the cell paragraphs no longer line up.
			rows = append(rows, model.RowOp{Kind: model.OpDelete, Left: op.Left, Right: -1},
				model.RowOp{Kind: model.OpInsert, Left: -1, Right: op.Right})
			continue
		}
		rows = append(rows, model.RowOp{Kind: op.Kind, Left: op.Left, Right: op.Right})
	}
	return rows
}

// A shifted row with most of its nonempty cells intact is stronger
// evidence than two positional matches based on grid shape alone.
func matchingRowCells(a, b *model.Table) bool {
	if len(a.Rows) != 1 || len(b.Rows) != 1 || len(a.Rows[0]) < 2 {
		return false
	}
	matches := 0
	for j, cell := range a.Rows[0] {
		other := b.Rows[0][j]
		if len(cell.Blocks) == 1 && len(other.Blocks) == 1 && cell.Blocks[0].Text != "" &&
			cell.Blocks[0].Text == other.Blocks[0].Text {
			matches++
		}
	}
	return matches > len(a.Rows[0])/2
}

func rowDocument(t *model.Table) *model.Document {
	doc := &model.Document{Blocks: make([]model.Block, len(t.Rows))}
	for i, row := range t.Rows {
		var text, controls strings.Builder
		for _, cell := range row {
			if cell.Container != "" {
				controls.WriteString(cell.Container)
				controls.WriteByte(0)
			}
			for _, p := range cell.Blocks {
				if p.Container != "" {
					controls.WriteString(p.Container)
					controls.WriteByte(0)
				}
				text.WriteString(p.Text)
				text.WriteByte(' ')
			}
		}
		doc.Blocks[i] = model.Block{Kind: model.BlockTable, Text: text.String(), Container: controls.String(), Table: &model.Table{Rows: t.Rows[i : i+1]}}
	}
	return doc
}
