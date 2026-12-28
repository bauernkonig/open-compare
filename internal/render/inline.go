package render

import (
	"fmt"
	"slices"

	"github.com/bauernkonig/open-compare/internal/model"
)

// Editing the text between corresponding markers preserves bookmark
// ranges and live fields in both revision views. Importing or deleting
// definitions would require a different kind of Word revision.
func checkInline(left, right model.Block) error {
	if !model.SameInline(left.Inline, right.Inline) {
		return fmt.Errorf("cannot redline added, removed or changed Word fields, bookmarks or content controls")
	}
	for i, m := range left.Inline {
		if m.Child < 0 || right.Inline[i].Child < 0 {
			return fmt.Errorf("cannot redline nested Word fields, bookmarks, content controls or mixed controls safely")
		}
		if m.Kind == "sdtFixed" {
			n := right.Inline[i]
			if !slices.Equal(left.Runs[m.At:m.At+m.Count], right.Runs[n.At:n.At+n.Count]) {
				return fmt.Errorf("cannot redline edits inside a protected or specialized Word content control")
			}
		}
	}
	return nil
}

// Preserve the original XML in unchanged regions (including field
// formatting that the run model does not describe).
func (r *revisions) region(parent *node, original []*node, spans []span) error {
	if !slices.ContainsFunc(spans, func(s span) bool { return s.kind != spanKeep }) {
		// Only run boundaries differ. Keep unmodeled Word properties.
		parent.children = append(parent.children, original...)
		return nil
	}
	return r.appendSpans(parent, spans)
}

func (r *revisions) rebuildContent(p *node, left model.Block, regions []region) error {
	var original []*node
	var props *node
	for _, child := range p.children {
		if child.name.Local == "pPr" {
			props = child
		} else {
			original = append(original, child)
		}
	}
	p.children = nil
	if props != nil {
		p.children = append(p.children, props)
	}
	return r.rebuildRegions(p, original, left.Inline, regions)
}

// Each control pushes a new XML child list. Run indexes still refer to
// the entire paragraph. Closing the control resumes the parent at the
// sibling after the wrapper, even for adjacent empty controls.
func (r *revisions) rebuildRegions(p *node, original []*node, markers []model.Inline, regions []region) error {
	type frame struct {
		parent *node
		rest   []*node
		next   int
	}
	var parents []frame
	cur := frame{p, original, 0}
	for i, a := range markers {
		if a.Kind == "sdtEnd" {
			if len(parents) == 0 {
				return fmt.Errorf("unexpected end of Word content control")
			}
			if err := r.region(cur.parent, cur.rest[cur.next:], regions[i].content); err != nil {
				return err
			}
			cur = parents[len(parents)-1]
			parents = parents[:len(parents)-1]
			continue
		}
		if a.Child < cur.next || a.Child >= len(cur.rest) {
			return fmt.Errorf("Word inline position changed since comparison")
		}
		if err := r.region(cur.parent, cur.rest[cur.next:a.Child], regions[i].content); err != nil {
			return err
		}
		marker := cur.rest[a.Child]
		cur.next = a.Child + 1
		cur.parent.children = append(cur.parent.children, marker)
		switch a.Kind {
		case "sdt", "sdtFixed":
			content := findChild(marker, "sdtContent")
			if marker.name.Local != "sdt" || content == nil {
				return fmt.Errorf("Word content control changed since comparison")
			}
			parents = append(parents, cur)
			cur = frame{content, content.children, 0}
			content.children = nil
		case "fldSimple":
			if marker.name.Local != "fldSimple" {
				return fmt.Errorf("Word field changed since comparison")
			}
			old := marker.children
			marker.children = nil
			if err := r.region(marker, old, regions[i].inside); err != nil {
				return err
			}
		}
	}
	if len(parents) > 0 {
		return fmt.Errorf("missing end of Word content control")
	}
	return r.region(p, cur.rest[cur.next:], regions[len(regions)-1].content)
}
