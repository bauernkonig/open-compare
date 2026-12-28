package render

import (
	"encoding/xml"
	"fmt"
	"slices"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

// A text comparison has no reliable revised formatting (in particular for
// PDFs). A plain replacement of formatted text can also come from pasting
// into a new document. Align the wording first in those cases. Structural
// comparisons still show explicit formatting edits and format-only changes.
func alignRuns(a, b []model.Run, textOnly bool) ([]span, bool) {
	if slices.Equal(a, b) {
		return []span{{kind: spanKeep, runs: a}}, false
	}
	formatted := func(r model.Run) bool {
		r.Text = ""
		return r != (model.Run{})
	}
	inherit := textOnly || !slices.ContainsFunc(b, formatted) && slices.ContainsFunc(a, formatted) &&
		!hasLink(a) && runText(a) != runText(b)
	if inherit {
		a = []model.Run{{Text: runText(a)}}
		b = []model.Run{{Text: runText(b)}}
	}
	return runSpans(a, b), inherit
}

func hasLink(runs []model.Run) bool {
	return slices.ContainsFunc(runs, func(r model.Run) bool { return r.Link != (model.Hyperlink{}) })
}

func runText(runs []model.Run) string {
	var text strings.Builder
	for _, r := range runs {
		text.WriteString(r.Text)
	}
	return text.String()
}

// Token alignment coalesces equivalent runs. Recover the exact original
// boundaries afterwards, including differences invisible to the diff
// (language, theme fonts, highlighting, etc.). Each reference points into
// the immutable original block and is resolved against its XML on export.
func formatSpans(spans []span, original []model.Run, inherit bool) {
	if len(original) == 0 {
		return
	}
	var previous, replaced *model.Run
	offset := 0
	current := func() *model.Run {
		for len(original) > 0 && offset == len(original[0].Text) {
			original, offset = original[1:], 0
		}
		if len(original) == 0 {
			return nil
		}
		return &original[0]
	}
	for i := range spans {
		s := &spans[i]
		if s.kind == spanIns {
			if s.moveID != 0 {
				continue // the corresponding source can occur later in the document
			}
			src := replaced
			if src == nil {
				src = current()
				if previous != nil && (src == nil || offset > 0 || sameFormat(*previous, *src)) {
					src = previous
				}
			}
			if src != nil {
				s.origins = make([]*model.Run, len(s.runs))
				for j, run := range s.runs {
					if inherit || sameFormat(run, *src) {
						s.origins[j] = src
						if inherit {
							s.runs[j] = *src
							s.runs[j].Text = run.Text
						}
					}
				}
			}
			continue
		}
		if s.kind == spanKeep || s.moveID != 0 {
			replaced = nil
		}
		var runs []model.Run
		for _, run := range s.runs {
			for text := run.Text; text != ""; {
				src := current()
				if src == nil {
					// Only synthetic blocks without matching runs can reach this.
					return
				}
				if s.kind == spanDel && s.moveID == 0 && replaced == nil {
					replaced = src
				}
				n := min(len(text), len(src.Text)-offset)
				piece := *src
				piece.Text, text = text[:n], text[n:]
				runs = append(runs, piece)
				s.origins = append(s.origins, src)
				previous, offset = src, offset+n
			}
		}
		s.runs = runs
	}
}

// Use current character formatting for both copied and rebuilt runs.
// Keeping the previous properties would make Reject All restore an
// unrelated edit. Splitting runs would also duplicate revision IDs.
func useCurrentRunProperties(n *node) {
	if n.name.Space == wordNS && n.name.Local == "rPr" {
		n.children = slices.DeleteFunc(n.children, func(child *node) bool {
			return child.name.Space == wordNS && child.name.Local == "rPrChange"
		})
		return
	}
	for _, child := range n.children {
		if len(child.children) > 0 {
			useCurrentRunProperties(child)
		}
	}
}

// Match the extractor's visible runs, including those inside fields,
// hyperlinks and content controls. Never transplant XML from the revised
// package, whose style, numbering and relationship IDs are unrelated.
func (r *revisions) indexFormats(p *node, block model.Block) error {
	if r.formats == nil {
		r.formats = make(map[*model.Run]*node)
	}
	runs := block.Runs
	var visit func(*node) error
	visit = func(n *node) error {
		switch n.name.Local {
		case "p", "sdt", "sdtContent", "ins", "moveTo", "hyperlink", "fldSimple":
			for _, c := range n.children {
				if err := visit(c); err != nil {
					return err
				}
			}
		case "r":
			var text strings.Builder
			for _, c := range n.children {
				switch c.name.Local {
				case "t":
					text.WriteString(c.text)
				case "tab":
					text.WriteByte('\t')
				case "br", "cr":
					text.WriteByte('\n')
				}
			}
			if text.Len() == 0 {
				return nil
			}
			for len(runs) > 0 && runs[0].Text == "" {
				runs = runs[1:]
			}
			if len(runs) == 0 || text.String() != runs[0].Text {
				return fmt.Errorf("original Word run changed since comparison")
			}
			if props := findChild(n, "rPr"); props != nil {
				r.formats[&runs[0]] = props
			}
			runs = runs[1:]
		}
		return nil
	}
	if err := visit(p); err != nil {
		return err
	}
	if slices.ContainsFunc(runs, func(run model.Run) bool { return run.Text != "" }) {
		return fmt.Errorf("original Word run missing since comparison")
	}
	return nil
}

// Newly formatted runs have no original XML. Keep Word's property order.
func runProperties(r model.Run) *node {
	props := wEl("rPr")
	add := func(tag string, attrs ...xml.Attr) {
		props.children = append(props.children, wEl(tag, attrs...))
	}
	if r.Style != "" {
		add("rStyle", valAttr(r.Style))
	}
	if r.Font != "" {
		add("rFonts", xml.Attr{Name: xml.Name{Space: wordNS, Local: "ascii"}, Value: r.Font})
	}
	if r.Bold {
		add("b")
	}
	if r.Italic {
		add("i")
	}
	if r.Strike {
		add("strike")
	}
	if r.Color != "" {
		add("color", valAttr(r.Color))
	}
	if r.Size != "" {
		add("sz", valAttr(r.Size))
	}
	if r.Underline {
		add("u", valAttr("single"))
	}
	if len(props.children) == 0 {
		return nil
	}
	return props
}

// Paragraph layout travels with a whole paragraph. Section boundaries
// and earlier revisions belong to the original location. Copy the mark
// properties separately: markBreak mutates them at both locations.
func movedProperties(p *node) *node {
	props := wEl("pPr")
	if src := findChild(p, "pPr"); src != nil {
		props.attrs = src.attrs
		for _, child := range src.children {
			switch child.name.Local {
			case "sectPr", "pPrChange":
				continue
			case "rPr":
				mark := wEl("rPr", child.attrs...)
				for _, item := range child.children {
					switch item.name.Local {
					case "ins", "del", "moveFrom", "moveTo", "rPrChange":
						continue
					}
					mark.children = append(mark.children, item)
				}
				child = mark
			}
			props.children = append(props.children, child)
		}
	}
	return props
}

func (plan *Redline) paragraphStyle(a, b *model.Block) string {
	if src := plan.movedParagraphs[b]; src != nil {
		return src.Style
	}
	if plan.cs.Engine == "text" || a.Text != b.Text && b.Style == "" {
		return a.Style
	}
	return b.Style
}
