package render

import (
	"encoding/xml"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bauernkonig/open-compare/internal/model"
)

// Plan reserves moved passages before token alignment. Otherwise the longest
// common subsequence often keeps the moved sentence and marks only the
// shorter text it crossed. Both export paths use the same script.
func Plan(cs *model.ChangeSet) *Redline {
	plan := &Redline{cs: cs, ops: paragraphOps(cs), edits: make(map[*model.Block][]region)}
	if cs.Stats.Moves == 0 {
		return plan
	}
	plan.movedParagraphs = make(map[*model.Block]*model.Block)
	whole := make(map[int]*model.Block)
	for _, op := range cs.Ops {
		if len(op.MovedFrom) == 1 {
			m := op.MovedFrom[0]
			src := &cs.Left.Blocks[op.Left]
			if strings.TrimSpace(src.Text) == src.Text[m.Start:m.End] {
				whole[m.ID] = src
			}
		}
	}
	sources := make(map[int]span)
	var destinations []*span
	for _, op := range plan.ops {
		if len(op.MovedFrom)+len(op.MovedTo) == 0 {
			continue
		}
		var a, b []model.Run
		var key *model.Block
		if op.Right >= 0 {
			key = &cs.Right.Blocks[op.Right]
			b = visibleRuns(*key)
		}
		if op.Left >= 0 {
			key = &cs.Left.Blocks[op.Left]
			a = visibleRuns(*key)
		}
		left, from := separateMoves(a, op.MovedFrom, spanDel)
		right, to := separateMoves(b, op.MovedTo, spanIns)
		spans, inherit := alignRuns(left, right, cs.Engine == "text")
		spans = restoreMoves(spans, from, spanIns)
		spans = restoreMoves(spans, to, spanDel)
		formatSpans(spans, a, inherit)
		for i, s := range spans {
			if s.moveID == 0 {
				continue
			}
			if s.kind == spanIns {
				destinations = append(destinations, &spans[i])
			} else {
				sources[s.moveID] = s
			}
		}
		if len(op.MovedTo) == 1 {
			m := op.MovedTo[0]
			dest := &cs.Right.Blocks[op.Right]
			if src := whole[m.ID]; src != nil && strings.TrimSpace(dest.Text) == dest.Text[m.Start:m.End] {
				plan.movedParagraphs[dest] = src
			}
		}
		plan.edits[key] = []region{{content: spans}}
	}
	for _, dest := range destinations {
		applyMoveFormat(dest, sources[dest.moveID], cs.Engine == "text")
	}
	return plan
}

func applyMoveFormat(dest *span, src span, textOnly bool) {
	text := runText(dest.runs)
	if text == runText(src.runs) {
		if !textOnly && (hasLink(src.runs) || hasLink(dest.runs)) {
			applyMoveLinks(dest, src)
			return
		}
		dest.runs, dest.origins = src.runs, src.origins
		return
	}
	// Text-mode matches can have different case and whitespace. Walk
	// normalized characters, preserving the revised spelling and spacing.
	var runs []model.Run
	var origins []*model.Run
	space := false
	for i, format := range src.runs {
		start := text
		for _, ch := range format.Text {
			if unicode.IsSpace(ch) {
				if !space {
					text = strings.TrimLeftFunc(text, unicode.IsSpace)
				}
				space = true
			} else {
				_, size := utf8.DecodeRuneInString(text)
				text = text[size:]
				space = false
			}
		}
		if len(start) > len(text) {
			format.Text = start[:len(start)-len(text)]
			runs = append(runs, format)
			origins = append(origins, src.origins[i])
		}
	}
	if text == "" {
		dest.runs, dest.origins = runs, origins
	}
}

// Link targets are structural edits. Preserve both the original
// formatting boundaries and the revised hyperlink boundaries.
func applyMoveLinks(dest *span, src span) {
	revised := dest.runs
	dest.runs = nil
	offset := 0
	for i, r := range src.runs {
		for r.Text != "" {
			n := min(len(r.Text), len(revised[0].Text)-offset)
			piece := r
			piece.Text, piece.Link = r.Text[:n], revised[0].Link
			dest.runs = append(dest.runs, piece)
			dest.origins = append(dest.origins, src.origins[i])
			r.Text, offset = r.Text[n:], offset+n
			if offset == len(revised[0].Text) {
				revised, offset = revised[1:], 0
			}
		}
	}
}

type pendingMove struct {
	at int // byte position in this reading after removing all moves
	span
}

// Split only the runs containing an endpoint, preserving styles and links.
func separateMoves(runs []model.Run, moves []model.MoveRange, kind spanKind) ([]model.Run, []pendingMove) {
	if len(moves) == 0 {
		return runs, nil
	}
	var rest []model.Run
	var pending []pendingMove
	at, removed := 0, 0
	for _, run := range runs {
		for len(run.Text) > 0 {
			n := len(run.Text)
			dest := &rest
			if len(moves) > 0 {
				m := moves[0]
				if at < m.Start {
					n = min(n, m.Start-at)
				} else {
					if at == m.Start {
						pending = append(pending, pendingMove{at - removed, span{kind: kind, moveID: m.ID}})
					}
					dest = &pending[len(pending)-1].runs
					n = min(n, m.End-at)
					removed += n
					if at+n == m.End {
						moves = moves[1:]
					}
				}
			}
			piece := run
			piece.Text, run.Text = run.Text[:n], run.Text[n:]
			*dest = append(*dest, piece)
			at += n
		}
	}
	return rest, pending
}

// Walk one reading, skipping revisions visible only in the opposite one.
func restoreMoves(spans []span, moves []pendingMove, skip spanKind) []span {
	if len(moves) == 0 {
		return spans
	}
	var out []span
	at := 0
	for _, s := range spans {
		if s.kind == skip || len(moves) == 0 {
			out = append(out, s)
			continue
		}
		for _, run := range s.runs {
			for run.Text != "" {
				for len(moves) > 0 && moves[0].at == at {
					out = append(out, moves[0].span)
					moves = moves[1:]
				}
				n := len(run.Text)
				if len(moves) > 0 {
					n = min(n, moves[0].at-at)
				}
				piece := run
				piece.Text, run.Text = run.Text[:n], run.Text[n:]
				out = append(out, span{kind: s.kind, runs: []model.Run{piece}})
				at += n
			}
		}
	}
	for _, m := range moves {
		out = append(out, m.span)
	}
	return out
}

// Word pairs the two ranges by name. Each range has its own ID, distinct
// from the revision IDs of the runs inside it. Never tint the actual font.
func (r *revisions) moveMarkers(s span) (string, *node, *node) {
	kind := "moveFrom"
	if s.kind == spanIns {
		kind = "moveTo"
	}
	start := r.mark(kind + "RangeStart")
	start.attrs = append(start.attrs, xml.Attr{Name: xml.Name{Space: wordNS, Local: "name"}, Value: fmt.Sprintf("OpenCompareMove%d", s.moveID)})
	end := wEl(kind+"RangeEnd", start.attrs[0])
	return kind, start, end
}

// MoveOnly reports whether the only edits are moves
// and the spaces around them. Match the desktop's review of these spans.
func (plan *Redline) MoveOnly(op model.Op) bool {
	if len(op.MovedFrom)+len(op.MovedTo) == 0 {
		return false
	}
	// A trailing deletion and insertion may share one Word paragraph.
	// Inspect only the spans belonging to this side of the replacement.
	paragraph := op
	last := plan.ops[len(plan.ops)-1]
	if last.Kind == model.OpModify && (op.Left == last.Left || op.Right == last.Right) {
		paragraph = last
	}
	var key *model.Block
	if paragraph.Left >= 0 {
		key = &plan.cs.Left.Blocks[paragraph.Left]
		if paragraph.Right >= 0 && key.Style != plan.paragraphStyle(key, &plan.cs.Right.Blocks[paragraph.Right]) {
			return false
		}
	} else {
		key = &plan.cs.Right.Blocks[paragraph.Right]
	}
	for _, region := range plan.edits[key] {
		for _, s := range region.content {
			if s.moveID != 0 || s.kind == spanKeep || s.kind == spanIns && op.Right < 0 || s.kind == spanDel && op.Left < 0 {
				continue
			}
			for _, run := range s.runs {
				if strings.TrimSpace(run.Text) != "" {
					return false
				}
			}
		}
	}
	return true
}
