package report

import (
	"regexp"
	"strconv"

	"github.com/bauernkonig/open-compare/internal/model"
	"github.com/bauernkonig/open-compare/internal/render"
)

// Only literal font names and RGB colors belong in style attributes.
// html/template still escapes all document-supplied values.
var validFont = regexp.MustCompile(`^[\pL\pM\pN ._-]+$`)
var validColor = regexp.MustCompile(`^[a-fA-F0-9]{6}$`)

type piece struct {
	Runs []render.PreviewRun
	Move model.MoveRange
}

// Keep a single link around each moved passage, including passages that
// span several font changes. Revision colors take priority in that link.
func reviewPieces(p render.PreviewParagraph, skip string, moves []model.MoveRange) []piece {
	var pieces []piece
	for _, run := range p.Runs {
		if run.Kind == skip {
			continue
		}
		if len(pieces) == 0 || pieces[len(pieces)-1].Move.ID != run.MoveID {
			var next piece
			if run.MoveID != 0 && len(moves) > 0 {
				next.Move, moves = moves[0], moves[1:]
			}
			pieces = append(pieces, next)
		}
		if run.MoveID != 0 {
			run.Color = ""
		}
		cur := &pieces[len(pieces)-1]
		cur.Runs = append(cur.Runs, run)
	}
	return pieces
}

func cellRuns(b model.Block) []render.PreviewRun {
	if len(b.Runs) == 0 {
		return []render.PreviewRun{{Text: b.Text}}
	}
	runs := make([]render.PreviewRun, 0, len(b.Runs))
	for _, r := range b.Runs {
		size, _ := strconv.Atoi(r.Size)
		runs = append(runs, render.PreviewRun{Text: r.Text, Bold: r.Bold, Italic: r.Italic,
			Underline: r.Underline, Strike: r.Strike, Font: r.Font, Color: r.Color, Size: float64(size) / 2})
	}
	return runs
}
