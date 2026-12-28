package report

import "github.com/bauernkonig/open-compare/internal/model"

// DocumentInfo identifies one side of a comparison for desktop and CLI reports.
type DocumentInfo struct {
	Path   string `json:"path"`
	Format string `json:"format"`
	Blocks int    `json:"blocks"`
}

// Stats mirrors model.Stats in a JSON-friendly form for desktop and CLI reports.
type Stats struct {
	Kept        int     `json:"kept"`
	Inserted    int     `json:"inserted"`
	Deleted     int     `json:"deleted"`
	Modified    int     `json:"modified"`
	Moves       int     `json:"moves,omitempty"`
	LeftBlocks  int     `json:"leftBlocks"`
	RightBlocks int     `json:"rightBlocks"`
	Similarity  float64 `json:"similarity"`
}

// Change is one op in a comparison, with block texts resolved so the
// frontend never has to index into the documents. Kind is one of
// "keep", "insert", "delete", "modify". LeftIndex/RightIndex are -1
// when not applicable. LeftText/RightText are empty when not applicable.
type Change struct {
	Kind       string            `json:"kind"`
	LeftIndex  int               `json:"leftIndex"`
	RightIndex int               `json:"rightIndex"`
	Similarity float64           `json:"similarity"`
	LeftKind   string            `json:"leftKind"`
	RightKind  string            `json:"rightKind"`
	LeftText   string            `json:"leftText"`
	RightText  string            `json:"rightText"`
	MovedFrom  []model.MoveRange `json:"movedFrom,omitempty"`
	MovedTo    []model.MoveRange `json:"movedTo,omitempty"`
}

// Data is the block-level view shared by the GUI and file reports.
// Desktop preview state never crosses the CLI reporting boundary.
type Data struct {
	Left    DocumentInfo `json:"left"`
	Right   DocumentInfo `json:"right"`
	Engine  string       `json:"engine"`
	Differ  bool         `json:"differ"`
	Stats   Stats        `json:"stats"`
	Changes []Change     `json:"changes"`
}

// From resolves the indexes of every operation, including unchanged blocks.
func From(cs *model.ChangeSet, engine string) Data {
	rep := Data{
		Left:   DocumentInfo{Path: cs.Left.Path, Format: cs.Left.Format, Blocks: len(cs.Left.Blocks)},
		Right:  DocumentInfo{Path: cs.Right.Path, Format: cs.Right.Format, Blocks: len(cs.Right.Blocks)},
		Engine: engine,
		Stats: Stats{
			Kept:        cs.Stats.Kept,
			Inserted:    cs.Stats.Inserted,
			Deleted:     cs.Stats.Deleted,
			Modified:    cs.Stats.Modified,
			Moves:       cs.Stats.Moves,
			LeftBlocks:  cs.Stats.LeftBlocks,
			RightBlocks: cs.Stats.RightBlocks,
			Similarity:  cs.Stats.Similarity,
		},
		Changes: make([]Change, 0, len(cs.Ops)),
	}
	for _, op := range cs.Ops {
		ch := Change{
			Kind:       op.Kind.String(),
			LeftIndex:  op.Left,
			RightIndex: op.Right,
			Similarity: op.Similarity,
			MovedFrom:  op.MovedFrom,
			MovedTo:    op.MovedTo,
		}
		if op.Left >= 0 {
			ch.LeftKind = kindLabel(cs.Left.Blocks[op.Left].Kind)
			ch.LeftText = cs.Left.Blocks[op.Left].Text
		}
		if op.Right >= 0 {
			ch.RightKind = kindLabel(cs.Right.Blocks[op.Right].Kind)
			ch.RightText = cs.Right.Blocks[op.Right].Text
		}
		if op.Kind != model.OpKeep {
			rep.Differ = true
		}
		rep.Changes = append(rep.Changes, ch)
	}
	return rep
}
