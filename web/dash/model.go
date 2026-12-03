package dash

import "math"

// Modelled rates (ingest/model): for an obec, an estimate of its underlying
// rate of an event, pooled over a window of years and pulled towards the rate
// of comparable obce in proportion to how little the obec's own events say.

// ModelRow is one stored estimate; Year is the last year of its window.
type ModelRow struct {
	Indicator string
	Breakdown map[string]string
	Year      int
	Events    float64 // in the window
	Exposure  float64 // person-years in the window
	Prior     float64 // rate of comparable obce, per person-year
	K         float64 // person-years the prior counts for
	Rate      float64 // estimate, per person-year
	Lo, Hi    float64 // credible interval
	Shape     float64 // posterior Gamma(shape, rate)
	PostRate  float64
}

// Est is an estimated rate per person-year with its interval and variance.
type Est struct {
	Rate, Lo, Hi, Var float64
	Prior, K          float64 // for single series; 0 for sums and differences
	Events, Exposure  float64
	// OwnVar: variance of the obec's own rate (Events / Exposure) without the prior, with the
	// model's extra dispersion: what the obec's data alone can tell
	OwnVar          float64
	single          bool
	shape, postRate float64
}

// Weight is the share of the estimate that comes from the obec's own events.
func (e Est) Weight() float64 {
	if e.Exposure+e.K == 0 {
		return 0
	}
	return e.Exposure / (e.Exposure + e.K)
}

// ProbAbove is P(true rate > r): exact for a single series, a normal
// approximation for sums and differences.
func (e Est) ProbAbove(r float64) float64 {
	if e.single {
		return 1 - gammaP(e.shape, e.postRate*r)
	}
	if e.Var <= 0 {
		if e.Rate > r {
			return 1
		}
		return 0
	}
	return 0.5 * math.Erfc((r-e.Rate)/math.Sqrt(2*e.Var))
}

// ProbWithin is the probability, from the obec's own data alone, that its true rate is within
// ±m of r (normal approximation): high only when the obec's own events show it is close.
func (e Est) ProbWithin(r, m float64) float64 {
	if e.Exposure == 0 || e.OwnVar <= 0 {
		return 0
	}
	own, sd := e.Events/e.Exposure, math.Sqrt(2*e.OwnVar)
	return 0.5 * (math.Erfc((own-r-m)/sd) - math.Erfc((own-r+m)/sd))
}

// Ests are estimates by window end year.
type Ests map[int]Est

// z of the interval of combined estimates; the stored intervals are 90 %.
const z90 = 1.6448536269514722

// Combine is the sum Σ sign·e over years present in all; sign is +1 or -1.
func Combine(parts []Ests, signs []float64) Ests {
	out := Ests{}
	if len(parts) == 0 {
		return out
	}
	for y := range parts[0] {
		var c Est
		ok := true
		for i, p := range parts {
			e, has := p[y]
			if !has {
				ok = false
				break
			}
			c.Rate += signs[i] * e.Rate
			c.Var += e.Var
			c.OwnVar += e.OwnVar
			c.Events += signs[i] * e.Events
			c.Exposure = e.Exposure // same population for the components we combine
		}
		if ok {
			sd := math.Sqrt(c.Var)
			c.Lo, c.Hi = c.Rate-z90*sd, c.Rate+z90*sd
			out[y] = c
		}
	}
	return out
}

// Model returns the estimates of one event series (empty when there are none).
func (t *Territory) Model(indicator string, breakdown map[string]string) Ests {
	if v := t.model[seriesKey(indicator, breakdown)]; v != nil {
		return v
	}
	return Ests{}
}

// HasModel tells whether the territory has any modelled rates (obce only).
func (t *Territory) HasModel() bool { return len(t.model) > 0 }

// SetModel indexes the territory's modelled rates.
func (t *Territory) SetModel(rows []ModelRow) {
	t.model = map[string]Ests{}
	for _, r := range rows {
		k := seriesKey(r.Indicator, r.Breakdown)
		if t.model[k] == nil {
			t.model[k] = Ests{}
		}
		// φ from the stored posterior: rate = E/φ + a/m and k = φ·a/m, so φ = (E + k) / rate.
		// Jeffreys' half event keeps a count of 0 from looking exact.
		var own float64
		if r.PostRate > 0 && r.Exposure > 0 {
			own = (r.Exposure + r.K) / r.PostRate * (r.Events + 0.5) / (r.Exposure * r.Exposure)
		}
		t.model[k][r.Year] = Est{Rate: r.Rate, Lo: r.Lo, Hi: r.Hi, Var: r.Shape / (r.PostRate * r.PostRate),
			Prior: r.Prior, K: r.K, Events: r.Events, Exposure: r.Exposure, OwnVar: own,
			single: true, shape: r.Shape, postRate: r.PostRate}
	}
}

// Modelled event series (ingest/model/data.py SPECS).
const (
	births     = "czso.4355ZN"
	deaths     = "czso.5393"
	arrivals   = "czso.5403"
	departures = "czso.5404"
)

func (t *Territory) BirthsM() Ests { return t.Model(births, nil) }
func (t *Territory) DeathsM() Ests { return t.Model(deaths, nil) }

// NaturalM, MigrationM, TotalM: per person-year, as combinations of the modelled components.
func (t *Territory) NaturalM() Ests {
	return Combine([]Ests{t.BirthsM(), t.DeathsM()}, []float64{1, -1})
}
func (t *Territory) MigrationM() Ests {
	return Combine([]Ests{t.Model(arrivals, nil), t.Model(departures, nil)}, []float64{1, -1})
}
func (t *Territory) TotalM() Ests {
	return Combine([]Ests{t.BirthsM(), t.DeathsM(), t.Model(arrivals, nil), t.Model(departures, nil)},
		[]float64{1, -1, 1, -1})
}

// MigrationAgeM: net migration of an age group per person-year of that age group.
func (t *Territory) MigrationAgeM(a string) Ests {
	return Combine([]Ests{t.Model(arrivals, age(a)), t.Model(departures, age(a))}, []float64{1, -1})
}

// gammaP is the regularised lower incomplete gamma function P(a, x).
func gammaP(a, x float64) float64 {
	if x <= 0 {
		return 0
	}
	lg, _ := math.Lgamma(a)
	if x < a+1 { // series
		sum, term := 1/a, 1/a
		for n := 1; n < 1000; n++ {
			term *= x / (a + float64(n))
			sum += term
			if math.Abs(term) < math.Abs(sum)*1e-14 {
				break
			}
		}
		return sum * math.Exp(-x+a*math.Log(x)-lg)
	}
	// continued fraction for Q(a, x) (Lentz)
	const tiny = 1e-300
	b := x + 1 - a
	c, d := 1/tiny, 1/b
	h := d
	for i := 1; i < 1000; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < 1e-14 {
			break
		}
	}
	return 1 - math.Exp(-x+a*math.Log(x)-lg)*h
}
