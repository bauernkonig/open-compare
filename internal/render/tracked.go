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
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bauernkonig/open-compare/internal/model"
)

const (
	wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	relNS  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	xmlNS  = "http://www.w3.org/XML/1998/namespace"
)

const (
	author  = "doc_compare"
	dateFmt = "2006-01-02T15:04:05Z"
)

// CheckRedline checks representability before opening a save dialog or
// writing any output. Both the desktop preview and export use this check.
func CheckRedline(cs *model.ChangeSet) error {
	left := cs.Left
	if left.Format != "docx" {
		return fmt.Errorf("tracked-changes output requires a .docx left document, got %q", left.Format)
	}
	if left.DeletedTables || cs.Right.DeletedTables {
		return fmt.Errorf("resolve existing deleted Word tables before exporting another redline")
	}
	ops := paragraphOps(cs)
	marks := paragraphBreaks(ops)
	for i, op := range ops {
		if op.Kind == model.OpKeep {
			// A trailing insertion or deletion can put the break revision
			// on the preceding paragraph even when its text is unchanged.
			if marks[i] != "" && (left.Blocks[op.Left].Protected || cs.Right.Blocks[op.Right].Protected) {
				return fmt.Errorf("cannot change a paragraph mark inside a protected block content control")
			}
			continue
		}
		var a, b model.Block
		if op.Left >= 0 {
			a = left.Blocks[op.Left]
		}
		if op.Right >= 0 {
			b = cs.Right.Blocks[op.Right]
		}
		if err := checkContainer(a, b); err != nil {
			return err
		}
		if a.Kind == model.BlockTable || b.Kind == model.BlockTable {
			if err := checkTable(cs, op.Kind, op.Rows, a.Table, b.Table); err != nil {
				index := op.Left
				if index < 0 {
					index = op.Right
				}
				return fmt.Errorf("table #%d: %w", index, err)
			}
			continue
		}
		if a.Kind != model.BlockParagraph || b.Kind != model.BlockParagraph {
			return fmt.Errorf("unsupported block for tracked changes")
		}
		if err := checkParagraph(left, a, b); err != nil {
			if op.Left < 0 {
				return fmt.Errorf("insert right paragraph #%d: %w", op.Right, err)
			}
			return fmt.Errorf("%s left paragraph #%d: %w", op.Kind, op.Left, err)
		}
	}
	if left.PendingRevisions || cs.Right.PendingRevisions {
		return fmt.Errorf("resolve existing tracked changes in the input documents before exporting another redline")
	}
	return nil
}

func checkContainer(a, b model.Block) error {
	if a.Container != b.Container {
		return fmt.Errorf("cannot redline added, removed or changed block content controls")
	}
	if a.Protected || b.Protected {
		return fmt.Errorf("cannot edit a protected block content control")
	}
	return nil
}

func checkParagraph(left *model.Document, a, b model.Block) error {
	if err := checkContainer(a, b); err != nil {
		return err
	}
	if err := checkInline(a, b); err != nil {
		return err
	}
	for _, block := range []model.Block{a, b} {
		if block.Unsupported != "" {
			return fmt.Errorf("cannot safely preserve Word %s in an edited paragraph", block.Unsupported)
		}
		for _, run := range block.Runs {
			if run.Link.UnresolvedID != "" {
				return fmt.Errorf("cannot redline unresolved hyperlink %q", run.Link.UnresolvedID)
			}
		}
	}
	for _, run := range b.Runs {
		if run.Link.Target != "" && left.HyperlinkIDs[run.Link.Target] == "" {
			return fmt.Errorf("redlining a new external hyperlink destination is not supported")
		}
	}
	return nil
}

// TrackedChanges writes a tracked-changes copy of the left document
// containing all changes from cs. The left document must be .docx.
func TrackedChanges(left *model.Document, cs *model.ChangeSet, outPath string) error {
	if err := CheckRedline(cs); err != nil {
		return err
	}

	zr, err := zip.OpenReader(left.Path)
	if err != nil {
		return fmt.Errorf("open %s: %w", left.Path, err)
	}
	defer zr.Close()
	return Plan(cs).renderPackage(&zr.Reader, outPath)
}

// Write renders from the verified preview input. Do not
// reopen the path between verifying its contents and reading the ZIP.
func (plan *Redline) Write(zr *zip.Reader, outPath string) error {
	if err := CheckRedline(plan.cs); err != nil {
		return err
	}
	return plan.renderPackage(zr, outPath)
}

func (plan *Redline) renderPackage(zr *zip.Reader, outPath string) error {
	cs := plan.cs
	left := cs.Left
	var err error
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

	useCurrentRunProperties(body)
	if err := plan.applyChanges(body); err != nil {
		return err
	}

	outXML, err := serialize(root)
	if err != nil {
		return fmt.Errorf("serialize document.xml: %w", err)
	}

	return createZip(outPath, otherFiles, outXML, left.Path, cs.Right.Path)
}

// ---------------------------------------------------------------------------
// Change application
// ---------------------------------------------------------------------------

type revisions struct {
	nextID  int
	now     string
	linkIDs map[string]string
	formats map[*model.Run]*node
	layouts map[*model.Block]*node
}

func (r *revisions) mark(kind string) *node {
	r.nextID++
	return changeMark(kind, fmt.Sprint(r.nextID), r.now)
}

// The last paragraph has no following paragraph break. If both versions
// end with unpaired replacements, give their final text a shared paragraph
// so neither Accept nor Reject leaves a trailing empty paragraph. Keep
// the report's delete/insert classifications intact.
func paragraphOps(cs *model.ChangeSet) []model.Op {
	ops := cs.Ops
	last := len(ops) - 1
	if last < 1 || ops[last].Kind != model.OpInsert {
		return ops
	}
	i := last - 1
	for i >= 0 && ops[i].Kind == model.OpInsert {
		i--
	}
	if i < 0 || ops[i].Kind != model.OpDelete ||
		cs.Left.Blocks[ops[i].Left].Kind != model.BlockParagraph ||
		cs.Right.Blocks[ops[last].Right].Kind != model.BlockParagraph {
		return ops
	}
	result := slices.Clone(ops[:i])
	result = append(result, ops[i+1:last]...)
	return append(result, model.Op{Kind: model.OpModify, Left: ops[i].Left, Right: ops[last].Right,
		MovedFrom: ops[i].MovedFrom, MovedTo: ops[last].MovedTo})
}

// A paragraph immediately before a table has no following paragraph
// to merge into. Track the preceding break, as at the document end.
func paragraphBreaks(ops []model.Op) []string {
	marks := make([]string, len(ops))
	for i, op := range ops {
		if len(op.Rows) > 0 || (op.Kind != model.OpDelete && op.Kind != model.OpInsert) {
			continue
		}
		marks[i] = op.Kind.String()
		if i+1 < len(ops) && len(ops[i+1].Rows) == 0 {
			continue
		}
		before := i - 1
		for before >= 0 && marks[before] == marks[i] {
			before--
		}
		if before >= 0 && len(ops[before].Rows) == 0 && marks[before] == "" {
			marks[before] = marks[i]
			marks[i] = ""
		}
	}
	return marks
}

// Keep the outer index so insertions can sit beside a control while
// changes to its contents stay under the original sdtContent. Descend
// only through controls, never through a nested table or a paragraph.
type sourceNode struct {
	node  *node
	outer int
}

func indexChildren(parent *node, tags ...string) []sourceNode {
	var sources []sourceNode
	var visit func(*node, int)
	visit = func(n *node, outer int) {
		if slices.Contains(tags, n.name.Local) {
			sources = append(sources, sourceNode{n, outer})
		} else if n.name.Local == "sdt" {
			if content := findChild(n, "sdtContent"); content != nil {
				for _, child := range content.children {
					visit(child, outer)
				}
			}
		}
	}
	for i, child := range parent.children {
		visit(child, i)
	}
	return sources
}

func (plan *Redline) applyChanges(body *node) error {
	cs, left := plan.cs, plan.cs.Left
	rev := &revisions{nextID: 1000, now: time.Now().UTC().Format(dateFmt), linkIDs: left.HyperlinkIDs}
	sources := indexChildren(body, "p", "tbl")
	if len(sources) != len(left.Blocks) {
		return fmt.Errorf("original document changed: unexpected block count")
	}
	// A destination may precede its source. Capture both the formatting
	// and the paragraph layout before any revision marks are applied.
	rev.layouts = make(map[*model.Block]*node)
	for _, op := range plan.ops {
		if len(op.MovedFrom) != 0 {
			block := &left.Blocks[op.Left]
			p := sources[op.Left].node
			if err := rev.indexFormats(p, *block); err != nil {
				return err
			}
			rev.layouts[block] = movedProperties(p)
		}
	}
	var result []*node
	consumed := 0
	marks := paragraphBreaks(plan.ops)
	for i, op := range plan.ops {
		mark := marks[i]
		if op.Kind == model.OpInsert {
			var added *node
			var err error
			if cs.Right.Blocks[op.Right].Kind == model.BlockTable {
				added, err = plan.applyTable(rev, nil, op.Rows, nil, cs.Right.Blocks[op.Right].Table)
			} else {
				block := &cs.Right.Blocks[op.Right]
				added, err = rev.insertParagraph(*block, plan.edits[block], rev.layouts[plan.movedParagraphs[block]])
				if err == nil && mark == "insert" {
					rev.markBreak(added, "ins")
				}
			}
			if err != nil {
				return fmt.Errorf("insert block %d: %w", op.Right, err)
			}
			result = append(result, added)
			continue
		}
		src := sources[op.Left]
		if src.outer >= consumed {
			result = append(result, body.children[consumed:src.outer+1]...)
			consumed = src.outer + 1
		} else if i > 0 && plan.ops[i-1].Kind == model.OpInsert {
			return fmt.Errorf("cannot insert between blocks of a Word content control")
		}
		p := src.node
		if left.Blocks[op.Left].Kind == model.BlockTable {
			if op.Kind != model.OpKeep {
				var right *model.Table
				if op.Right >= 0 {
					right = cs.Right.Blocks[op.Right].Table
				}
				if _, err := plan.applyTable(rev, p, op.Rows, left.Blocks[op.Left].Table, right); err != nil {
					return fmt.Errorf("table #%d: %w", op.Left, err)
				}
			}
			continue
		}
		switch op.Kind {
		case model.OpDelete:
			block := &left.Blocks[op.Left]
			if regions := plan.edits[block]; regions != nil {
				if err := rev.rebuildContent(p, *block, regions); err != nil {
					return err
				}
			} else {
				rev.deleteRuns(p)
			}
		case model.OpModify:
			lb, rb := &left.Blocks[op.Left], &cs.Right.Blocks[op.Right]
			if err := plan.modify(rev, p, lb, rb); err != nil {
				return fmt.Errorf("modify block %d: %w", op.Left, err)
			}
		}
		switch mark {
		case "insert":
			rev.markBreak(p, "ins")
		case "delete":
			rev.markBreak(p, "del")
		}
	}
	body.children = append(result, body.children[consumed:]...)
	return nil
}

func paragraphProperties(p *node) *node {
	if props := findChild(p, "pPr"); props != nil {
		return props
	}
	props := wEl("pPr")
	p.children = append([]*node{props}, p.children...)
	return props
}

func (r *revisions) markBreak(p *node, kind string) {
	props := paragraphProperties(p)
	runProps := findChild(props, "rPr")
	if runProps == nil {
		runProps = wEl("rPr")
		pos := len(props.children)
		for i, c := range props.children {
			if c.name.Local == "sectPr" || c.name.Local == "pPrChange" {
				pos = i
				break
			}
		}
		props.children = slices.Insert(props.children, pos, runProps)
	}
	runProps.children = slices.Insert(runProps.children, 0, r.mark(kind))
}

func (r *revisions) deleteRuns(parent *node) {
	for i, c := range parent.children {
		switch c.name.Local {
		case "r":
			renameTextElements(c, "t", "delText")
			del := r.mark("del")
			del.children = []*node{c}
			parent.children[i] = del
		case "hyperlink", "ins":
			r.deleteRuns(c)
		}
	}
}

func (r *revisions) insertParagraph(b model.Block, regions []region, moved *node) (*node, error) {
	p := wEl("p")
	if moved != nil {
		p.children = []*node{moved}
	} else {
		p = withProperties("p", b.Properties)
		props := paragraphProperties(p)
		if b.Style != "" {
			props.children = slices.Insert(props.children, 0, wEl("pStyle", valAttr(b.Style)))
		}
	}
	if regions != nil {
		return p, r.appendSpans(p, regions[0].content)
	}
	return p, r.appendSpans(p, []span{{kind: spanIns, runs: b.Runs}})
}

func (r *revisions) modifyParagraph(p *node, left, right model.Block, regions []region, moved *node) error {
	if left.Style != right.Style || moved != nil {
		props := paragraphProperties(p)
		if findChild(props, "pPrChange") != nil {
			return fmt.Errorf("resolve the existing paragraph property revision before changing its style")
		}
		// Store the previous paragraph properties for Reject. Paragraph
		// mark formatting and section properties are tracked separately.
		old := wEl("pPr")
		var current []*node
		if moved != nil {
			// A move into a shared final paragraph replaces the layout,
			// while rejecting the change must recover the previous one.
			for _, prop := range moved.children {
				if prop.name.Local != "rPr" {
					current = append(current, prop)
				}
			}
		} else if right.Style != "" {
			current = append(current, wEl("pStyle", valAttr(right.Style)))
		}
		for _, prop := range props.children {
			if prop.name.Local != "rPr" && prop.name.Local != "sectPr" {
				old.children = append(old.children, prop)
			}
			if prop.name.Local == "rPr" || prop.name.Local == "sectPr" || moved == nil && prop.name.Local != "pStyle" {
				current = append(current, prop)
			}
		}
		change := r.mark("pPrChange")
		change.children = []*node{old}
		props.children = append(current, change)
	}
	if slices.Equal(left.Runs, right.Runs) && slices.Equal(left.Inline, right.Inline) {
		return nil
	}
	if err := r.indexFormats(p, left); err != nil {
		return err
	}
	return r.rebuildContent(p, left, regions)
}

// Hyperlinks contain revision marks, which in turn contain the runs.
// Never copy a relationship ID from the other package. The same ID can
// point at an entirely different destination in the original document.
func (r *revisions) appendSpans(p *node, spans []span) error {
	var previous model.Hyperlink
	parent := p
	for _, sp := range spans {
		var revision *node
		kind := "ins"
		if sp.kind == spanDel {
			kind = "del"
		}
		var start, end *node
		if sp.moveID != 0 {
			kind, start, end = r.moveMarkers(sp)
			p.children = append(p.children, start)
			parent, previous = p, model.Hyperlink{}
		}
		for i, run := range sp.runs {
			if link := run.Link; link != previous {
				parent = p
				revision = nil
				if link.UnresolvedID != "" {
					return fmt.Errorf("cannot redline unresolved hyperlink %q", link.UnresolvedID)
				}
				if link != (model.Hyperlink{}) {
					parent = wEl("hyperlink")
					if link.Target != "" {
						id := r.linkIDs[link.Target]
						if id == "" {
							return fmt.Errorf("redlining a new external hyperlink destination is not supported")
						}
						parent.attrs = append(parent.attrs, xml.Attr{Name: xml.Name{Space: relNS, Local: "id"}, Value: id})
					}
					if link.Anchor != "" {
						parent.attrs = append(parent.attrs, xml.Attr{Name: xml.Name{Space: wordNS, Local: "anchor"}, Value: link.Anchor})
					}
					p.children = append(p.children, parent)
				}
				previous = link
			}
			dest := parent
			if sp.kind != spanKeep {
				if revision == nil {
					revision = r.mark(kind)
					parent.children = append(parent.children, revision)
				}
				dest = revision
			}
			var props *node
			if sp.origins != nil {
				props = r.formats[sp.origins[i]]
			}
			dest.children = append(dest.children, buildRun(run, kind == "del", props))
		}
		if end != nil {
			p.children = append(p.children, end)
			parent, previous = p, model.Hyperlink{}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Paragraph diff (token + character)
// ---------------------------------------------------------------------------

type spanKind uint8

const (
	spanKeep spanKind = iota
	spanDel
	spanIns
)

type span struct {
	moveID  int
	kind    spanKind
	runs    []model.Run  // consecutive same-kind segments, coalesced by formatting
	origins []*model.Run // parallel references into the original, when available
}

// runSpans diffs two run sequences via a two-level token + character
// diff (see charSpans) and groups the result into keep/del/ins spans.
// It falls back to whole-run diffing only when the token DP table
// would exceed maxSpanDPCells.
func runSpans(a, b []model.Run) []span {
	if spans, ok := charSpans(a, b); ok {
		return spans
	}
	return runSpansCoarse(a, b)
}

// token is a maximal run of characters sharing both a character class
// (word, digits, whitespace, or other) and a formatting. The paragraph diff
// works at token granularity first so unchanged words are never
// stitched together through interior letter matches (e.g. "uary"
// matching across January/February). Separating digits also lets the
// unchanged suffix of an ordinal such as "45th" match independently.
type token struct {
	run model.Run // Text is the token text; other fields are formatting
	cls int
}

const (
	classWord = iota
	classDigit
	classSpace
	classOther
)

func charClass(ch rune) int {
	switch {
	case unicode.IsSpace(ch):
		return classSpace
	case unicode.IsDigit(ch):
		return classDigit
	case unicode.IsLetter(ch):
		return classWord
	default:
		return classOther
	}
}

func tokenizeRuns(runs []model.Run) []token {
	// Avoid repeatedly copying the full formatting of every token as
	// the slice grows. Cap the estimate for long, unbroken strings.
	size := 0
	for i := range runs {
		size += len(runs[i].Text)
	}
	toks := make([]token, 0, min(4096, size/2+4))
	var text strings.Builder
	for _, r := range runs {
		for _, ch := range r.Text {
			cls := charClass(ch)
			n := len(toks)
			// Adjacent punctuation has independent meaning, as in "),".
			if n == 0 || cls == classOther || toks[n-1].cls != cls || !sameFormat(toks[n-1].run, r) {
				if n > 0 {
					toks[n-1].run.Text = text.String()
					text.Reset()
				}
				toks = append(toks, token{run: r, cls: cls})
			}
			text.WriteRune(ch)
		}
	}
	if len(toks) > 0 {
		toks[len(toks)-1].run.Text = text.String()
	}
	return toks
}

func sameFormat(a, b model.Run) bool {
	a.Text, b.Text = "", ""
	return a == b
}

// charRefineThreshold is the minimum similarity for refining nonnumeric
// tokens. Dissimilar words are replaced whole.
const charRefineThreshold = 0.6

func refineTokenPair(a, b token) bool {
	if a.cls != b.cls || !sameFormat(a.run, b.run) {
		return false
	}
	x, y := a.run.Text, b.run.Text
	if !fitsSpanTable(utf8.RuneCountInString(x), utf8.RuneCountInString(y)) {
		return false
	}
	if a.cls == classDigit {
		return true
	}
	// The shared ending of spelled-out tens can overwhelm the difference
	// in value. Keep "fortieth" → "thirtieth" a whole-word replacement.
	if a.cls == classWord && strings.HasSuffix(strings.ToLower(x), "tieth") &&
		strings.HasSuffix(strings.ToLower(y), "tieth") && !strings.EqualFold(x, y) {
		return false
	}
	return levenshteinSimilarity(x, y) >= charRefineThreshold
}

// levenshteinSimilarity returns 1 - editDistance/max(len(a), len(b))
// over runes, in [0, 1].
func levenshteinSimilarity(a, b string) float64 {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 && len(br) == 0 {
		return 1
	}
	if len(ar) == 0 || len(br) == 0 {
		return 0
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i, ca := range ar {
		cur[0] = i + 1
		for j, cb := range br {
			cost := 0
			if ca != cb {
				cost = 1
			}
			cur[j+1] = min(prev[j+1]+1, cur[j]+1, prev[j]+cost)
		}
		prev, cur = cur, prev
	}
	return 1 - float64(prev[len(br)])/float64(max(len(ar), len(br)))
}

// Bound every comparison level, including the whole-run fallback.
// Include the sentinel row and column and avoid multiplying input lengths.
const maxSpanDPCells = 25_000_000

func fitsSpanTable(n, m int) bool {
	return n < maxSpanDPCells && m < maxSpanDPCells/(n+1)
}

type spanStep struct {
	kind spanKind
	l, r int // -1 when the step does not consume this side
}

// A word is a better anchor than an interword space. Punctuation
// separates digit groups: in 4.5 → 5.0 the decimal point stays put.
func tokenWeight(t token) int32 {
	switch t.cls {
	case classSpace:
		if wordSpaces(t.run.Text) {
			return 1
		}
	case classDigit:
		return 2
	}
	return 3
}

func commonEnds[T comparable](a, b []T) (p, s int) {
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	return p, s
}

// Tokens, characters and whole runs share the same LCS tie breaking.
// Strip equal ends before allocating a single table. A pure insertion
// or deletion needs no table, regardless of length.
func spanSteps[T comparable](a, b []T, weight func(T) int32) ([]spanStep, bool) {
	p, s := commonEnds(a, b)
	return denseSteps(a[p:len(a)-s], b[p:len(b)-s], p, s, weight)
}

func denseSteps[T comparable](a, b []T, p, s int, weight func(T) int32) ([]spanStep, bool) {
	n, m := len(a), len(b)
	var d []int32
	if n > 0 && m > 0 {
		if !fitsSpanTable(n, m) {
			return nil, false
		}
		d = make([]int32, (n+1)*(m+1))
		for i := n - 1; i >= 0; i-- {
			score := int32(1)
			if weight != nil {
				score = weight(a[i])
			}
			for j := m - 1; j >= 0; j-- {
				k := i*(m+1) + j
				if a[i] == b[j] {
					d[k] = d[k+m+2] + score
				} else {
					d[k] = max(d[k+m+1], d[k+1])
				}
			}
		}
	}
	return traceSteps(n, m, p, s, func(i, j int) spanKind {
		k := i*(m+1) + j
		switch {
		case i < n && j < m && a[i] == b[j]:
			return spanKeep
		case j == m || (i < n && d[k+m+1] >= d[k+1]):
			return spanDel
		default:
			return spanIns
		}
	}), true
}

// Both aligners return indices in the original (untrimmed) sequences.
func traceSteps(n, m, p, s int, direction func(i, j int) spanKind) []spanStep {
	steps := make([]spanStep, 0, p+n+m+s)
	for i := range p {
		steps = append(steps, spanStep{spanKeep, i, i})
	}
	for i, j := 0, 0; i < n || j < m; {
		switch direction(i, j) {
		case spanKeep:
			steps = append(steps, spanStep{spanKeep, p + i, p + j})
			i++
			j++
		case spanDel:
			steps = append(steps, spanStep{spanDel, p + i, -1})
			i++
		case spanIns:
			steps = append(steps, spanStep{spanIns, -1, p + j})
			j++
		}
	}
	for i := range s {
		steps = append(steps, spanStep{spanKeep, p + n + i, p + m + i})
	}
	return steps
}

// Interword spaces can belong to both readings of a replacement. Tabs
// and line breaks, even when surrounded by changes, remain boundaries.
func wordSpaces(text string) bool {
	for _, r := range text {
		if !unicode.Is(unicode.Zs, r) {
			return false
		}
	}
	return text != ""
}

// A one-sided edit can have several equivalent locations among repeated
// tokens. Move a keep only onto an identical token (including its style)
// so the displayed change contains the complete clause or reference.
func placeTokenEdits(steps []spanStep, a, b []token) {
	for i := 0; i < len(steps); {
		if steps[i].kind == spanKeep {
			i++
			continue
		}
		start := i
		for i < len(steps) && steps[i].kind != spanKeep {
			i++
		}
		kind := steps[start].kind
		if steps[i-1].kind != kind {
			continue // a two-sided replacement
		}
		side, at := a, steps[start].l
		if kind == spanIns {
			side, at = b, steps[start].r
		}
		n := i - start
		end := at + n
		// Exchange the matching steps with one end of the edit. The
		// longer side's token indexes already have the correct order.
		swap := func(keep, change int) {
			k, c := &steps[keep], &steps[change]
			k.kind, c.kind = kind, spanKeep
			if kind == spanIns {
				k.l, c.l = c.l, k.l
			} else {
				k.r, c.r = c.r, k.r
			}
		}
		// When a word repeats, keep the first copy in its context.
		if n == 2 && i+2 < len(steps) && steps[i+1].kind == spanKeep && steps[i+2].kind == spanKeep &&
			wordSpaces(side[at].run.Text) && side[at+1].cls == classWord &&
			slices.Equal(side[at:end], side[end:end+2]) && side[at] == side[end+2] {
			swap(i, start)
			swap(i+1, start+1)
			swap(i+2, i)
			i += 3
			continue
		}
		if start == 0 || steps[start-1].kind != spanKeep || side[at-1] != side[end-1] {
			continue
		}
		last := side[end-1].run.Text
		switch {
		case last == "(" || last == "[" || last == "{":
			// Section 3.2(g) → 3.2(c)(g) adds "(c)", not "c)(".
			swap(start-1, i-1)
		case wordSpaces(last) && start >= 2 && steps[start-2].kind == kind:
			// Join the comma and the rest of ", at its discretion,".
			swap(start-1, i-1)
		case n >= 3 && start >= 3 && steps[start-2].kind == spanKeep && steps[start-3].kind == spanKeep &&
			wordSpaces(last) && wordSpaces(side[end-3].run.Text) &&
			slices.Equal(side[at-3:at], side[end-3:end]):
			// Keep the conjunction attached to the following clause.
			switch strings.ToLower(side[end-2].run.Text) {
			case "and", "or", "nor", "but":
				for k := 1; k <= 3; k++ {
					swap(start-k, i-k)
				}
			}
		}
	}
}

// charSpans computes a two-level edit script between two run
// sequences: a token-level LCS first (see token), then character-level
// refinement inside matching-format digit pairs and similar words.
// Returns ok=false when the token middle (after trimming the common
// prefix and suffix) exceeds maxSpanDPCells.
func charSpans(a, b []model.Run) ([]span, bool) {
	ta, tb := tokenizeRuns(a), tokenizeRuns(b)

	steps, ok := tokenSteps(ta, tb)
	if !ok {
		return nil, false
	}
	placeTokenEdits(steps, ta, tb)

	// Coalesce consecutive edits without copying the entire prefix
	// on every append in a long unchanged or one-sided paragraph.
	var spans []span
	var text strings.Builder
	coalesce := func(kind spanKind, r model.Run) {
		n := len(spans)
		if n == 0 || spans[n-1].kind != kind || !sameFormat(spans[n-1].runs[0], r) {
			text.Reset()
			spans = append(spans, span{kind: kind, runs: []model.Run{r}})
		}
		text.WriteString(r.Text)
		spans[len(spans)-1].runs[0].Text = text.String()
	}

	// LCS can match spaces between otherwise unrelated words. Buffer both
	// readings so "in accordance with" → "pursuant to" stays one replacement.
	var deleted, inserted, spaces []model.Run
	flush := func() {
		// An extra word can align the following space with an internal one,
		// e.g. "to " → "accordance with ". Keep the common trailing space.
		d, i := len(deleted), len(inserted)
		for d > 0 && i > 0 && deleted[d-1] == inserted[i-1] && wordSpaces(deleted[d-1].Text) {
			d--
			i--
		}
		for _, r := range deleted[:d] {
			coalesce(spanDel, r)
		}
		for _, r := range inserted[:i] {
			coalesce(spanIns, r)
		}
		for _, r := range deleted[d:] {
			coalesce(spanKeep, r)
		}
		for _, r := range spaces {
			coalesce(spanKeep, r)
		}
		deleted, inserted, spaces = deleted[:0], inserted[:0], spaces[:0]
	}
	appendRun := func(kind spanKind, r model.Run) {
		if kind == spanKeep {
			if len(deleted) > 0 || len(inserted) > 0 {
				if wordSpaces(r.Text) {
					spaces = append(spaces, r)
					return
				}
				flush()
			}
			coalesce(spanKeep, r)
			return
		}
		if len(spaces) > 0 {
			// Leave the gap between two pure insertions or two pure
			// deletions untouched. Only replacements need both copies.
			if (kind == spanDel && len(inserted) == 0) || (kind == spanIns && len(deleted) == 0) {
				flush()
			} else {
				deleted = append(deleted, spaces...)
				inserted = append(inserted, spaces...)
				spaces = spaces[:0]
			}
		}
		if kind == spanDel {
			deleted = append(deleted, r)
		} else {
			inserted = append(inserted, r)
		}
	}
	for i := 0; i < len(steps); {
		if steps[i].kind == spanKeep {
			appendRun(spanKeep, ta[steps[i].l].run)
			i++
			continue
		}
		var dels, ins []int
		for i < len(steps) && steps[i].kind != spanKeep {
			if steps[i].kind == spanDel {
				dels = append(dels, steps[i].l)
			} else {
				ins = append(ins, steps[i].r)
			}
			i++
		}
		for k := 0; k < min(len(dels), len(ins)); k++ {
			emitTokenPair(ta[dels[k]], tb[ins[k]], appendRun)
		}
		for _, di := range dels[min(len(dels), len(ins)):] {
			appendRun(spanDel, ta[di].run)
		}
		for _, ii := range ins[min(len(dels), len(ins)):] {
			appendRun(spanIns, tb[ii].run)
		}
	}
	flush()
	return spans, true
}

func emitTokenPair(left, right token, emit func(spanKind, model.Run)) {
	a, b := left.run, right.run
	if !refineTokenPair(left, right) {
		emit(spanDel, a)
		emit(spanIns, b)
		return
	}

	ar, br := []rune(a.Text), []rune(b.Text)
	// Compare equal-width numbers by place. A transposition like 25 → 52
	// should replace both digits, not keep a digit that moved.
	if left.cls == classDigit && len(ar) == len(br) {
		for i := 0; i < len(ar); {
			equal := ar[i] == br[i]
			j := i + 1
			for j < len(ar) && (ar[j] == br[j]) == equal {
				j++
			}
			a.Text = string(ar[i:j])
			if equal {
				emit(spanKeep, a)
			} else {
				emit(spanDel, a)
				b.Text = string(br[i:j])
				emit(spanIns, b)
			}
			i = j
		}
		return
	}

	// The full matrix fits, so the trimmed character diff also fits.
	steps, _ := spanSteps(ar, br, nil)
	for len(steps) > 0 {
		first := steps[0]
		n := 1
		for n < len(steps) && steps[n].kind == first.kind {
			n++
		}
		r := a
		if first.kind == spanIns {
			r = b
			r.Text = string(br[first.r : first.r+n])
		} else {
			r.Text = string(ar[first.l : first.l+n])
		}
		emit(first.kind, r)
		steps = steps[n:]
	}
}

// Fall back to replacing the whole region if even the whole-run
// alignment exceeds the budget. Keep both input sequences intact.
func runSpansCoarse(a, b []model.Run) []span {
	steps, ok := spanSteps(a, b, nil)
	if !ok {
		return []span{{kind: spanDel, runs: a}, {kind: spanIns, runs: b}}
	}
	var spans []span
	for _, step := range steps {
		if len(spans) == 0 || spans[len(spans)-1].kind != step.kind {
			spans = append(spans, span{kind: step.kind})
		}
		sp := &spans[len(spans)-1]
		if step.kind == spanIns {
			sp.runs = append(sp.runs, b[step.r])
		} else {
			sp.runs = append(sp.runs, a[step.l])
		}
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

// A grid snapshot uses CT_Markup, which carries an ID alone.
func changeMark(kind, id, now string) *node {
	key := xml.Attr{Name: xml.Name{Space: wordNS, Local: "id"}, Value: id}
	if kind == "tblGridChange" {
		return wEl(kind, key)
	}
	return wEl(kind, key,
		xml.Attr{Name: xml.Name{Space: wordNS, Local: "author"}, Value: author},
		xml.Attr{Name: xml.Name{Space: wordNS, Local: "date"}, Value: now},
	)
}

// buildRun reconstructs a w:r element from the model. When delText is
// true the text node becomes w:delText (deleted text).
func buildRun(r model.Run, delText bool, original *node) *node {
	rn := wEl("r")
	if original != nil {
		rn.children = append(rn.children, original)
	} else if props := runProperties(r); props != nil {
		rn.children = append(rn.children, props)
	}

	tLocal := "t"
	if delText {
		tLocal = "delText"
	}
	// Word represents tabs and manual line breaks as run children.
	for text := r.Text; text != ""; {
		i := strings.IndexAny(text, "\t\n")
		if i < 0 {
			i = len(text)
		}
		if i > 0 {
			t := wEl(tLocal, xml.Attr{Name: xml.Name{Space: xmlNS, Local: "space"}, Value: "preserve"})
			t.text = text[:i]
			rn.children = append(rn.children, t)
		}
		if i == len(text) {
			break
		}
		tag := "br"
		if text[i] == '\t' {
			tag = "tab"
		}
		rn.children = append(rn.children, wEl(tag))
		text = text[i+1:]
	}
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

// encoding/xml retains namespace declarations as attributes but expands
// element and attribute names to URIs. Keep every declaration in its original
// scope. Word also looks up prefixes in values (mc:Ignorable, Requires, etc.).
type namespaces []xml.Attr

func (ns namespaces) qualified(name xml.Name, attr bool) (string, error) {
	switch name.Space {
	case "":
		return name.Local, nil
	case "xml", xmlNS:
		return "xml:" + name.Local, nil
	case "xmlns":
		return "xmlns:" + name.Local, nil
	}
	for i := len(ns) - 1; i >= 0; i-- {
		d := ns[i]
		if d.Value != name.Space {
			continue
		}
		if slices.ContainsFunc(ns[i+1:], func(other xml.Attr) bool { return other.Name == d.Name }) {
			continue // a closer declaration rebound this prefix
		}
		if d.Name.Space == "xmlns" {
			return d.Name.Local + ":" + name.Local, nil
		}
		if !attr { // default namespaces never apply to attributes
			return name.Local, nil
		}
	}
	return "", fmt.Errorf("no namespace binding for %v", name)
}

func serialize(root *node) ([]byte, error) {
	// A newly added revision or link may need a prefixed attribute even
	// when the source used a default namespace or only local declarations.
	for _, binding := range []xml.Attr{
		{Name: xml.Name{Space: "xmlns", Local: "w"}, Value: wordNS},
		{Name: xml.Name{Space: "xmlns", Local: "r"}, Value: relNS},
	} {
		if !slices.ContainsFunc(root.attrs, func(a xml.Attr) bool {
			return a.Name == binding.Name || a.Name.Space == "xmlns" && a.Value == binding.Value
		}) {
			root.attrs = append(root.attrs, binding)
		}
	}

	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	if err := writeNode(&b, root, nil); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeNode(b *bytes.Buffer, n *node, ns namespaces) error {
	for _, a := range n.attrs {
		if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
			ns = append(ns, a)
		}
	}
	name, err := ns.qualified(n.name, false)
	if err != nil {
		return err
	}
	b.WriteByte('<')
	b.WriteString(name)
	for _, a := range n.attrs {
		key, err := ns.qualified(a.Name, true)
		if err != nil {
			return err
		}
		b.WriteByte(' ')
		b.WriteString(key)
		b.WriteString(`="`)
		xml.EscapeText(b, []byte(a.Value))
		b.WriteByte('"')
	}
	b.WriteByte('>')
	if len(n.children) == 0 {
		xml.EscapeText(b, []byte(n.text))
	}
	for _, c := range n.children {
		if err := writeNode(b, c, ns); err != nil {
			return err
		}
	}
	b.WriteString("</")
	b.WriteString(name)
	b.WriteByte('>')
	return nil
}
