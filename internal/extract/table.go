package extract

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

// Walk one level at a time. A nested table owns its rows, even when
// controls also wrap rows, cells or whole blocks at the outer level.
type tablePart struct {
	rawChild
	path  string
	fixed bool
}

func tableParts(parent rawChild) ([]tablePart, []model.WordProperty, bool) {
	var parts []tablePart
	var props []model.WordProperty
	valid := true
	controlsOK := walkBlockContent(parent.Children, "", false, func(c rawChild, path string, fixed bool) {
		name := c.XMLName.Local
		var part, property bool
		switch parent.XMLName.Local {
		case elTbl:
			part, property = name == "tr", name == "tblPr" || name == "tblGrid"
		case "tr":
			part, property = name == "tc", name == "trPr" || name == "tblPrEx"
		case "tc":
			part, property = name == elP || name == elTbl, name == "tcPr"
		}
		switch {
		case part:
			parts = append(parts, tablePart{c, path, fixed})
		case property && path == "":
			props = append(props, wordProperty(c))
		default:
			valid = false
		}
	})
	return parts, props, valid && controlsOK && len(parts) > 0
}

func parseTable(tbl rawChild, links, bookmarks map[string]string) model.Block {
	var table model.Table
	var text strings.Builder
	unsupported := func() model.Block {
		var flat strings.Builder
		tableText(&flat, tbl)
		return model.Block{Kind: model.BlockTable, Text: flat.String()}
	}
	rows, props, ok := tableParts(tbl)
	if !ok {
		return unsupported()
	}
	table.Properties = props
	for _, tr := range rows {
		inserted, deleted := rowRevisions(tr.rawChild)
		if inserted || deleted {
			table.PendingRows = true
			if deleted {
				continue
			}
		}
		if len(table.Rows) > 0 {
			text.WriteByte('\n')
		}
		cells, rowProps, ok := tableParts(tr.rawChild)
		if !ok {
			return unsupported()
		}
		row := make([]model.Cell, len(cells))
		for j, tc := range cells {
			cell := &row[j]
			if j > 0 {
				text.WriteByte('\t')
			} else {
				cell.Geometry = gridProperties(tr.rawChild, "trPr")
			}
			contents, cellProps, ok := tableParts(tc.rawChild)
			if !ok {
				return unsupported()
			}
			if tr.path != "" || tc.path != "" {
				// Moving a control from a row to its only cell is a
				// structural change, even if the definition is identical.
				cell.Container = fmt.Sprintf("R%d:%sC%s", len(tr.path), tr.path, tc.path)
				cell.Protected = tr.fixed || tc.fixed
			}
			cell.Properties = cellProps
			cell.Geometry += gridProperties(tc.rawChild, "tcPr")
			for _, part := range contents {
				var block model.Block
				if part.XMLName.Local == elTbl {
					block = parseTable(part.rawChild, links, bookmarks)
					if block.Table == nil {
						return unsupported()
					}
					if block.Table.PendingRows {
						table.PendingRows = true
						if len(block.Table.Rows) == 0 {
							continue
						}
					}
				} else {
					block = parseParagraph(part.rawChild, links, bookmarks, true)
				}
				block.Container, block.Protected = part.path, part.fixed
				if len(cell.Blocks) > 0 {
					text.WriteByte('\n')
				}
				text.WriteString(block.Text)
				cell.Blocks = append(cell.Blocks, block)
			}
			if len(cell.Blocks) == 0 {
				return unsupported()
			}
		}
		table.Rows = append(table.Rows, row)
		table.RowProperties = append(table.RowProperties, rowProps)
	}
	if !resolveMerges(&table) {
		return unsupported()
	}
	return model.Block{Kind: model.BlockTable, Table: &table, Text: text.String()}
}

func gridProperties(parent rawChild, tag string) string {
	var shape strings.Builder
	for _, props := range parent.Children {
		if props.XMLName.Local != tag {
			continue
		}
		for _, item := range props.Children {
			switch item.XMLName.Local {
			case "gridBefore", "gridAfter", "gridSpan", "hMerge", "vMerge":
				fmt.Fprintf(&shape, "%s=%q ", item.XMLName.Local, attr(item, "val"))
			}
		}
	}
	return shape.String()
}

// Keep boundaries visible in the text-only fallback for complex tables.
func tableText(b *strings.Builder, parent rawChild) {
	first := true
	for _, child := range parent.Children {
		switch child.XMLName.Local {
		case elDel, "moveFrom":
			continue
		case elT:
			b.WriteString(child.Content)
			continue
		case "tc", "tr", elP, elTbl:
			if !first {
				if child.XMLName.Local == "tc" {
					b.WriteByte('\t')
				} else {
					b.WriteByte('\n')
				}
			}
			first = false
		}
		tableText(b, child)
	}
}

// Inserted rows are visible in the current reading. Deleted rows, even
// when every cell is empty, must not survive as phantom rows.
func rowRevisions(tr rawChild) (inserted, deleted bool) {
	for _, prop := range tr.Children {
		if prop.XMLName.Local != "trPr" {
			continue
		}
		for _, child := range prop.Children {
			switch child.XMLName.Local {
			case "ins":
				inserted = true
			case "del":
				deleted = true
			}
		}
	}
	return
}

// Reuse Word layout, never unrelated parts or revision history. Unknown
// dependencies are represented by a sentinel and rejected before export.
func wordProperty(raw rawChild) model.WordProperty {
	name := raw.XMLName.Local
	if raw.XMLName.Space != wordNS || strings.HasSuffix(name, "Change") ||
		name == "sectPr" || name == "numPr" || name == "ins" || name == "del" ||
		name == "cellIns" || name == "cellDel" || name == "cellMerge" || strings.TrimSpace(raw.Content) != "" {
		return model.WordProperty{}
	}
	p := model.WordProperty{Name: name}
	for _, a := range raw.Attrs {
		if a.Name.Space == "xmlns" {
			continue
		}
		if a.Name.Space != wordNS && a.Name.Space != "" {
			return model.WordProperty{}
		}
		p.Attrs = append(p.Attrs, a)
	}
	for _, item := range raw.Children {
		child := wordProperty(item)
		if child.Name == "" {
			return model.WordProperty{}
		}
		p.Children = append(p.Children, child)
	}
	return p
}

// Resolve vertical spans by grid column, not the physical cell number.
// Never hide a continuation that carries text or a control.
func resolveMerges(t *model.Table) bool {
	var above map[int]*model.Cell
	for i, row := range t.Rows {
		col := 0
		var current map[int]*model.Cell
		for _, prop := range t.RowProperties[i] {
			for _, p := range prop.Children {
				if p.Name == "gridBefore" {
					col, _ = strconv.Atoi(propertyValue(p))
				}
			}
		}
		for j := range row {
			c := &row[j]
			vmerge := ""
			for _, prop := range c.Properties {
				for _, p := range prop.Children {
					switch p.Name {
					case "gridSpan":
						n, err := strconv.Atoi(propertyValue(p))
						if err != nil || n < 1 || n > 1000 {
							return false
						}
						c.ColumnSpan = n
					case "vMerge":
						vmerge = propertyValue(p)
						if vmerge == "" {
							vmerge = "continue"
						}
					}
				}
			}
			if vmerge != "" {
				if current == nil {
					current = make(map[int]*model.Cell)
				}
				switch vmerge {
				case "restart":
					c.RowSpan = 1
					current[col] = c
				case "continue":
					start := above[col]
					if start == nil || max(1, start.ColumnSpan) != max(1, c.ColumnSpan) {
						return false
					}
					for _, p := range c.Blocks {
						if p.Kind != model.BlockParagraph || p.Text != "" || len(p.Inline) > 0 || p.Container != "" || p.Unsupported != "" {
							return false
						}
					}
					start.RowSpan++
					current[col] = start
					c.RowSpan = -1
				default:
					return false
				}
			}
			col += max(1, c.ColumnSpan)
		}
		above = current
	}
	return true
}

func propertyValue(p model.WordProperty) string {
	for _, a := range p.Attrs {
		if a.Name.Local == "val" {
			return a.Value
		}
	}
	return ""
}
