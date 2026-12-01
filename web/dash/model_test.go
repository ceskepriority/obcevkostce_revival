package dash

import (
	"math"
	"testing"
)

func TestGammaP(t *testing.T) {
	// P(1, x) = 1 - e^-x; P(a, a) ≈ 0.5 for large a
	for _, x := range []float64{0.1, 1, 3, 10} {
		if got, want := gammaP(1, x), 1-math.Exp(-x); math.Abs(got-want) > 1e-10 {
			t.Errorf("P(1,%g) = %g, want %g", x, got, want)
		}
	}
	if p := gammaP(400, 400); math.Abs(p-0.5) > 0.02 {
		t.Errorf("P(400,400) = %g", p)
	}
}

func TestCombineSubtractsRatesAndAddsVariances(t *testing.T) {
	a := Ests{2025: {Rate: 0.02, Var: 4e-6}}
	b := Ests{2025: {Rate: 0.015, Var: 5e-6}, 2024: {Rate: 0.01}}
	c := Combine([]Ests{a, b}, []float64{1, -1})
	if len(c) != 1 || math.Abs(c[2025].Rate-0.005) > 1e-12 || math.Abs(c[2025].Var-9e-6) > 1e-12 {
		t.Fatalf("got %+v", c)
	}
	if p := c[2025].ProbAbove(0); p < 0.9 || p > 0.97 {
		t.Errorf("P(net > 0) = %g", p)
	}
}
