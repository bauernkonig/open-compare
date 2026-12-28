package diff

import (
	"maps"
	"reflect"
	"testing"
	"unicode/utf8"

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
				var forward map[moveSpan]moveSpan
				for i, pair := range [][2]*model.Document{{tc.a, tc.b}, {tc.b, tc.a}} {
					cs := Compare(pair[0], pair[1], s)
					pairs := movePairs(t, cs, i == 1)
					if i == 0 {
						forward = pairs
					} else if !maps.Equal(pairs, forward) {
						t.Fatalf("%s: forward %v, reverse %v", s.Name(), forward, pairs)
					}
					var from, to string
					for _, op := range cs.Ops {
						for _, m := range op.MovedFrom {
							from += cs.Left.Blocks[op.Left].Text[m.Start:m.End]
						}
						for _, m := range op.MovedTo {
							to += cs.Right.Blocks[op.Right].Text[m.Start:m.End]
						}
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

func TestRepeatedClauseTransfers(t *testing.T) {
	const clause = "The buyer pays all outstanding fees today."
	const intro = "Introduction. "
	const ten, twenty = clause + " $10.", clause + " $20."
	const other = "Another buyer pays all outstanding fees today."
	const otherTen, otherTwenty = other + " $10.", other + " $20."
	const prefix, quoted = "À titre indicatif — ", "«Café déjà vu über 水 π résumé.»"
	const six = "Café déjà vu — über 水 π!"
	for _, tc := range []struct {
		name string
		a, b *model.Document
		want map[moveSpan]moveSpan
	}{
		{
			// The exact Review paragraph accounts for one occurrence.
			// Only the other occurrence crosses it.
			"unchanged context",
			doc(intro+clause, clause+" Review.", "Paragraph 1"),
			doc("Paragraph 1", clause+" Review.", clause+" The customer pays all outstanding fees tomorrow."),
			map[moveSpan]moveSpan{{0, len(intro), len(intro + clause)}: {2, 0, len(clause)}},
		},
		{
			"competing edit below the re-anchoring threshold",
			doc(intro+clause, clause+" Review.", "Paragraph 1"),
			doc("Paragraph 1", clause+" Review.", clause+" The customer pays all outstanding fees tomorrow. Extra words."),
			map[moveSpan]moveSpan{{0, len(intro), len(intro + clause)}: {2, 0, len(clause)}},
		},
		{
			"amounts distinguish repeated prefixes",
			doc(ten, twenty, "X", "Y", "Z"),
			doc("X", "Y", "Z", twenty, ten),
			map[moveSpan]moveSpan{
				{0, 0, len(ten)}:    {4, 0, len(ten)},
				{1, 0, len(twenty)}: {3, 0, len(twenty)},
			},
		},
		{
			// Each seven-word prefix and suffix occurs twice per side.
			// Only the complete paragraphs identify all four transfers.
			"equally frequent prefixes and amounts",
			doc(ten, twenty, otherTen, otherTwenty, "1", "2", "3", "4", "5"),
			doc("1", "2", "3", "4", "5", twenty, ten, otherTwenty, otherTen),
			map[moveSpan]moveSpan{
				{0, 0, len(ten)}:         {6, 0, len(ten)},
				{1, 0, len(twenty)}:      {5, 0, len(twenty)},
				{2, 0, len(otherTen)}:    {8, 0, len(otherTen)},
				{3, 0, len(otherTwenty)}: {7, 0, len(otherTwenty)},
			},
		},
		{
			"copy before an amount edit",
			doc(ten, "X", "Y"),
			doc(twenty, "X", "Y", ten),
			nil,
		},
		{
			// Use reading order within the two indistinguishable $10
			// occurrences, without letting the $20 clause take either.
			"repeated amounts",
			doc(ten, ten, twenty, "W", "X", "Y", "Z"),
			doc("W", "X", "Y", "Z", twenty, ten, ten),
			map[moveSpan]moveSpan{
				{0, 0, len(ten)}:    {5, 0, len(ten)},
				{1, 0, len(ten)}:    {6, 0, len(ten)},
				{2, 0, len(twenty)}: {4, 0, len(twenty)},
			},
		},
		{
			"rotation overlaps identical copy",
			doc("X", "Y", "a b c d e a b c d e a b"),
			doc("a b c d e a b", "X", "Y", "c a b c d e a b"),
			map[moveSpan]moveSpan{{2, 0, 13}: {3, 2, 15}},
		},
		{
			"overlapping seven-word candidates",
			doc("a b c d e f g h", "X", "Y"),
			doc("X", "Y", "b c d e f g h", "a b c d e f g"),
			map[moveSpan]moveSpan{{0, 0, 13}: {3, 0, 13}},
		},
		{
			"copy with an edited source",
			doc(intro+clause, "X", "Y"),
			doc("Preamble. "+clause, "X", "Y", clause),
			nil,
		},
		{
			"six words and punctuation",
			doc(prefix+six, "X", "Y"), doc("X", "Y", six),
			nil,
		},
		{
			"seven words and multibyte punctuation",
			doc(prefix+quoted, "X", "Y"), doc("X", "Y", quoted+" Fin."),
			map[moveSpan]moveSpan{{0, len(prefix), len(prefix + quoted)}: {2, 0, len(quoted)}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for name, s := range Strategies() {
				for _, reverse := range []bool{false, true} {
					l, r := tc.a, tc.b
					if reverse {
						l, r = r, l
					}
					cs := Compare(l, r, s)
					if got := movePairs(t, cs, reverse); !maps.Equal(got, tc.want) {
						t.Errorf("%s reverse=%t: got %v, want %v", name, reverse, got, tc.want)
					}
					for range 10 {
						if again := Compare(l, r, s); !reflect.DeepEqual(again.Ops, cs.Ops) {
							t.Fatalf("%s reverse=%t: unstable operations %+v vs %+v", name, reverse, again.Ops, cs.Ops)
						}
					}
				}
			}
		})
	}
}

type moveSpan struct{ block, start, end int }

// Validate both ordered readings and join the two endpoints by ID.
// Return original-to-revised spans even for the reverse comparison.
func movePairs(t *testing.T, cs *model.ChangeSet, reverse bool) map[moveSpan]moveSpan {
	t.Helper()
	type endpoint struct {
		moveSpan
		other int
	}
	from, to := make(map[int]endpoint), make(map[int]endpoint)
	check := func(doc *model.Document, i int, ranges []model.MoveRange, ends map[int]endpoint) {
		end := 0
		for _, m := range ranges {
			text := doc.Blocks[i].Text
			if _, seen := ends[m.ID]; seen || m.ID < 1 || m.Start < end || m.Start >= m.End || m.End > len(text) ||
				!utf8.ValidString(text[m.Start:m.End]) {
				t.Fatalf("invalid or reused range %+v on block %d (%q)", m, i, text)
			}
			ends[m.ID] = endpoint{moveSpan{i, m.Start, m.End}, m.OtherBlock}
			end = m.End
		}
	}
	checkEditScriptOrder(t, cs)
	for _, op := range cs.Ops {
		for i, m := range op.MovedFrom {
			if m.ID != len(from)+i+1 {
				t.Fatalf("out-of-order move ID %+v", m)
			}
		}
		check(cs.Left, op.Left, op.MovedFrom, from)
		check(cs.Right, op.Right, op.MovedTo, to)
	}
	if len(from) != cs.Stats.Moves || len(to) != len(from) {
		t.Fatalf("incomplete script %+v", cs.Ops)
	}
	pairs := make(map[moveSpan]moveSpan)
	for id, a := range from {
		b, ok := to[id]
		if !ok || a.other != b.block || b.other != a.block {
			t.Fatalf("unpaired move %d: %+v -> %+v", id, a, b)
		}
		if reverse {
			a, b = b, a
		}
		pairs[a.moveSpan] = b.moveSpan
	}
	return pairs
}
