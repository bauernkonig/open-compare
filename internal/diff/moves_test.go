package diff

import (
	"testing"

	"github.com/bauernkonig/open-compare/internal/model"
)

func TestMoves(t *testing.T) {
	const seven = "The buyer will pay within thirty days."
	const long = "All other provisions of this agreement remain in force."
	for _, tc := range []struct {
		name string
		a, b *model.Document
		want string
	}{
		{"paragraph", doc(seven, "X", "Y"), doc("X", "Y", seven), seven},
		{"swap with short paragraph", doc(seven, "A"), doc("A", seven), seven},
		{"swap after unrelated edit", doc("X", seven, "A"), doc("Y", "A", seven), seven},
		{"swap before unrelated edit", doc("A", seven, "X"), doc(seven, "A", "Y"), seven},
		{"swap amid unrelated edits", doc("X", seven, "A", "J"), doc("Y", "A", seven, "K"), seven},
		{"transfer amid unrelated edits", doc("X", "Intro. "+seven, "Terms.", "J"), doc("Y", "Intro.", "Terms. "+seven, "K"), seven},
		{"six words", doc("one two three four five six", "A", "B"), doc("A", "B", "one two three four five six"), ""},
		{"punctuation", doc("one two — three four five six !", "A", "B"), doc("A", "B", "one two — three four five six !"), ""},
		{"sentence", doc(seven + " " + long), doc(long + " " + seven), seven},
		{"sentence and insertion", doc(seven + " " + long), doc("First. " + long + " " + seven), seven},
		{"short context", doc("Preface. " + seven + " End."), doc("Preface. End. " + seven), seven},
		{"component", doc("We can move one two three four five six seven here now."), doc("We can move here now one two three four five six seven."), "one two three four five six seven"},
		{"across paragraphs", doc(long+" "+seven, "Unrelated.", "Keep this text here please."), doc(long, "Unrelated.", seven+" Keep this text here please."), seven},
		{"across short paragraphs", doc("Intro. "+seven, "Terms."), doc("Intro.", "Terms. "+seven), seven},
		{"across edited paragraph", doc(seven, "The company pays now."), doc("The company pays later.", seven), seven},
		{"copied into edited paragraph", doc("Intro. "+seven, long), doc("Intro. "+seven, long+" "+seven), ""},
		{"similar edits in boilerplate", doc("The company understands and confirms that the buyer shall rely on it.", "The seller understands and confirms that the buyer will proceed."), doc("The company understands and confirms that the buyer must rely on it.", "The seller understands and confirms that the buyer shall proceed."), ""},
		{"copy", doc(seven, "A"), doc(seven, "A", seven), ""},
		{"shift", doc("A", seven), doc("B", "A", seven), ""},
		{"context edits", doc("Before " + seven + " Then."), doc("Just before " + seven + " Now."), ""},
		{"Unicode", doc("Café déjà vu über 水 π résumé.", "X", "Y"), doc("X", "Y", "Café déjà vu über 水 π résumé."), "Café déjà vu über 水 π résumé."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, s := range Strategies() {
				for _, pair := range [][2]*model.Document{{tc.a, tc.b}, {tc.b, tc.a}} {
					cs := Compare(pair[0], pair[1], s)
					l, r := 0, 0
					var from, to string
					for _, op := range cs.Ops {
						if op.Left >= 0 {
							if op.Left != l {
								t.Fatalf("left block %d, want %d in %+v", op.Left, l, cs.Ops)
							}
							l++
						}
						if op.Right >= 0 {
							if op.Right != r {
								t.Fatalf("right block %d, want %d in %+v", op.Right, r, cs.Ops)
							}
							r++
						}
						for _, m := range op.MovedFrom {
							from += cs.Left.Blocks[op.Left].Text[m.Start:m.End]
						}
						for _, m := range op.MovedTo {
							to += cs.Right.Blocks[op.Right].Text[m.Start:m.End]
						}
					}
					if l != len(cs.Left.Blocks) || r != len(cs.Right.Blocks) {
						t.Fatalf("lost blocks in %+v", cs.Ops)
					}
					if from != tc.want || to != tc.want || (cs.Stats.Moves == 1) != (tc.want != "") {
						t.Fatalf("%s: moved %q -> %q, want %q, ops %+v", s.Name(), from, to, tc.want, cs.Ops)
					}
				}
			}
		})
	}
}

func TestMovesPairRepeatedTextOnce(t *testing.T) {
	const clause = "Payment is due within thirty calendar days."
	old := doc(clause, "A", "B", "C")
	revised := doc("A", "B", "C", clause, clause)
	for _, pair := range [][2]*model.Document{{old, revised}, {revised, old}} {
		cs := Compare(pair[0], pair[1], StructuralStrategy{})
		if cs.Stats.Moves != 1 {
			t.Fatal(cs.Ops)
		}
		for _, op := range cs.Ops {
			for _, m := range op.MovedFrom {
				if m.ID != 1 || m.OtherBlock != 3-op.Left {
					t.Fatal(cs.Ops)
				}
			}
		}
	}
}

func TestTextMovesIgnoreCaseAndWrapping(t *testing.T) {
	a := doc("The original notice period is thirty days.", "A", "B")
	b := doc("A", "B", "THE original notice period is\nthirty days.")
	if cs := Compare(a, b, TextStrategy{}); cs.Stats.Moves != 1 {
		t.Fatal(cs.Ops)
	}
	if cs := Compare(a, b, StructuralStrategy{}); cs.Stats.Moves != 0 {
		t.Fatal(cs.Ops)
	}
}
