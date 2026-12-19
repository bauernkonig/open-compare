// Package report renders a ChangeSet as human-readable text.
package report

import (
	"fmt"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

// Text renders the change set as a plain-text report.
func Text(cs *model.ChangeSet, engine string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Document comparison report\n")
	fmt.Fprintf(&b, "=========================\n\n")
	fmt.Fprintf(&b, "Left:   %s (%s, %d blocks)\n", cs.Left.Path, cs.Left.Format, len(cs.Left.Blocks))
	fmt.Fprintf(&b, "Right:  %s (%s, %d blocks)\n", cs.Right.Path, cs.Right.Format, len(cs.Right.Blocks))
	fmt.Fprintf(&b, "Engine: %s\n\n", engine)

	st := cs.Stats
	fmt.Fprintf(&b, "Summary\n")
	fmt.Fprintf(&b, "-------\n")
	fmt.Fprintf(&b, "kept: %d  modified: %d  inserted: %d  deleted: %d\n",
		st.Kept, st.Modified, st.Inserted, st.Deleted)
	fmt.Fprintf(&b, "similarity: %.1f%%\n\n", st.Similarity*100)

	fmt.Fprintf(&b, "Changes\n")
	fmt.Fprintf(&b, "-------\n")
	shown := 0
	for _, op := range cs.Ops {
		if op.Kind == model.OpKeep {
			continue
		}
		shown++
		switch op.Kind {
		case model.OpModify:
			lb := cs.Left.Blocks[op.Left]
			rb := cs.Right.Blocks[op.Right]
			fmt.Fprintf(&b, "\n[~] %s #%d -> #%d (similarity %.0f%%)\n",
				kindLabel(lb.Kind), op.Left, op.Right, op.Similarity*100)
			fmt.Fprintf(&b, "    - %s\n", oneLine(lb.Text))
			fmt.Fprintf(&b, "    + %s\n", oneLine(rb.Text))
		case model.OpDelete:
			lb := cs.Left.Blocks[op.Left]
			fmt.Fprintf(&b, "\n[-] %s #%d deleted\n", kindLabel(lb.Kind), op.Left)
			fmt.Fprintf(&b, "    - %s\n", oneLine(lb.Text))
		case model.OpInsert:
			rb := cs.Right.Blocks[op.Right]
			fmt.Fprintf(&b, "\n[+] %s #%d inserted\n", kindLabel(rb.Kind), op.Right)
			fmt.Fprintf(&b, "    + %s\n", oneLine(rb.Text))
		}
	}
	if shown == 0 {
		b.WriteString("\nNo changes found. The documents are equivalent under this engine.\n")
	}
	return b.String()
}

func kindLabel(k model.BlockKind) string {
	switch k {
	case model.BlockParagraph:
		return "paragraph"
	case model.BlockTable:
		return "table"
	default:
		return "block"
	}
}

// oneLine collapses whitespace and truncates long texts for console output.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	const max = 200
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}
