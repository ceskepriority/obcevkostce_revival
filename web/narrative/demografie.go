package narrative

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"unicode"

	"obcevkostce/web/dash"
)

// Input of the demography text.
type Input struct {
	Subject   Subject
	Obec      *dash.Territory
	Base      *dash.Territory // the first comparison group of the selection; nil if there is none
	BaseLabel string
	Band      *Band // the obec's size band, for ranks; nil without modelled rates
	Model     dash.ModelInfo
	Sources   []dash.Source
}

// Band: modelled rates of every obec of the obec's size band (window ending Year), by obec id.
type Band struct {
	Label     string
	Self      int
	Year      int
	Births    map[int]float64
	Migration map[int]float64
}

// measure: a modelled rate the text compares, with its Czech forms and editorial weight.
type measure struct {
	id, noun, instr string // noun: "porodnost"; instrumental: "porodností"
	policy          float64
	est             func(t *dash.Territory) dash.Ests
	raw             func(t *dash.Territory) dash.Values // events per year, for the group's rate
	logScale        bool                                // compare as a ratio (rates > 0) or as a difference
}

var measures = []measure{
	{"porodnost", "Porodnost", "porodností", 1.2, (*dash.Territory).BirthsM, (*dash.Territory).Births, true},
	{"umrtnost", "Úmrtnost", "úmrtností", 0.6, (*dash.Territory).DeathsM, (*dash.Territory).Deaths, true},
	{"stehovani", "Saldo stěhování", "saldem stěhování", 1.0, (*dash.Territory).MigrationM, (*dash.Territory).Migration, false},
}

// Glossary of the demography text.
func Glossary(m dash.ModelInfo) map[string]Gloss {
	return map[string]Gloss{
		"odhad": {"odhad", "Odhad", fmt.Sprintf("U menších obcí kolísá počet narozených, zemřelých i stěhování náhodou: "+
			"pár rodin navíc a míra se změní o desítky procent. Odhad proto sčítá události obce za %d roky a doplní je "+
			"o zkušenost srovnatelných obcí (%s). Čím je obec menší, tím víc se opírá o srovnatelné obce; "+
			"u velkých obcí se téměř neliší od skutečnosti. Slovo „zřetelně“ v textu znamená, že rozdíl je skutečný "+
			"s pravděpodobností přes 97,5 %%, „spíše“ přes 90 %%.", m.Window, m.Prior)},
		"promile": {"promile", "‰ (promile)", "Počet událostí za rok na 1 000 obyvatel."},
		"saldo":   {"saldo", "Saldo stěhování", "Přistěhovalí minus vystěhovalí."},
		"srovnani": {"srovnani", "Srovnání", "Text porovnává obec s první skupinou ve vašem výběru srovnání. " +
			"Jinou skupinu zvolíte odkazem „změnit“ nahoře."},
		"velikost": {"velikost", "Obce stejné velikosti", "Obce se stejným rozpětím počtu obyvatel (např. 500–999). " +
			"Pořadí porovnává odhady, takže malé obce se nedostanou na okraj jen kvůli náhodě."},
	}
}

// Demografie composes the demography summary.
func Demografie(in Input) Summary {
	var facts []Fact
	facts = append(facts, level(in)...)
	facts = append(facts, recent(in)...)
	facts = append(facts, driver(in)...)
	facts = append(facts, deviations(in)...)
	facts = append(facts, ranks(in)...)
	facts = append(facts, ageFacts(in)...)
	facts = append(facts, caveats(in)...)
	var typical *Fact
	if in.Base != nil && in.Obec.HasModel() {
		typical = &Fact{ID: "typicka", Slot: SlotCompare, Always: true, Glosses: []string{"odhad", "srovnani"},
			Text: fmt.Sprintf("Porodnost, úmrtnost ani saldo stěhování se od srovnávací skupiny (%s) výrazně neliší.", in.BaseLabel)}
	}
	return Compose(facts, typical, Glossary(in.Model))
}

func lastYear(v dash.Values) (int, bool) {
	if len(v) == 0 {
		return 0, false
	}
	ys := make([]int, 0, len(v))
	for y := range v {
		ys = append(ys, y)
	}
	return slices.Max(ys), true
}

func firstYear(v dash.Values) int {
	ys := make([]int, 0, len(v))
	for y := range v {
		ys = append(ys, y)
	}
	return slices.Min(ys)
}

func moreLess(d float64, more, less string) string {
	if d >= 0 {
		return more
	}
	return less
}

// ---------------------------------------------------------------- state

func level(in Input) []Fact {
	pop := in.Obec.Pop()
	y, ok := lastYear(pop)
	if !ok {
		return nil
	}
	y0 := 2000
	if _, ok := pop[y0]; !ok {
		y0 = firstYear(pop)
	}
	p, p0 := pop[y], pop[y0]
	d := p - p0
	text := fmt.Sprintf("%s %s k 31. 12. %d celkem %s", in.Subject.Name, in.Subject.Past("měl"), y,
		Count(p, "obyvatele", "obyvatele", "obyvatel"))
	switch {
	case p0 == 0:
		text += "."
	case math.Abs(d/p0) < 0.01:
		text += fmt.Sprintf(", zhruba stejně jako v roce %d.", y0)
	default:
		text += fmt.Sprintf(", o %s (%s) %s než v roce %d.", Int(math.Abs(d)), Pct(math.Abs(d/p0)),
			moreLess(d, "více", "méně"), y0)
	}
	ref := "obyvatele"
	if in.Base != nil {
		bp := in.Base.Pop()
		if b0, b1 := bp[y0], bp[y]; b0 > 0 && b1 > 0 {
			bd := (b1 - b0) / b0
			if math.Abs(bd) < 0.01 {
				text += fmt.Sprintf(" Ve srovnávací skupině (%s) se počet obyvatel za stejnou dobu téměř nezměnil.", in.BaseLabel)
			} else {
				text += fmt.Sprintf(" Ve srovnávací skupině (%s) za stejnou dobu %s %s obyvatel.", in.BaseLabel,
					moreLess(bd, "přibylo", "ubylo"), Pct(math.Abs(bd)))
			}
			ref = "obyvatele-srovnani"
		}
	}
	return []Fact{{ID: "pocet", Slot: SlotState, Always: true, Text: text, ChartRef: ref, Glosses: []string{"srovnani"}}}
}

// ---------------------------------------------------------------- recent change

func recent(in Input) []Fact {
	pop := in.Obec.Pop()
	y, ok := lastYear(pop)
	if !ok {
		return nil
	}
	p, p10 := pop[y], pop[y-10]
	if p10 == 0 {
		return nil
	}
	// years in a row of the same direction, ending with the last one
	streak, dir := 0, 0.0
	for k := y; ; k-- {
		a, ok1 := pop[k]
		b, ok2 := pop[k-1]
		if !ok1 || !ok2 || a == b {
			break
		}
		s := math.Copysign(1, a-b)
		if dir != 0 && s != dir {
			break
		}
		dir = s
		streak++
	}
	d := (p - p10) / p10
	var text string
	switch {
	case streak >= 4:
		text = fmt.Sprintf("Počet obyvatel %s už %d let po sobě; za posledních 10 let %s %s.",
			moreLess(dir, "roste", "klesá"), streak, moreLess(d, "přibylo", "ubylo"),
			Count(math.Abs(p-p10), "obyvatel", "obyvatelé", "obyvatel")+" ("+Pct(math.Abs(d))+")")
	case math.Abs(d) < 0.02:
		text = "Posledních 10 let je počet obyvatel zhruba stabilní."
	default:
		text = fmt.Sprintf("Za posledních 10 let %s %s (%s).", plVerb(p-p10, d), Count(math.Abs(p-p10), "obyvatel", "obyvatelé", "obyvatel"), Pct(math.Abs(d)))
	}
	sc := Score{Change: math.Abs(d)*20 + float64(streak)/8, Policy: 1, Reliability: 1}
	return []Fact{{ID: "vyvoj", Slot: SlotChange, Score: sc, Text: text, ChartRef: "obyvatele"}}
}

// plVerb: "přibyl / přibyli / přibylo" agreeing with the count n.
func plVerb(n, sign float64) string {
	if sign >= 0 {
		return Plural(n, "přibyl", "přibyli", "přibylo")
	}
	return Plural(n, "ubyl", "ubyli", "ubylo")
}

// ---------------------------------------------------------------- driver

func driver(in Input) []Fact {
	b, d, m := in.Obec.Births(), in.Obec.Deaths(), in.Obec.Migration()
	y, ok := lastYear(m)
	if !ok {
		return nil
	}
	var sb, sd, sm float64
	n := 0
	for k := y - 9; k <= y; k++ {
		bv, ok1 := b[k]
		dv, ok2 := d[k]
		mv, ok3 := m[k]
		if !ok1 || !ok2 || !ok3 {
			continue
		}
		sb, sd, sm = sb+bv, sd+dv, sm+mv
		n++
	}
	if n < 10 {
		return nil
	}
	text := fmt.Sprintf("Za posledních 10 let se %s %s a %s %s; stěhováním %s %s.",
		Plural(sb, "narodilo", "narodily", "narodilo"), Count(sb, "dítě", "děti", "dětí"),
		Plural(sd, "zemřel", "zemřeli", "zemřelo"), Count(sd, "člověk", "lidé", "lidí"),
		plVerb(sm, sm), Count(math.Abs(sm), "obyvatel", "obyvatelé", "obyvatel"))
	nat := sb - sd
	switch {
	case math.Abs(sm) > 2*math.Abs(nat):
		text += " O vývoji tak rozhodovalo hlavně stěhování."
	case math.Abs(nat) > 2*math.Abs(sm):
		text += " O vývoji tak rozhodoval hlavně " + moreLess(nat, "přirozený přírůstek (víc narozených než zemřelých).", "přirozený úbytek (víc zemřelých než narozených).")
	}
	return []Fact{{ID: "pricina", Slot: SlotDriver, Always: true, Text: text, ChartRef: "prirustek", Glosses: []string{"saldo"}}}
}

// ---------------------------------------------------------------- comparison (modelled rates)

func deviations(in Input) []Fact {
	if in.Base == nil || !in.Obec.HasModel() {
		return nil
	}
	w := in.Model.Window
	var out []Fact
	for _, ms := range measures {
		est := ms.est(in.Obec)
		baseRate := dash.Rate(ms.raw(in.Base), in.Base.Mid(), 1, w)
		ys := make([]int, 0, len(est))
		for y := range est {
			if _, ok := baseRate[y]; ok {
				ys = append(ys, y)
			}
		}
		if len(ys) == 0 {
			continue
		}
		y := slices.Max(ys)
		e, b := est[y], baseRate[y]
		p := e.ProbAbove(b)
		conf := math.Max(p, 1-p)
		if conf < 0.9 { // kept with score 0, so the review table shows it
			out = append(out, Fact{ID: ms.id + "-srovnani", Slot: SlotCompare, Score: Score{Policy: ms.policy, Reliability: 1},
				Text: fmt.Sprintf("%s se od srovnávací skupiny (%s) výrazně neliší: odhadem %s ‰ oproti %s ‰ (pravděpodobnost, že je %s, %s).",
					ms.noun, in.BaseLabel, Dec(1000*e.Rate, 1), Dec(1000*b, 1), moreLess(e.Rate-b, "vyšší", "nižší"), Pct(conf))})
			continue
		}
		strength := "spíše"
		if conf > 0.975 {
			strength = "zřetelně"
		}
		var mag float64
		if ms.logScale && e.Rate > 0 && b > 0 {
			mag = math.Abs(math.Log(e.Rate/b)) * 5
		} else {
			mag = math.Abs(e.Rate-b) * 1000 / 5
		}
		text := fmt.Sprintf("%s je %s %s než ve srovnávací skupině (%s): odhadem %s ‰ ročně oproti %s ‰ (průměr let %d–%d).",
			ms.noun, strength, moreLess(e.Rate-b, "vyšší", "nižší"), in.BaseLabel,
			Dec(1000*e.Rate, 1), Dec(1000*b, 1), y-w+1, y)
		obs := dash.Rate(ms.raw(in.Obec), in.Obec.Mid(), 1, w)
		out = append(out, Fact{
			ID: ms.id + "-srovnani", Slot: SlotCompare, Text: text,
			Score:   Score{Deviation: mag * (conf - 0.5) * 2, Policy: ms.policy, Reliability: 1},
			Chart:   compareChart(in, ms, e, b, obs[y], y),
			Glosses: []string{"odhad", "promile", "srovnani"},
		})
	}
	return out
}

// compareChart: the obec's estimate with its interval, its observed rate and the group's.
func compareChart(in Input, ms measure, e dash.Est, base, observed float64, y int) *dash.Chart {
	w := in.Model.Window
	rows := []map[string]any{
		{"uzemi": in.Obec.Label + " (odhad)", "hodnota": 1000 * e.Rate, "od": 1000 * e.Lo, "do": 1000 * e.Hi, "obec": true},
		{"uzemi": in.Obec.Label + " (skutečnost)", "hodnota": 1000 * observed, "od": nil, "do": nil, "obec": false},
		{"uzemi": in.BaseLabel, "hodnota": 1000 * base, "od": nil, "do": nil, "obec": false},
	}
	pct := fmt.Sprintf("%.0f %%", 100*in.Model.Level)
	return dash.NewChart("fakt-"+ms.id, []string{"uzemi", "hodnota", "od", "do", "obec"}, rows, dash.ChartArgs{
		Type: "bar", Title: fmt.Sprintf("%s: obec a srovnání", ms.noun),
		Subtitle: fmt.Sprintf("Na 1 000 obyvatel ročně, průměr let %d–%d", y-w+1, y),
		Aes: []dash.Aes{{Type: "x", Field: "uzemi", Label: "Území"},
			{Type: "y", Field: "hodnota", Label: ms.noun, Unit: "‰"}, {Type: "highlight", Field: "obec"}},
		Options: map[string]any{"table": []map[string]any{
			{"field": "od", "label": "Odhad, dolní mez " + pct, "unit": "‰"},
			{"field": "do", "label": "Odhad, horní mez " + pct, "unit": "‰"}}},
		Sources: in.Sources,
		Note:    "Odhad: události obce za " + fmt.Sprint(w) + " roky doplněné o zkušenost srovnatelných obcí; viz „Jak to měříme“.",
	})
}

// ---------------------------------------------------------------- ranks in the size band

func ranks(in Input) []Fact {
	if in.Band == nil {
		return nil
	}
	var out []Fact
	for _, r := range []struct {
		ms    measure
		rates map[int]float64
	}{{measures[0], in.Band.Births}, {measures[2], in.Band.Migration}} {
		own, ok := r.rates[in.Band.Self]
		if !ok || len(r.rates) < 20 {
			continue
		}
		below := 0
		for _, v := range r.rates {
			if v < own {
				below++
			}
		}
		q := float64(below) / float64(len(r.rates)-1)
		var top string
		switch {
		case q >= 0.9:
			top = "10 % nejvyšších"
		case q <= 0.1:
			top = "10 % nejnižších"
		default: // kept with score 0, so the review table shows it
			out = append(out, Fact{ID: r.ms.id + "-poradi", Slot: SlotCompare, Score: Score{Policy: r.ms.policy, Reliability: 1},
				Text: fmt.Sprintf("%s je obec uprostřed skupiny „%s“: vyšší hodnotu má %s obcí.",
					capitalize(r.ms.instr), in.Band.Label, Pct(1-q))})
			continue
		}
		text := fmt.Sprintf("%s se řadí mezi %s z %s skupiny „%s“ (průměr let %d–%d).",
			capitalize(r.ms.instr), top, Count(float64(len(r.rates)), "obce", "obcí", "obcí"), in.Band.Label,
			in.Band.Year-in.Model.Window+1, in.Band.Year)
		out = append(out, Fact{ID: r.ms.id + "-poradi", Slot: SlotCompare, Text: text,
			Score:   Score{Deviation: (math.Abs(q-0.5) - 0.35) * 8, Policy: r.ms.policy, Reliability: 1},
			Glosses: []string{"velikost", "odhad"}})
	}
	return out
}

func capitalize(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// ---------------------------------------------------------------- age structure

func ageFacts(in Input) []Fact {
	kids, seniors, total := in.Obec.AgeEnd("0 - 14 let"), in.Obec.AgeEnd("65 a více let"), in.Obec.AgeEnd("")
	y, ok := lastYear(total)
	if !ok || total[y] == 0 {
		return nil
	}
	var out []Fact
	// crossover: since when seniors outnumber children
	if seniors[y] > kids[y] {
		since := y
		for k := y - 1; ; k-- {
			s, ok1 := seniors[k]
			c, ok2 := kids[k]
			if !ok1 || !ok2 || s <= c {
				break
			}
			since = k
		}
		if _, ok := seniors[since-1]; ok {
			out = append(out, Fact{ID: "seniori-deti", Slot: SlotAge, Text: fmt.Sprintf(
				"Od roku %d žije v obci víc lidí nad 65 let než dětí do 14 let (%d: %s seniorů, %s dětí).",
				since, y, Int(seniors[y]), Int(kids[y])),
				Score: Score{Change: 0.6, Policy: 1.1, Reliability: 1}, ChartRef: "vek-skupiny"})
		}
	}
	reliability := math.Min(1, total[y]/500)
	for _, g := range []struct {
		id, who, age string
		v            dash.Values
		policy       float64
	}{{"deti", "Děti do 14 let", "0 - 14 let", kids, 1.2}, {"seniori", "Lidé nad 65 let", "65 a více let", seniors, 1.1}} {
		share := g.v[y] / total[y]
		text := fmt.Sprintf("%s tvoří %s obyvatel", g.who, Pct(share))
		sc := Score{Policy: g.policy, Reliability: reliability}
		if t0 := in.Obec.AgeEnd("")[2000]; t0 > 0 {
			s0 := g.v[2000] / t0
			text += fmt.Sprintf(" (v roce 2000 %s)", Pct(s0))
			sc.Change = math.Abs(share-s0) / s0
		}
		if in.Base != nil {
			bt, bv := in.Base.AgeEnd(""), in.Base.AgeEnd(g.age)
			if bt[y] > 0 {
				bs := bv[y] / bt[y]
				text += fmt.Sprintf(", %s než ve srovnávací skupině (%s, %s)", moreLess(share-bs, "víc", "méně"), in.BaseLabel, Pct(bs))
				sc.Deviation = math.Abs(share-bs) / bs * 4
			}
		}
		out = append(out, Fact{ID: g.id + "-podil", Slot: SlotAge, Text: text + ".", Score: sc, ChartRef: "vek-skupiny-srovnani"})
	}
	return out
}

// ---------------------------------------------------------------- caveats

func caveats(in Input) []Fact {
	var out []Fact
	mid := in.Obec.Mid()
	if y, ok := lastYear(mid); ok && mid[y] < 1000 {
		out = append(out, Fact{ID: "mala-obec", Slot: SlotCaveat, Always: true, Glosses: []string{"odhad"},
			Text: fmt.Sprintf("V malé obci se jednotlivé roky liší o pár lidí, které nic neznamenají; srovnání proto používá odhady za %d roky.", in.Model.Window)})
	}
	if unusual(in.Obec.Pop(), 2021) {
		out = append(out, Fact{ID: "scitani", Slot: SlotCaveat, Always: true,
			Text: "Počty obyvatel od roku 2021 navazují na sčítání lidu, takže část změny mezi lety 2020 a 2021 je jen statistická oprava."})
	}
	if spike(in.Obec.Migration(), 2022) {
		out = append(out, Fact{ID: "uprchlici", Slot: SlotCaveat, Always: true,
			Text: "Ve stěhování v roce 2022 se projevuje započítání uprchlíků z Ukrajiny s dočasnou ochranou."})
	}
	return out
}

// unusual: the change into year y is more than twice the typical yearly change.
func unusual(v dash.Values, y int) bool {
	a, ok1 := v[y]
	b, ok2 := v[y-1]
	if !ok1 || !ok2 {
		return false
	}
	var ds []float64
	for k := range v {
		if c, ok := v[k-1]; ok && k != y {
			ds = append(ds, math.Abs(v[k]-c))
		}
	}
	if len(ds) < 5 {
		return false
	}
	sort.Float64s(ds)
	return math.Abs(a-b) > 2*ds[len(ds)/2] && math.Abs(a-b) >= 10
}

// spike: the value in year y is well above its typical size.
func spike(v dash.Values, y int) bool {
	x, ok := v[y]
	if !ok {
		return false
	}
	var ds []float64
	for k, c := range v {
		if k != y {
			ds = append(ds, math.Abs(c))
		}
	}
	if len(ds) < 5 {
		return false
	}
	sort.Float64s(ds)
	return x > 2*ds[len(ds)/2] && x >= 10
}
