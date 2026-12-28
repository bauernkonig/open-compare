package render

import (
	"math/rand"
	"slices"
	"testing"

	"github.com/bauernkonig/open-compare/internal/model"
)

// Compare the exact edit path, including which copy of a repeated
// word or space is retained, against the original full-token LCS.
func TestTokenStepsMatchDense(t *testing.T) {
	r := rand.New(rand.NewSource(234))
	values := []token{
		{model.Run{Text: "fee"}, classWord},
		{model.Run{Text: "fee", Bold: true}, classWord},
		{model.Run{Text: "fee", Link: model.Hyperlink{Target: "link"}}, classWord},
		{model.Run{Text: "税"}, classWord},
		{model.Run{Text: " "}, classSpace},
		{model.Run{Text: "\t"}, classSpace},
		{model.Run{Text: "00"}, classDigit},
		{model.Run{Text: "."}, classOther},
	}
	randomToken := func() token { return values[r.Intn(len(values))] }
	for trial := 0; trial < 300; trial++ {
		a := make([]token, 40+r.Intn(260))
		for i := range a {
			a[i] = randomToken()
		}
		b := slices.Clone(a)
		for edits := 1 + r.Intn(25); edits > 0; edits-- {
			i := r.Intn(len(b))
			switch r.Intn(3) {
			case 0:
				b = slices.Delete(b, i, i+1)
			case 1:
				b = slices.Insert(b, i, randomToken())
			case 2:
				b[i] = randomToken()
			}
		}
		for _, pair := range [][2][]token{{a, b}, {b, a}} {
			want, _ := spanSteps(pair[0], pair[1], tokenWeight)
			got, ok := tokenSteps(pair[0], pair[1])
			if !ok || !slices.Equal(got, want) {
				t.Fatalf("trial %d: different edit positions", trial)
			}
		}
	}
}

func TestBandProofAndFallback(t *testing.T) {
	// Eleven replaced words of weight three cost 66 skips by weight.
	// That ties the lower bound for leaving the band, so use denseSteps.
	for _, changes := range []int{10, 11, 150} {
		a, b := make([]token, 160), make([]token, 160)
		for i := range a {
			a[i] = token{model.Run{Text: "pay"}, classWord}
			b[i] = a[i]
			if i < changes-1 || i == len(a)-1 {
				b[i].run.Text = "owe"
			}
		}
		left, right := tokenKeys(a, b)
		_, proved := bandSteps(left, right, 0, 0)
		if proved != (changes == 10) {
			t.Fatalf("%d replacements: certified=%t", changes, proved)
		}
		got, ok := tokenSteps(a, b)
		want, _ := spanSteps(a, b, tokenWeight)
		if !ok || !slices.Equal(got, want) {
			t.Fatalf("%d replacements: different edit path", changes)
		}
	}
}
