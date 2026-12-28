package render

import (
	"fmt"
	"slices"

	"github.com/bauernkonig/open-compare/internal/diff"
	"github.com/bauernkonig/open-compare/internal/model"
)

type cellPosition struct {
	row, col, block int
	nested          bool
}

func (c cellPosition) String() string {
	label := "paragraph"
	if c.nested {
		label = "nested table"
	}
	return fmt.Sprintf("row %d, column %d, %s %d", c.row+1, c.col+1, label, c.block+1)
}

// Resolve the same row script for review and export checks.
func walkRow(left, right *model.Table, op model.RowOp, visit func(cellPosition, model.CellEdit) error) error {
	source, index := left, op.Left
	if index < 0 {
		source, index = right, op.Right
	}
	for j := range source.Rows[index] {
		for k, edit := range op.CellEdits(left, right, j) {
			pos := cellPosition{index, j, k, len(edit.Rows) > 0}
			if err := visit(pos, edit); err != nil {
				return fmt.Errorf("%s: %w", pos, err)
			}
		}
	}
	return nil
}

func checkProperties(props []model.WordProperty) error {
	for _, p := range props {
		if p.Name == "" {
			return fmt.Errorf("cannot import a table with dependent or revised Word properties")
		}
	}
	return nil
}

func checkTable(cs *model.ChangeSet, kind model.OpKind, rows []model.RowOp, a, b *model.Table) error {
	if cs.Right.Format != "docx" || len(rows) == 0 || (kind != model.OpInsert && a == nil) || (kind != model.OpDelete && b == nil) {
		return fmt.Errorf("table revisions require DOCX inputs and a supported Word table layout")
	}
	if a != nil && a.PendingRows || b != nil && b.PendingRows {
		return fmt.Errorf("resolve existing Word table row revisions first")
	}
	if kind == model.OpInsert {
		if err := checkProperties(b.Properties); err != nil {
			return err
		}
	}
	for _, row := range rows {
		if row.Kind == model.OpKeep {
			continue
		}
		if row.Kind == model.OpInsert {
			if err := checkProperties(rowProperties(b, row.Right)); err != nil {
				return err
			}
			for _, cell := range b.Rows[row.Right] {
				if err := checkProperties(cell.Properties); err != nil {
					return err
				}
			}
		}
		err := walkRow(a, b, row, func(pos cellPosition, edit model.CellEdit) error {
			var left, right model.Cell
			if row.Left >= 0 {
				left = a.Rows[row.Left][pos.col]
			}
			if row.Right >= 0 {
				right = b.Rows[row.Right][pos.col]
			}
			if left.Container != right.Container {
				return fmt.Errorf("cannot redline added, removed or changed row or cell content controls")
			}
			l, r := edit.Before, edit.After
			if diff.CellKind(edit, cs.Engine) == model.OpKeep {
				return nil
			}
			if left.Protected || right.Protected {
				return fmt.Errorf("cannot edit a protected row or cell content control")
			}
			var before, after model.Block
			if l != nil {
				before = *l
			}
			if r != nil {
				after = *r
			}
			if before.Table != nil || after.Table != nil {
				if err := checkContainer(before, after); err != nil {
					return err
				}
				return checkTable(cs, edit.Kind, edit.Rows, before.Table, after.Table)
			}
			if row.Kind == model.OpInsert {
				if err := checkProperties(after.Properties); err != nil {
					return err
				}
			}
			return checkParagraph(cs.Left, before, after)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func rowProperties(t *model.Table, i int) []model.WordProperty {
	if i < len(t.RowProperties) {
		return t.RowProperties[i]
	}
	return nil
}

func withProperties(tag string, props []model.WordProperty) *node {
	n := wEl(tag)
	for _, p := range props {
		child := withProperties(p.Name, p.Children)
		child.attrs = p.Attrs
		n.children = append(n.children, child)
	}
	return n
}

func (r *revisions) markRow(tr *node, kind string) {
	pr := findChild(tr, "trPr")
	if pr == nil {
		pr = wEl("trPr")
		i := 0
		if len(tr.children) > 0 && tr.children[0].name.Local == "tblPrEx" {
			i++
		}
		tr.children = slices.Insert(tr.children, i, pr)
	}
	pr.children = append(pr.children, r.mark(kind))
}

// Mark the row and its content separately. A row revision alone does
// not describe which text was added or removed inside its cells.
func (plan *Redline) insertRow(rev *revisions, t *model.Table, row model.RowOp) (*node, error) {
	tr := withProperties("tr", rowProperties(t, row.Right))
	rev.markRow(tr, "ins")
	for j, cell := range t.Rows[row.Right] {
		tc := withProperties("tc", cell.Properties)
		for _, edit := range row.CellEdits(nil, t, j) {
			block := edit.After
			var child *node
			var err error
			if block.Table != nil {
				child, err = plan.applyTable(rev, nil, edit.Rows, nil, block.Table)
			} else {
				child = withProperties("p", block.Properties)
				err = rev.appendSpans(child, []span{{kind: spanIns, runs: block.Runs}})
			}
			if err != nil {
				return nil, err
			}
			tc.children = append(tc.children, child)
		}
		tr.children = append(tr.children, tc)
	}
	return tr, nil
}

func (plan *Redline) applyTable(rev *revisions, tbl *node, rows []model.RowOp, a, b *model.Table) (*node, error) {
	var original []sourceNode
	if tbl == nil {
		tbl = withProperties("tbl", b.Properties)
	} else {
		if tbl.name.Local != "tbl" {
			return nil, fmt.Errorf("original document changed: expected a table")
		}
		var err error
		original, err = tableChildren(tbl, len(a.Rows), "tr")
		if err != nil {
			return nil, err
		}
	}
	// Keep table properties first and each original wrapper exactly once,
	// even when a control contains several rows.
	consumed := len(tbl.children)
	if len(original) > 0 {
		consumed = original[0].outer
	}
	result := slices.Clone(tbl.children[:consumed])
	for i, row := range rows {
		if row.Kind == model.OpInsert {
			tr, err := plan.insertRow(rev, b, row)
			if err != nil {
				return nil, err
			}
			result = append(result, tr)
			continue
		}
		src := original[row.Left]
		if src.outer >= consumed {
			result = append(result, tbl.children[consumed:src.outer+1]...)
			consumed = src.outer + 1
		} else if i > 0 && rows[i-1].Kind == model.OpInsert {
			return nil, fmt.Errorf("cannot insert between rows of a Word content control")
		}
		if row.Kind == model.OpKeep && (row.Left == row.Right || plan.cs.Engine != "structural") {
			continue
		}
		if row.Kind == model.OpDelete {
			rev.markRow(src.node, "del")
		}
		err := plan.applyRow(rev, tbl, src.node, row, a, b)
		if err != nil {
			return nil, err
		}
	}
	tbl.children = append(result, tbl.children[consumed:]...)
	return tbl, nil
}

// Word restores an entire row on rejection of a cell property change.
// Without the original grid it can manufacture columns. Without the row
// and sibling cell properties it can discard widths, fills and cantSplit.
func (r *revisions) snapshot(pr *node) {
	old := *pr
	old.children = slices.Clone(pr.children)
	change := r.mark(pr.name.Local + "Change")
	change.children = []*node{&old}
	pr.children = append(pr.children, change)
}

// Preserve explicit banding when row insertions or deletions shift a row.
// Leave unsupported layouts, protected cells and existing revisions alone.
func (r *revisions) shiftShading(grid, tr *node, cells []sourceNode, before, after []model.Cell) {
	if grid == nil || findChild(grid, "gridCol") == nil {
		return
	}
	type band struct {
		props *node
		index int
		shade *node
	}
	var bands []band
	for j, cell := range cells {
		if before[j].Protected || after[j].Protected || checkProperties(before[j].Properties) != nil ||
			checkProperties(after[j].Properties) != nil {
			return
		}
		pr := findChild(cell.node, "tcPr")
		if pr == nil {
			return
		}
		current := findChild(pr, "shd")
		if current == nil {
			continue
		}
		for _, prop := range after[j].Properties {
			for _, p := range prop.Children {
				if p.Name == "shd" && !slices.Equal(current.attrs, p.Attrs) {
					bands = append(bands, band{pr, slices.Index(pr.children, current), wEl("shd", p.Attrs...)})
				}
			}
		}
	}
	if len(bands) == 0 {
		return
	}
	if findChild(grid, "tblGridChange") == nil {
		r.snapshot(grid)
	}
	if pr := findChild(tr, "trPr"); pr != nil {
		r.snapshot(pr)
	}
	for _, cell := range cells {
		r.snapshot(findChild(cell.node, "tcPr"))
	}
	for _, b := range bands {
		b.props.children[b.index] = b.shade
	}
}

func (plan *Redline) applyRow(rev *revisions, tbl, tr *node, row model.RowOp, a, b *model.Table) error {
	cells, err := tableChildren(tr, len(a.Rows[row.Left]), "tc")
	if err != nil {
		return err
	}
	if plan.cs.Engine == "structural" && row.Right >= 0 && row.Left != row.Right &&
		checkProperties(a.Properties) == nil && checkProperties(rowProperties(a, row.Left)) == nil {
		rev.shiftShading(findChild(tbl, "tblGrid"), tr, cells, a.Rows[row.Left], b.Rows[row.Right])
	}
	if row.Kind == model.OpKeep {
		return nil
	}
	for j, cell := range cells {
		tc := cell.node
		children, err := tableChildren(tc, len(a.Rows[row.Left][j].Blocks), "p", "tbl")
		if err != nil {
			return err
		}
		// In a matched row only nested tables can be inserted. Collect
		// them by source boundary so the indexes remain stable.
		var added []*node
		var result []*node
		consumed, previous := 0, -1
		for _, edit := range row.CellEdits(a, b, j) {
			l, r := edit.Before, edit.After
			if edit.Kind == model.OpInsert {
				tbl, err := plan.applyTable(rev, nil, edit.Rows, nil, r.Table)
				if err != nil {
					return err
				}
				added = append(added, tbl)
				continue
			}
			src := children[edit.Left]
			if len(added) != 0 {
				if previous == src.outer {
					return fmt.Errorf("cannot insert between blocks of a Word content control")
				}
				result = append(result, tc.children[consumed:src.outer]...)
				result = append(result, added...)
				consumed, added = src.outer, nil
			}
			previous = src.outer
			if diff.CellKind(edit, plan.cs.Engine) == model.OpKeep {
				continue
			}
			switch {
			case l.Table != nil:
				var right *model.Table
				if r != nil {
					right = r.Table
				}
				_, err = plan.applyTable(rev, src.node, edit.Rows, l.Table, right)
			case edit.Kind == model.OpDelete:
				rev.deleteRuns(src.node)
			default:
				err = plan.modify(rev, src.node, l, r)
			}
			if err != nil {
				return err
			}
		}
		if result != nil || added != nil {
			result = append(result, tc.children[consumed:]...)
			tc.children = append(result, added...)
		}
	}
	return nil
}

func tableChildren(parent *node, count int, tags ...string) ([]sourceNode, error) {
	children := indexChildren(parent, tags...)
	if len(children) != count {
		return nil, fmt.Errorf("original table changed: expected %d %v elements, found %d", count, tags, len(children))
	}
	return children, nil
}

func (plan *Redline) modify(rev *revisions, p *node, a, b *model.Block) error {
	if p.name.Local != "p" {
		return fmt.Errorf("original document changed: expected a paragraph")
	}
	right := *b
	right.Style = plan.paragraphStyle(a, b)
	regions := plan.edits[a]
	if regions == nil {
		regions = plan.paragraphRegions(*a, right)
	}
	return rev.modifyParagraph(p, *a, right, regions, rev.layouts[plan.movedParagraphs[b]])
}
