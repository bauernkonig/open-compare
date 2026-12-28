// Package model defines the shared data types used by the extractor,
// diff engine, report generator, and redline renderer.
package model

import (
	"encoding/xml"
	"iter"
	"strconv"
	"strings"
)

// BlockKind identifies the type of top-level document content.
type BlockKind int

const (
	// BlockParagraph is a single paragraph (w:p / text paragraph).
	BlockParagraph BlockKind = iota
	// BlockTable is one table, including the paragraphs in its cells.
	BlockTable
	// BlockOther covers any other top-level element we do not model yet.
	BlockOther
)

// Hyperlink describes a run's destination independently of package-local
// relationship IDs. A broken reference still has comparable display text.
type Hyperlink struct {
	Anchor       string
	Target       string
	UnresolvedID string
}

// Run is a contiguous span of text sharing the same formatting.
type Run struct {
	Text      string
	Link      Hyperlink
	Style     string // character style ID, e.g. Hyperlink
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	Font      string // primary ascii font name, empty if unknown
	Size      string // raw font size value in half-points, empty if unknown
	Color     string // hex color without '#', empty if unknown
}

// Signature returns a stable string describing the run's formatting.
// The structural diff strategy uses this to detect format-only changes.
func (r Run) Signature() string {
	var b strings.Builder
	b.WriteString(r.Text)
	if r.Link != (Hyperlink{}) {
		b.WriteString("|link=" + strconv.Quote(r.Link.Target) + strconv.Quote(r.Link.Anchor) + strconv.Quote(r.Link.UnresolvedID))
	}
	if r.Style != "" {
		b.WriteString("|style=" + strconv.Quote(r.Style))
	}
	if r.Bold {
		b.WriteString("|b")
	}
	if r.Italic {
		b.WriteString("|i")
	}
	if r.Underline {
		b.WriteString("|u")
	}
	if r.Strike {
		b.WriteString("|s")
	}
	b.WriteString("|font=")
	b.WriteString(r.Font)
	b.WriteString("|sz=")
	b.WriteString(r.Size)
	b.WriteString("|color=")
	b.WriteString(r.Color)
	return b.String()
}

// Inline identifies a Word bookmark boundary, field control, instruction
// or content control. The original XML lives in the source package.
// Simple fields and inline content controls can own visible runs.
type Inline struct {
	Kind  string
	Value string // bookmark name, field instruction/type or control definition
	At    int    // index before the first visible run
	Count int    // number of visible runs inside the marker
	Child int    // child of the current paragraph or sdtContent, excluding pPr, -1 if unsupported
}

// SameInline reports whether both paragraphs have the same ordered
// definitions. Edits can move their positions and change field results.
func SameInline(a, b []Inline) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].Value != b[i].Value {
			return false
		}
	}
	return true
}

// Table retains Word's physical row and cell order at every nesting level.
type Table struct {
	Rows          [][]Cell
	Properties    []WordProperty // table properties and column grid
	RowProperties [][]WordProperty
	PendingRows   bool
}

// WordProperty holds only layout properties needed to construct newly
// inserted elements. It never holds the other package's relationship IDs.
type WordProperty struct {
	Name     string
	Attrs    []xml.Attr
	Children []WordProperty
}

type Cell struct {
	Container  string // enclosing row and cell controls, separate from block controls
	Protected  bool
	Blocks     []Block // paragraphs and nested tables in document order
	Properties []WordProperty
	ColumnSpan int    // optional horizontal span for the review grid
	RowSpan    int    // -1 for the empty continuation of a vertical merge
	Geometry   string // Word merge and grid offsets, independent of column widths
}

// Paragraphs anchor nested tables. A whole table can be marked through
// its rows without touching the paragraphs on either side.
func (c Cell) ParagraphCount() int {
	count := 0
	for i := range c.Blocks {
		if c.Blocks[i].Kind == BlockParagraph {
			count++
		}
	}
	return count
}

// SameLayout is required for positional edits. Never align text across
// cell boundaries, or treat a missing paragraph as an empty paragraph.
func (t *Table) SameLayout(other *Table) bool {
	if t == nil || other == nil || len(t.Rows) != len(other.Rows) {
		return false
	}
	for i, row := range t.Rows {
		if len(row) != len(other.Rows[i]) {
			return false
		}
		for j, cell := range row {
			b := other.Rows[i][j]
			if cell.Geometry != b.Geometry || cell.ParagraphCount() != b.ParagraphCount() {
				return false
			}
		}
	}
	return true
}

// CanAlignRows allows row insertions and deletions in a uniform grid.
// A different column layout calls for a replacement table. In particular,
// never pair rows across vertical merge boundaries.
func (t *Table) CanAlignRows(other *Table) bool {
	if t == nil || other == nil || len(t.Rows) == 0 || len(other.Rows) == 0 {
		return false
	}
	if t.SameLayout(other) {
		return true
	}
	return t.Uniform() && other.Uniform() && len(t.Rows[0]) == len(other.Rows[0])
}

// Uniform reports whether moving an entire row preserves the column grid.
func (t *Table) Uniform() bool {
	for _, row := range t.Rows {
		if len(row) != len(t.Rows[0]) {
			return false
		}
		for _, cell := range row {
			if cell.Geometry != "" {
				return false
			}
		}
	}
	return true
}

// Block is a top-level unit of document content or a paragraph or table in a cell.
type Block struct {
	Kind   BlockKind
	Text   string // full plain text of the block
	Runs   []Run  // formatted runs in a paragraph
	Style  string // paragraph style id (e.g. "Heading1"), empty if none
	Inline []Inline
	Table  *Table // nil for paragraphs and unsupported table structures

	Container   string         // enclosing block-level content control definitions, outermost first
	Protected   bool           // at least one enclosing block control is fixed
	Properties  []WordProperty // layout for an inserted paragraph or table row
	Unsupported string         // first unmodeled Word element at risk during a rebuild

	// ElemIndex is the position of this block among the w:p / w:tbl
	// children of w:body. The renderer uses it to map blocks back to
	// the original XML elements.
	ElemIndex int
}

// WordStory represents a header/footer transition or a note in body
// reference order. It is coverage metadata, never a report block.
type WordStory struct {
	Section  int
	Variant  string
	Override bool // first or even page uses wording different from the default
	Text     string

	// A note qualifies a specific position, even if its wording and
	// reference order are unchanged. Ignore unrelated paragraph insertions.
	Paragraph  string
	Occurrence int // among paragraphs with identical wording
	Offset     int // UTF-8 bytes before the reference
}

// Document is an extracted document ready for comparison.
type Document struct {
	Path             string
	Format           string // "docx", "odt", "pdf"
	Blocks           []Block
	PendingRevisions bool                   // unresolved Word revisions unsafe for export
	WordStories      map[string][]WordStory `json:"-"`
	WordStoryError   error                  `json:"-"` // unresolved references block Word-to-Word comparison
	DeletedTables    bool                   // wholly deleted tables have no visible block
	HyperlinkIDs     map[string]string      // external target -> relationship ID in this document
}

// OpKind describes what happened to a pair of blocks.
type OpKind int

const (
	// OpKeep means the block is unchanged on both sides.
	OpKeep OpKind = iota
	// OpInsert means the block exists only in the right document.
	OpInsert
	// OpDelete means the block exists only in the left document.
	OpDelete
	// OpModify means both sides have a block and they differ.
	OpModify
)

// String returns a short label for the operation kind.
func (k OpKind) String() string {
	switch k {
	case OpKeep:
		return "keep"
	case OpInsert:
		return "insert"
	case OpDelete:
		return "delete"
	case OpModify:
		return "modify"
	default:
		return "unknown"
	}
}

// Op is a single change (or non-change) in document order.
type Op struct {
	Kind  OpKind
	Left  int // block index in the left document, -1 when not applicable
	Right int // block index in the right document, -1 when not applicable
	// Similarity is a 0..1 score for OpModify pairs, computed from
	// word overlap. It is 0 for other kinds.
	Similarity float64
	Rows       []RowOp // table rows in revision order, independent of block statistics
	// Moves annotate the ordered script without crossing either reading.
	MovedFrom, MovedTo []MoveRange
}

// MoveRange is one end of a move. Offsets are half-open UTF-8 byte
// positions in the original (from) or revised (to) paragraph.
type MoveRange struct {
	ID         int `json:"id"`
	Start      int `json:"start"`
	End        int `json:"end"`
	OtherBlock int `json:"otherBlock"`
}

type RowOp struct {
	Kind        OpKind
	Left, Right int
	// Only cells containing nested tables need an explicit block script.
	Cells map[int][]Op
}

type CellEdit struct {
	Op
	Before, After *Block
}

// CellEdits yields blocks in revision order. Ordinary paragraphs align
// positionally without allocating a separate script for every cell.
func (row RowOp) CellEdits(a, b *Table, col int) iter.Seq2[int, CellEdit] {
	return func(yield func(int, CellEdit) bool) {
		var left, right []Block
		if row.Left >= 0 {
			left = a.Rows[row.Left][col].Blocks
		}
		if row.Right >= 0 {
			right = b.Rows[row.Right][col].Blocks
		}
		ops := row.Cells[col]
		n := max(len(left), len(right))
		if ops != nil {
			n = len(ops)
		}
		for i := range n {
			op := Op{Kind: row.Kind, Left: i, Right: i}
			if ops != nil {
				op = ops[i]
			} else if row.Left < 0 {
				op.Left = -1
			} else if row.Right < 0 {
				op.Right = -1
			}
			edit := CellEdit{Op: op}
			if op.Left >= 0 {
				edit.Before = &left[op.Left]
			}
			if op.Right >= 0 {
				edit.After = &right[op.Right]
			}
			if !yield(i, edit) {
				break
			}
		}
	}
}

// Stats summarizes a comparison.
type Stats struct {
	Kept        int
	Inserted    int
	Deleted     int
	Modified    int
	Moves       int // matched passages, counted once regardless of block boundaries
	LeftBlocks  int
	RightBlocks int
	// Similarity is the share of all blocks in both documents belonging
	// to an unchanged pair under the effective strategy.
	Similarity float64
}

// ChangeSet is the result of comparing two documents. Both the report
// generator and the redline renderer consume it, so the diff runs once.
type ChangeSet struct {
	Engine string // effective strategy after cross-format fallback
	Left   *Document
	Right  *Document
	Ops    []Op
	Stats  Stats
}
