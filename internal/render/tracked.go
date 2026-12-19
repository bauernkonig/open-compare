// Package render writes redline outputs. The primary output is a
// tracked-changes .docx: deleted text is wrapped in <w:del>, inserted
// text in <w:ins>, and paragraph marks carry matching <w:del>/<w:ins>
// markers, so Word and LibreOffice open the result as real tracked
// changes that can be accepted or rejected.
//
// Implementation: a small stdlib XML DOM (no third-party deps) parses
// the original word/document.xml, the change set is applied by
// transforming paragraph nodes, and the result is re-zipped with every
// other package part copied verbatim.
package render

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"time"

	"github.com/bauernkonig/open-compare/internal/model"
)

const (
	wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	xmlNS  = "http://www.w3.org/XML/1998/namespace"
)

const (
	author  = "doc_compare"
	dateFmt = "2006-01-02T15:04:05Z"
)

// TrackedChanges writes a tracked-changes copy of the left document
// containing all changes from cs. The left document must be .docx.
func TrackedChanges(left *model.Document, cs *model.ChangeSet, outPath string) error {
	if left.Format != "docx" {
		return fmt.Errorf("tracked-changes output requires a .docx left document, got %q", left.Format)
	}
	for _, op := range cs.Ops {
		if op.Kind == model.OpKeep {
			continue
		}
		if op.Left >= 0 && left.Blocks[op.Left].Kind != model.BlockParagraph {
			return fmt.Errorf("redline output for table/other block changes is not supported yet (block %d)", op.Left)
		}
		if op.Right >= 0 && cs.Right.Blocks[op.Right].Kind != model.BlockParagraph {
			return fmt.Errorf("redline output for table/other block changes is not supported yet (block %d)", op.Right)
		}
	}

	zr, err := zip.OpenReader(left.Path)
	if err != nil {
		return fmt.Errorf("open %s: %w", left.Path, err)
	}
	defer zr.Close()

	var docXML []byte
	var otherFiles []*zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, oerr := f.Open()
			if oerr != nil {
				return fmt.Errorf("open word/document.xml: %w", oerr)
			}
			docXML, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return fmt.Errorf("read word/document.xml: %w", err)
			}
		} else {
			otherFiles = append(otherFiles, f)
		}
	}
	if docXML == nil {
		return fmt.Errorf("%s: word/document.xml not found", left.Path)
	}

	root, err := parseXML(docXML)
	if err != nil {
		return fmt.Errorf("parse document.xml: %w", err)
	}
	body := findChild(root, "body")
	if body == nil {
		return fmt.Errorf("document.xml has no w:body")
	}

	if err := applyChanges(body, left, cs); err != nil {
		return err
	}

	prefixes := collectPrefixes(docXML)
	outXML := serialize(root, prefixes)

	return createZip(outPath, otherFiles, outXML)
}

// ---------------------------------------------------------------------------
// Change application
// ---------------------------------------------------------------------------

type idGen struct{ n int }

func (g *idGen) next() string {
	g.n++
	return fmt.Sprintf("%d", 1000+g.n)
}

func applyChanges(body *node, left *model.Document, cs *model.ChangeSet) error {
	// Map ElemIndex -> original body element. ElemIndex counts only
	// w:p / w:tbl children, matching the extractor's traversal.
	byIndex := make(map[int]*node)
	elemIdx := 0
	for _, c := range body.children {
		switch c.name.Local {
		case "p", "tbl":
			byIndex[elemIdx] = c
			elemIdx++
		}
	}

	now := time.Now().UTC().Format(dateFmt)
	g := &idGen{}

	var newChildren []*node
	for _, op := range cs.Ops {
		switch op.Kind {
		case model.OpKeep:
			n := byIndex[op.Left]
			if n != nil {
				newChildren = append(newChildren, n)
			}
		case model.OpDelete:
			n := byIndex[op.Left]
			if n == nil {
				continue
			}
			markParagraphDeleted(n, g.next(), now)
			newChildren = append(newChildren, n)
		case model.OpInsert:
			rb := cs.Right.Blocks[op.Right]
			newChildren = append(newChildren, buildInsertedParagraph(rb, g.next(), now))
		case model.OpModify:
			lb := left.Blocks[op.Left]
			rb := cs.Right.Blocks[op.Right]
			orig := byIndex[op.Left]
			if orig == nil {
				continue
			}
			rebuildModifiedParagraph(orig, lb, rb, g, now)
			newChildren = append(newChildren, orig)
		}
	}

	// Preserve non-block body children (sectPr, etc.) at the end.
	for _, c := range body.children {
		if c.name.Local != "p" && c.name.Local != "tbl" {
			newChildren = append(newChildren, c)
		}
	}
	body.children = newChildren
	return nil
}

// markParagraphDeleted converts a paragraph's runs into deleted text
// and marks the paragraph mark itself as deleted, so Word treats the
// whole paragraph removal as one tracked change.
func markParagraphDeleted(p *node, id, now string) {
	// Paragraph-mark deletion lives in w:pPr/w:rPr/w:del.
	pPr := findChild(p, "pPr")
	if pPr == nil {
		pPr = wEl("pPr")
		p.children = append([]*node{pPr}, p.children...)
	}
	rPr := findChild(pPr, "rPr")
	if rPr == nil {
		rPr = wEl("rPr")
		pPr.children = append(pPr.children, rPr)
	}
	rPr.children = append(rPr.children, changeMark("del", id, now))

	// Wrap every run in w:del and rename w:t to w:delText.
	var out []*node
	for _, c := range p.children {
		if c.name.Local == "r" {
			renameTextElements(c, "t", "delText")
			d := changeMark("del", id, now)
			d.children = append(d.children, c)
			out = append(out, d)
		} else {
			out = append(out, c)
		}
	}
	p.children = out
}

// buildInsertedParagraph creates a new paragraph whose content and
// paragraph mark are tracked as insertions.
func buildInsertedParagraph(rb model.Block, id, now string) *node {
	p := wEl("p")

	pPr := wEl("pPr")
	if rb.Style != "" {
		pPr.children = append(pPr.children, wEl("pStyle", valAttr(rb.Style)))
	}
	rPr := wEl("rPr")
	rPr.children = append(rPr.children, changeMark("ins", id, now))
	pPr.children = append(pPr.children, rPr)
	p.children = append(p.children, pPr)

	if len(rb.Runs) > 0 {
		ins := changeMark("ins", id, now)
		for _, r := range rb.Runs {
			ins.children = append(ins.children, buildRun(r, false))
		}
		p.children = append(p.children, ins)
	}
	return p
}

// rebuildModifiedParagraph rewrites a paragraph in place: the original
// w:pPr is preserved, and the run content is replaced by keep/del/ins
// spans derived from a run-level diff of the two versions.
//
// v1 limitation: run properties are reconstructed from the extracted
// model, so exotic run content (hyperlinks, bookmarks, fields) inside
// a modified paragraph is lost. Unchanged paragraphs keep their
// original XML untouched.
func rebuildModifiedParagraph(orig *node, lb, rb model.Block, g *idGen, now string) {
	// Keep only the paragraph properties.
	var pPr *node
	for _, c := range orig.children {
		if c.name.Local == "pPr" {
			pPr = c
			break
		}
	}
	orig.children = nil
	if pPr != nil {
		orig.children = append(orig.children, pPr)
	}

	spans := runSpans(lb.Runs, rb.Runs)
	for _, sp := range spans {
		switch sp.kind {
		case spanKeep:
			orig.children = append(orig.children, buildRun(sp.lrun, false))
		case spanDel:
			d := changeMark("del", g.next(), now)
			for _, r := range sp.runs {
				d.children = append(d.children, buildRun(r, true))
			}
			orig.children = append(orig.children, d)
		case spanIns:
			ins := changeMark("ins", g.next(), now)
			for _, r := range sp.runs {
				ins.children = append(ins.children, buildRun(r, false))
			}
			orig.children = append(orig.children, ins)
		}
	}
}

// ---------------------------------------------------------------------------
// Run-level diff
// ---------------------------------------------------------------------------

type spanKind int

const (
	spanKeep spanKind = iota
	spanDel
	spanIns
)

type span struct {
	kind spanKind
	lrun model.Run // single run for spanKeep
	runs []model.Run
}

// runSpans diffs two run sequences (equality = text + formatting
// signature) and groups the result into keep/del/ins spans.
func runSpans(a, b []model.Run) []span {
	n, m := len(a), len(b)
	d := make([][]int32, n+1)
	for i := range d {
		d[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i].Signature() == b[j].Signature() {
				d[i][j] = d[i+1][j+1] + 1
			} else if d[i+1][j] >= d[i][j+1] {
				d[i][j] = d[i+1][j]
			} else {
				d[i][j] = d[i][j+1]
			}
		}
	}

	type step struct {
		kind spanKind
		l, r int
	}
	var steps []step
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i].Signature() == b[j].Signature():
			steps = append(steps, step{spanKeep, i, j})
			i++
			j++
		case d[i+1][j] >= d[i][j+1]:
			steps = append(steps, step{spanDel, i, -1})
			i++
		default:
			steps = append(steps, step{spanIns, -1, j})
			j++
		}
	}
	for ; i < n; i++ {
		steps = append(steps, step{spanDel, i, -1})
	}
	for ; j < m; j++ {
		steps = append(steps, step{spanIns, -1, j})
	}

	// Group consecutive steps of the same kind.
	var spans []span
	k := 0
	for k < len(steps) {
		kind := steps[k].kind
		var sp span
		sp.kind = kind
		for k < len(steps) && steps[k].kind == kind {
			s := steps[k]
			if kind == spanKeep {
				sp.lrun = a[s.l]
				sp.runs = append(sp.runs, a[s.l])
			} else if kind == spanDel {
				sp.runs = append(sp.runs, a[s.l])
			} else {
				sp.runs = append(sp.runs, b[s.r])
			}
			k++
		}
		spans = append(spans, sp)
	}
	return spans
}

// ---------------------------------------------------------------------------
// Node construction helpers
// ---------------------------------------------------------------------------

func wEl(local string, attrs ...xml.Attr) *node {
	return &node{name: xml.Name{Space: wordNS, Local: local}, attrs: attrs}
}

func valAttr(v string) xml.Attr {
	return xml.Attr{Name: xml.Name{Space: wordNS, Local: "val"}, Value: v}
}

// changeMark builds a w:del or w:ins element with tracking metadata.
func changeMark(kind, id, now string) *node {
	return wEl(kind,
		xml.Attr{Name: xml.Name{Space: wordNS, Local: "id"}, Value: id},
		xml.Attr{Name: xml.Name{Space: wordNS, Local: "author"}, Value: author},
		xml.Attr{Name: xml.Name{Space: wordNS, Local: "date"}, Value: now},
	)
}

// buildRun reconstructs a w:r element from the model. When delText is
// true the text node becomes w:delText (deleted text).
func buildRun(r model.Run, delText bool) *node {
	rn := wEl("r")

	var rPr *node
	ensure := func(local string) {
		if rPr == nil {
			rPr = wEl("rPr")
			rn.children = append(rn.children, rPr)
		}
	}
	if r.Bold {
		ensure("b")
		rPr.children = append(rPr.children, wEl("b"))
	}
	if r.Italic {
		ensure("i")
		rPr.children = append(rPr.children, wEl("i"))
	}
	if r.Underline {
		ensure("u")
		rPr.children = append(rPr.children, wEl("u", valAttr("single")))
	}
	if r.Strike {
		ensure("strike")
		rPr.children = append(rPr.children, wEl("strike"))
	}
	if r.Font != "" {
		ensure("rFonts")
		rPr.children = append(rPr.children, wEl("rFonts",
			xml.Attr{Name: xml.Name{Space: wordNS, Local: "ascii"}, Value: r.Font}))
	}
	if r.Size != "" {
		ensure("sz")
		rPr.children = append(rPr.children, wEl("sz", valAttr(r.Size)))
	}
	if r.Color != "" {
		ensure("color")
		rPr.children = append(rPr.children, wEl("color", valAttr(r.Color)))
	}

	tLocal := "t"
	if delText {
		tLocal = "delText"
	}
	t := wEl(tLocal, xml.Attr{Name: xml.Name{Space: xmlNS, Local: "space"}, Value: "preserve"})
	t.text = r.Text
	rn.children = append(rn.children, t)
	return rn
}

func findChild(n *node, local string) *node {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name.Local == local {
			return c
		}
	}
	return nil
}

// renameTextElements recursively renames elements with name `from` to
// `to` (used to convert w:t into w:delText inside deletions).
func renameTextElements(n *node, from, to string) {
	for _, c := range n.children {
		if c.name.Local == from && c.name.Space == wordNS {
			c.name.Local = to
		}
		renameTextElements(c, from, to)
	}
}

// ---------------------------------------------------------------------------
// Minimal XML DOM (stdlib only)
// ---------------------------------------------------------------------------

type node struct {
	name     xml.Name
	attrs    []xml.Attr
	children []*node
	text     string
}

// parseXML builds a DOM from bytes, skipping comments and PIs.
func parseXML(data []byte) (*node, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root *node
	var stack []*node
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name, attrs: t.Attr}
			if root == nil {
				root = n
			} else if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.children = append(top.children, n)
			}
			stack = append(stack, n)
		case xml.CharData:
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.text += string(t)
			}
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, fmt.Errorf("unexpected end element </%s>", t.Name.Local)
			}
			stack = stack[:len(stack)-1]
		default:
			// Comments, directives, PIs: dropped.
		}
	}
	if root == nil {
		return nil, fmt.Errorf("empty XML document")
	}
	return root, nil
}

// collectPrefixes maps namespace URLs to the prefixes declared on the
// document root. encoding/xml consumes xmlns declarations while
// parsing, so they are recovered by scanning the raw document header.
func collectPrefixes(raw []byte) map[string]string {
	prefixes := map[string]string{
		xmlNS: "xml",
	}
	header := raw
	if len(header) > 8192 {
		header = header[:8192]
	}
	for _, m := range xmlnsRe.FindAllSubmatch(header, -1) {
		prefixes[string(m[2])] = string(m[1])
	}
	return prefixes
}

var xmlnsRe = regexp.MustCompile(`xmlns:([A-Za-z_][A-Za-z0-9_.-]*)\s*=\s*"([^"]+)"`)

func prefixFor(space string, prefixes map[string]string) (string, error) {
	if space == "" {
		return "", nil
	}
	if p, ok := prefixes[space]; ok {
		return p, nil
	}
	if space == wordNS {
		return "w", nil
	}
	return "", fmt.Errorf("unknown namespace %q", space)
}

// serialize writes the DOM back to XML, restoring the XML declaration
// and re-declaring every namespace used in the tree. (encoding/xml
// consumes xmlns declarations during parsing, so the originals cannot
// be carried over; re-declaring on the root is equivalent.)
func serialize(root *node, prefixes map[string]string) []byte {
	used := collectSpaces(root)
	var decls []xml.Attr
	for space := range used {
		p, err := prefixFor(space, prefixes)
		if err != nil || p == "" {
			continue
		}
		decls = append(decls, xml.Attr{
			Name:  xml.Name{Space: "xmlns", Local: p},
			Value: space,
		})
	}
	sort.Slice(decls, func(i, j int) bool { return decls[i].Name.Local < decls[j].Name.Local })

	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	writeNode(&b, root, prefixes, decls)
	return b.Bytes()
}

// collectSpaces gathers the namespace URLs used by elements and
// attributes anywhere in the tree.
func collectSpaces(n *node) map[string]bool {
	used := map[string]bool{}
	var walk func(*node)
	walk = func(n *node) {
		if n.name.Space != "" {
			used[n.name.Space] = true
		}
		for _, a := range n.attrs {
			if a.Name.Space != "" && a.Name.Space != "xmlns" {
				used[a.Name.Space] = true
			}
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(n)
	return used
}

func writeNode(b *bytes.Buffer, n *node, prefixes map[string]string, decls []xml.Attr) {
	p, err := prefixFor(n.name.Space, prefixes)
	if err != nil {
		// Fall back to the word prefix rather than failing the whole
		// render over an exotic namespace.
		p = "w"
	}
	name := n.name.Local
	if p != "" {
		name = p + ":" + n.name.Local
	}

	b.WriteByte('<')
	b.WriteString(name)
	// The root carries the namespace declarations.
	if decls != nil {
		for _, a := range decls {
			b.WriteByte(' ')
			b.WriteString("xmlns")
			if a.Name.Local != "" {
				b.WriteByte(':')
				b.WriteString(a.Name.Local)
			}
			b.WriteString(`="`)
			xml.EscapeText(b, []byte(a.Value))
			b.WriteByte('"')
		}
		decls = nil
	}
	for _, a := range n.attrs {
		ap, err := prefixFor(a.Name.Space, prefixes)
		if err != nil {
			ap = ""
		}
		aname := a.Name.Local
		if ap != "" {
			aname = ap + ":" + a.Name.Local
		}
		b.WriteByte(' ')
		b.WriteString(aname)
		b.WriteString(`="`)
		xml.EscapeText(b, []byte(a.Value))
		b.WriteByte('"')
	}

	if len(n.children) == 0 {
		b.WriteByte('>')
		xml.EscapeText(b, []byte(n.text))
		b.WriteString("</")
		b.WriteString(name)
		b.WriteByte('>')
		return
	}

	b.WriteByte('>')
	for _, c := range n.children {
		writeNode(b, c, prefixes, nil)
	}
	b.WriteString("</")
	b.WriteString(name)
	b.WriteByte('>')
}

// ---------------------------------------------------------------------------
// Zip output
// ---------------------------------------------------------------------------

func createZip(outPath string, sources []*zip.File, docXML []byte) error {
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", outPath, err)
	}
	defer f.Close()

	out := zip.NewWriter(f)
	defer out.Close()

	for _, f := range sources {
		if err := copyZipEntry(out, f); err != nil {
			return err
		}
	}

	hdr := &zip.FileHeader{
		Name:   "word/document.xml",
		Method: zip.Deflate,
	}
	hdr.Modified = time.Now()
	w, err := out.CreateHeader(hdr)
	if err != nil {
		return err
	}
	if _, err := w.Write(docXML); err != nil {
		return err
	}
	return nil
}

func copyZipEntry(out *zip.Writer, src *zip.File) error {
	hdr := &zip.FileHeader{
		Name:   src.Name,
		Method: src.Method,
	}
	hdr.Modified = src.Modified
	w, err := out.CreateHeader(hdr)
	if err != nil {
		return err
	}
	r, err := src.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = io.Copy(w, r)
	return err
}
