// Package model defines the shared data types used by the extractor,
// diff engine, report generator, and redline renderer.
package model

import "strings"

// BlockKind identifies the type of top-level document content.
type BlockKind int

const (
	// BlockParagraph is a single paragraph (w:p / text paragraph).
	BlockParagraph BlockKind = iota
	// BlockTable is a table; treated as an opaque unit in v1.
	BlockTable
	// BlockOther covers any other top-level element we do not model yet.
	BlockOther
)

// Run is a contiguous span of text sharing the same formatting.
type Run struct {
	Text      string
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

// Block is one top-level unit of document content.
type Block struct {
	Kind  BlockKind
	Text  string // full plain text of the block
	Runs  []Run  // formatted runs; empty for tables/other blocks in v1
	Style string // paragraph style id (e.g. "Heading1"), empty if none

	// ElemIndex is the position of this block among the w:p / w:tbl
	// children of w:body. The renderer uses it to map blocks back to
	// the original XML elements.
	ElemIndex int
}

// Document is an extracted document ready for comparison.
type Document struct {
	Path   string
	Format string // "docx", "odt", "pdf"
	Blocks []Block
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
}

// Stats summarizes a comparison.
type Stats struct {
	Kept        int
	Inserted    int
	Deleted     int
	Modified    int
	LeftBlocks  int
	RightBlocks int
	// Similarity is the fraction of left blocks that were kept or
	// modified, i.e. 1 - (deleted / left blocks).
	Similarity float64
}

// ChangeSet is the result of comparing two documents. Both the report
// generator and the redline renderer consume it, so the diff runs once.
type ChangeSet struct {
	Left  *Document
	Right *Document
	Ops   []Op
	Stats Stats
}
