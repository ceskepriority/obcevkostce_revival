package dash

import "fmt"

// The demografie dashboard. Each chart of the obec is
// followed by its comparison with the selected territories, one line each.

const smooth = 3 // years in the trailing moving average of rates

var (
	ageKeys   = []string{"0 - 14 let", "15 - 64 let", "65 a více let"}
	ageLabel  = map[string]string{"0 - 14 let": "0–14 let", "15 - 64 let": "15–64 let", "65 a více let": "65 a více let"}
	ageCol    = map[string]string{"0 - 14 let": "v0", "15 - 64 let": "v1", "65 a více let": "v2"}
	agePalett = []string{"#6250d6", "#eb6834", "#0f9aa8"} // age groups: apart from the growth chart's blue/red
)

// Section is a heading placed before the chart pair that opens it.
type Section struct{ ID, Title string }

// Pair is a chart of the obec and its comparison. CompareModel, when set, is the
// comparison with the obce's modelled rates instead of their observed ones.
type Pair struct {
	Section      *Section
	Chart        string
	Compare      string
	CompareModel string
}

// Input of a dashboard: the obec, the comparison territories and the ČSÚ sources by dataset.
type Input struct {
	Obec    *Territory
	Peers   []*Territory
	Sources map[string]Source // OBY01B01, OBY02E, OBY06A
	CmpNote string            // describes the comparison territories
	Model   ModelInfo         // the model run, when there are modelled rates
}

// ModelInfo describes the model run behind the modelled rates.
type ModelInfo struct {
	Window int     // years pooled
	Level  float64 // credible interval, e.g. 0.9
	Prior  string  // what the estimates are pulled towards
}

// Demografie returns the charts by id and the page layout.
func Demografie(in Input) (map[string]*Chart, []Pair) {
	me := in.Obec
	terrs := append([]*Territory{me}, in.Peers...)
	charts := map[string]*Chart{}
	var pairs []Pair
	add := func(sec *Section, a, b *Chart) {
		charts[a.Spec.ID], charts[b.Spec.ID] = a, b
		pairs = append(pairs, Pair{Section: sec, Chart: a.Spec.ID, Compare: b.Spec.ID})
	}

	x := Aes{Type: "x", Field: "rok", Label: "Rok", Format: "year"}
	// territories by colour; the obec stands out (thicker line)
	byTerritory := []Aes{{Type: "colour", Field: "uzemi", Label: "Území"}, {Type: "highlight", Field: "obec"}}
	cmpCols := func(cols ...string) []string { return append([]string{"rok", "uzemi", "obec"}, cols...) }
	cmpRow := func(t *Territory, y int) map[string]any {
		return map[string]any{"rok": y, "uzemi": t.Label, "obec": t.Self}
	}
	srcOby, srcAge, srcMig := in.Sources["OBY01B01"], in.Sources["OBY02E"], in.Sources["OBY06A"]
	smoothNote := fmt.Sprintf("Míry jsou vyhlazené %dletým klouzavým průměrem (součet událostí za %d roky / součet středních stavů).", smooth, smooth)
	cmpNote := in.CmpNote

	// ---------- 1. population
	pop := me.Pop()
	var rows []map[string]any
	for _, y := range years(pop) {
		rows = append(rows, map[string]any{"rok": y, "obyvatele": pop[y]})
	}
	a := newChart("obyvatele", []string{"rok", "obyvatele"}, rows, chartArgs{census: true,
		typ: "line", title: "Počet obyvatel", subtitle: "Počet obyvatel k 31. 12. daného roku",
		aes:     []Aes{x, {Type: "y", Field: "obyvatele", Label: "Počet obyvatel"}},
		sources: []Source{srcOby}, options: map[string]any{"y_zero": false}})

	rows = nil
	for _, t := range terrs {
		p := t.Pop()
		ys := years(p)
		if len(ys) == 0 {
			continue
		}
		base, ok := p[2000]
		if !ok {
			base = p[ys[0]]
		}
		if base == 0 {
			continue
		}
		for _, y := range ys {
			r := cmpRow(t, y)
			r["zmena"] = p[y]/base - 1
			rows = append(rows, r)
		}
	}
	// the change since 2000 in %, not an index: the same shape, but the values are the ones the
	// text gives ("od roku 2000 přibylo 6,2 %"), and 100 cannot be read as people
	b := newChart("obyvatele-srovnani", cmpCols("zmena"), rows, chartArgs{census: true,
		typ: "line", title: "Změna počtu obyvatel od roku 2000",
		subtitle: "Stav k 31. 12. daného roku oproti roku 2000",
		aes:      append([]Aes{x, {Type: "y", Field: "zmena", Label: "Změna od roku 2000", Format: "percent"}}, byTerritory...),
		sources:  []Source{srcOby}, options: map[string]any{"y_zero": true, "end_labels": "signed"},
		note: cmpNote})
	add(&Section{"pocet-obyvatel", "Počet obyvatel"}, a, b)

	// ---------- 2. growth
	nat, mig, mid := me.Natural(), me.Migration(), me.Mid()
	rows = nil
	for _, y := range years(nat, mig) {
		for _, s := range []struct {
			name string
			v    Values
		}{{"Přirozený přírůstek", nat}, {"Čistá migrace", mig}} {
			rows = append(rows, map[string]any{"rok": y, "slozka": s.name, "osoby": s.v[y], "podil": div(s.v[y], mid, y)})
		}
	}
	// colours: the two parts of the change (green, orange) are not the flows behind them, where
	// blue adds people and red takes them away, in both tabs alike
	partColours := map[string]string{"Přirozený přírůstek": "#1E9E77", "Čistá migrace": "#E3A008"}
	flowColours := map[string]string{"Živě narození": "#2F6DB5", "Přistěhovalí": "#2F6DB5",
		"Zemřelí": "#D7141A", "Vystěhovalí": "#D7141A"}
	// the two parts as the counts behind them (grant forms ask for births per year): tabs with
	// rows of their own, not more charts
	births, deaths := me.Births(), me.Deaths()
	for _, y := range years(births, deaths) {
		for _, s := range []struct {
			name string
			v    Values
			sign float64
		}{{"Živě narození", births, 1}, {"Zemřelí", deaths, -1}} {
			if v, ok := s.v[y]; ok {
				rows = append(rows, map[string]any{"rok": y, "udalost": s.name, "pocet": s.sign * v})
			}
		}
	}
	arr, dep := me.Get(arrivals, nil), me.Get(departures, nil)
	for _, y := range years(arr, dep) {
		for _, s := range []struct {
			name string
			v    Values
			sign float64
		}{{"Přistěhovalí", arr, 1}, {"Vystěhovalí", dep, -1}} {
			if v, ok := s.v[y]; ok {
				rows = append(rows, map[string]any{"rok": y, "smer": s.name, "stehovani": s.sign * v})
			}
		}
	}
	a = newChart("prirustek", []string{"rok", "slozka", "osoby", "podil", "udalost", "pocet", "smer", "stehovani"}, rows, chartArgs{
		typ: "bar", title: "Populační růst",
		subtitle: "Změna počtu obyvatel rozdělená na [přirozený přírůstek::Živě narození − zemřelí] " +
			"a [čistou migraci::Přistěhovalí − vystěhovalí]",
		tabs: []Tab{{ID: "abs", Label: "Osoby"}, {ID: "pct", Label: "% obyvatel"},
			{ID: "udalosti", Label: "Přirozený přírůstek"}, {ID: "stehovani", Label: "Migrace"}},
		aes: []Aes{x, {Type: "y", Field: "osoby", Label: "Změna", Unit: "os.", Tab: "abs"},
			{Type: "y", Field: "podil", Label: "Změna", Format: "percent", Tab: "pct"},
			{Type: "fill", Field: "slozka", Label: "Složka", Tab: "abs", Colours: partColours},
			{Type: "fill", Field: "slozka", Label: "Složka", Tab: "pct", Colours: partColours},
			{Type: "y", Field: "pocet", Label: "Osoby za rok", Unit: "os.", Tab: "udalosti"},
			{Type: "fill", Field: "udalost", Label: "Událost", Tab: "udalosti", Colours: flowColours},
			{Type: "y", Field: "stehovani", Label: "Osoby za rok", Unit: "os.", Tab: "stehovani"},
			{Type: "fill", Field: "smer", Label: "Stěhování", Tab: "stehovani", Colours: flowColours}},
		sources: []Source{srcOby}, note: "Podíl = změna / počet obyvatel k 1. 7. Na kartách Přirozený přírůstek a Migrace " +
			"jsou zemřelí a vystěhovalí záporně jen pro přehlednost, jako v účetnictví: co obyvatele ubírá, je pod nulou. " +
			"Jde o počty lidí, ne o záporné hodnoty."})

	rows = nil
	for _, t := range terrs {
		natT, migT := t.Natural(), t.Migration()
		both := Values{}
		for _, y := range years(natT, migT) {
			both[y] = natT[y] + migT[y]
		}
		n, m, c := Rate(natT, t.Mid(), 1000, smooth), Rate(migT, t.Mid(), 1000, smooth), Rate(both, t.Mid(), 1000, smooth)
		for _, y := range yearsAny(n, m) {
			r := cmpRow(t, y)
			r["celkem"], r["prirozeny"], r["migrace"] = opt(c, y), opt(n, y), opt(m, y)
			rows = append(rows, r)
		}
	}
	b = newChart("prirustek-srovnani", cmpCols("celkem", "prirozeny", "migrace"), rows, chartArgs{
		typ: "line", title: "Populační růst ve srovnání",
		subtitle: fmt.Sprintf("Na 1 000 obyvatel, %dletý klouzavý průměr", smooth),
		tabs:     []Tab{{ID: "tot", Label: "Celkový přírůstek"}, {ID: "nat", Label: "Přirozený přírůstek"}, {ID: "mig", Label: "Čistá migrace"}},
		aes: append([]Aes{x,
			{Type: "y", Field: "celkem", Label: "Celkový přírůstek", Unit: "‰", Tab: "tot"},
			{Type: "y", Field: "prirozeny", Label: "Přirozený přírůstek", Unit: "‰", Tab: "nat"},
			{Type: "y", Field: "migrace", Label: "Čistá migrace", Unit: "‰", Tab: "mig"}}, byTerritory...),
		sources: []Source{srcOby}, note: smoothNote + " " + cmpNote})
	add(nil, a, b)
	if me.HasModel() {
		rows = nil
		for _, t := range terrs {
			if t.HasModel() {
				c, n, m := t.TotalM(), t.NaturalM(), t.MigrationM()
				for _, y := range yearsEst(c, n, m) {
					r := cmpRow(t, y)
					r["uzemi"] = t.Label + " (odhad)"
					r["celkem"], r["prirozeny"], r["migrace"] = permil(c, y), permil(n, y), permil(m, y)
					r["celkem_od"], r["celkem_do"] = permilLo(c, y), permilHi(c, y)
					r["prirozeny_od"], r["prirozeny_do"] = permilLo(n, y), permilHi(n, y)
					r["migrace_od"], r["migrace_do"] = permilLo(m, y), permilHi(m, y)
					rows = append(rows, r)
				}
			}
			if t.HasModel() && !t.Self {
				continue // other obce: the estimate only
			}
			natT, migT := t.Natural(), t.Migration()
			both := Values{}
			for _, y := range years(natT, migT) {
				both[y] = natT[y] + migT[y]
			}
			n, m, c := Rate(natT, t.Mid(), 1000, smooth), Rate(migT, t.Mid(), 1000, smooth), Rate(both, t.Mid(), 1000, smooth)
			for _, y := range yearsAny(n, m) {
				r := cmpRow(t, y)
				if t.Self {
					r["uzemi"], r["obec"] = t.Label+" (skutečnost)", false
				}
				r["celkem"], r["prirozeny"], r["migrace"] = opt(c, y), opt(n, y), opt(m, y)
				rows = append(rows, r)
			}
		}
		bm := newChart("prirustek-srovnani-odhad", cmpCols("celkem", "prirozeny", "migrace",
			"celkem_od", "celkem_do", "prirozeny_od", "prirozeny_do", "migrace_od", "migrace_do"), rows, chartArgs{
			typ: "line", title: "Populační růst ve srovnání: odhad",
			subtitle: fmt.Sprintf("Na 1 000 obyvatel; u obcí odhad modelem za %d roky, u skupin skutečnost", in.Model.Window),
			tabs:     b.Spec.Tabs, aes: b.Spec.Aes,
			options: intervalTable(in.Model.Level, []string{"celkem", "prirozeny", "migrace"},
				[]string{"celkový přírůstek", "přirozený přírůstek", "čistá migrace"}),
			sources: []Source{srcOby}, note: in.Model.note() + " " + cmpNote})
		charts[bm.Spec.ID] = bm
		pairs[len(pairs)-1].CompareModel = bm.Spec.ID
	}

	// ---------- 3. age groups
	total := me.AgeEnd("")
	rows = nil
	for _, y := range years(total, me.AgeEnd(ageKeys[0]), me.AgeEnd(ageKeys[1]), me.AgeEnd(ageKeys[2])) {
		for _, k := range ageKeys {
			v := me.AgeEnd(k)[y]
			rows = append(rows, map[string]any{"rok": y, "skupina": ageLabel[k], "osoby": v, "podil": div(v, total, y)})
		}
	}
	a = newChart("vek-skupiny", []string{"rok", "skupina", "osoby", "podil"}, rows, chartArgs{census: true,
		typ: "line", title: "Věkové složení", subtitle: "Obyvatelé v hlavních věkových skupinách k 31. 12.",
		tabs: []Tab{{ID: "pct", Label: "Podíl"}, {ID: "abs", Label: "Osoby"}},
		aes: []Aes{x, {Type: "y", Field: "podil", Label: "Podíl", Format: "percent", Tab: "pct"},
			{Type: "y", Field: "osoby", Label: "Počet obyvatel", Tab: "abs"},
			{Type: "colour", Field: "skupina", Label: "Věková skupina"}},
		sources: []Source{srcAge}, options: map[string]any{"palette": agePalett, "facet": true}})

	var ageTabList []Tab
	for _, k := range ageKeys { // every chart: 0–14, 15–64, 65+
		ageTabList = append(ageTabList, Tab{ID: ageCol[k], Label: ageLabel[k]})
	}
	ageAes := func(label func(k string) string, unit, format string) []Aes {
		out := []Aes{x}
		for _, k := range ageKeys {
			out = append(out, Aes{Type: "y", Field: ageCol[k], Label: label(k), Unit: unit, Format: format, Tab: ageCol[k]})
		}
		return append(out, byTerritory...)
	}
	rows = nil
	for _, t := range terrs {
		tot := t.AgeEnd("")
		for _, y := range years(tot) {
			r := cmpRow(t, y)
			for _, k := range ageKeys {
				r[ageCol[k]] = nil
				if v, ok := t.AgeEnd(k)[y]; ok {
					r[ageCol[k]] = div(v, tot, y)
				}
			}
			rows = append(rows, r)
		}
	}
	b = newChart("vek-skupiny-srovnani", cmpCols("v0", "v1", "v2"), rows, chartArgs{census: true,
		typ: "line", title: "Věkové složení ve srovnání", subtitle: "Podíl obyvatel věkové skupiny k 31. 12., %",
		tabs:    ageTabList,
		aes:     ageAes(func(k string) string { return "Podíl " + ageLabel[k] }, "", "percent"),
		sources: []Source{srcAge}, options: map[string]any{"y_zero": false}, note: cmpNote})
	add(&Section{"vekova-struktura", "Věková struktura"}, a, b)

	// ---------- 4. dependency
	type ratio struct {
		name, col string
		f         func(k, w, o float64) float64
	}
	ratios := []ratio{ // order of the obec's chart
		{"Dětská", "detska", func(k, w, o float64) float64 { return 100 * k / w }},
		{"Seniorská", "seniorska", func(k, w, o float64) float64 { return 100 * o / w }},
		{"Celková", "celkova", func(k, w, o float64) float64 { return 100 * (k + o) / w }},
	}
	depYears := func(t *Territory) (ys []int, k, w, o Values) {
		k, w, o = t.AgeEnd(ageKeys[0]), t.AgeEnd(ageKeys[1]), t.AgeEnd(ageKeys[2])
		for _, y := range years(k, w, o) {
			if w[y] != 0 {
				ys = append(ys, y)
			}
		}
		return
	}
	depNote := "Vypočteno z počtu obyvatel podle základních věkových skupin. Dětská = (0–14) / (15–64), " +
		"seniorská = (65+) / (15–64), celková = součet obou; vše × 100."
	rows = nil
	ys, k, w, o := depYears(me)
	for _, r := range ratios {
		for _, y := range ys {
			rows = append(rows, map[string]any{"rok": y, "index": r.name, "hodnota": r.f(k[y], w[y], o[y])})
		}
	}
	a = newChart("zavislost", []string{"rok", "index", "hodnota"}, rows, chartArgs{census: true,
		typ: "line", title: "Děti a senioři na 100 lidí v produktivním věku",
		subtitle: "Index závislosti: počet [dětí::0–14 let] a [seniorů::65 a více let] na 100 obyvatel " +
			"v produktivním věku (15–64 let), k 31. 12.",
		aes: []Aes{x, {Type: "y", Field: "hodnota", Label: "Na 100 osob 15–64 let"},
			{Type: "colour", Field: "index", Label: "Závislost"}},
		sources: []Source{srcAge}, note: depNote})

	cmpRatios := ratios // tabs in the order of the obec's chart: Dětská, Seniorská, Celková
	rows = nil
	for _, t := range terrs {
		ys, k, w, o := depYears(t)
		for _, y := range ys {
			r := cmpRow(t, y)
			for _, q := range cmpRatios {
				r[q.col] = q.f(k[y], w[y], o[y])
			}
			if k[y] > 0 { // index stáří: seniors per 100 children, a tab of its own
				r["stari"] = 100 * o[y] / k[y]
			}
			rows = append(rows, r)
		}
	}
	depAes := []Aes{x}
	var depTabs []Tab
	for _, q := range cmpRatios {
		depTabs = append(depTabs, Tab{ID: q.col, Label: q.name})
		depAes = append(depAes, Aes{Type: "y", Field: q.col, Label: q.name + " závislost", Tab: q.col})
	}
	depTabs = append(depTabs, Tab{ID: "stari", Label: "Index stáří"})
	depAes = append(depAes, Aes{Type: "y", Field: "stari", Label: "Senioři na 100 dětí", Tab: "stari"})
	depNote += " Index stáří = (65+) / (0–14) × 100."
	b = newChart("zavislost-srovnani", cmpCols("detska", "seniorska", "celkova", "stari"), rows, chartArgs{census: true,
		typ: "line", title: "Děti a senioři na 100 lidí v produktivním věku: srovnání",
		subtitle: "Index závislosti na 100 obyvatel ve věku 15–64 let, k 31. 12.",
		tabs:     depTabs, aes: append(depAes, byTerritory...),
		sources: []Source{srcAge}, options: map[string]any{"y_zero": false}, note: depNote + " " + cmpNote})
	add(nil, a, b)

	// ---------- 5. net migration by age
	rows = nil
	for _, y := range years(me.MigrationAge(ageKeys[0]), me.MigrationAge(ageKeys[1]), me.MigrationAge(ageKeys[2])) {
		for _, k := range ageKeys {
			v := me.MigrationAge(k)[y]
			rows = append(rows, map[string]any{"rok": y, "skupina": ageLabel[k], "osoby": v, "podil": div(v, mid, y)})
		}
	}
	a = newChart("migrace-vek", []string{"rok", "skupina", "osoby", "podil"}, rows, chartArgs{
		typ: "bar", title: "Čistá migrace podle věku",
		subtitle: "Přistěhovalí − vystěhovalí v hlavních věkových skupinách",
		tabs:     []Tab{{ID: "abs", Label: "Osoby"}, {ID: "pct", Label: "% obyvatel"}},
		aes: []Aes{x, {Type: "y", Field: "osoby", Label: "Saldo", Unit: "os.", Tab: "abs"},
			{Type: "y", Field: "podil", Label: "Saldo", Format: "percent", Tab: "pct"},
			{Type: "fill", Field: "skupina", Label: "Věková skupina"}},
		sources: []Source{srcMig}, options: map[string]any{"palette": agePalett},
		note: "Podíl = saldo věkové skupiny / všichni obyvatelé k 1. 7., takže sloupec dává celkovou míru čisté migrace."})

	rows = nil
	for _, t := range terrs {
		rates := map[string]Values{}
		var all []Values
		for _, k := range ageKeys {
			rates[k] = Rate(t.MigrationAge(k), t.AgeMid(k), 1000, smooth)
			all = append(all, rates[k])
		}
		for _, y := range yearsAny(all...) {
			r := cmpRow(t, y)
			for _, k := range ageKeys {
				r[ageCol[k]] = opt(rates[k], y)
			}
			rows = append(rows, r)
		}
	}
	b = newChart("migrace-srovnani", cmpCols("v0", "v1", "v2"), rows, chartArgs{
		typ: "line", title: "Míra čisté migrace podle věku ve srovnání",
		subtitle: fmt.Sprintf("Saldo migrace na 1 000 obyvatel dané věkové skupiny, %dletý klouzavý průměr", smooth),
		tabs:     ageTabList,
		aes:      ageAes(func(k string) string { return "Čistá migrace " + ageLabel[k] }, "‰", ""),
		sources:  []Source{srcMig, srcAge},
		note:     "Obyvatelé věkové skupiny = průměr stavů k 1. 1. a 31. 12. " + smoothNote + " " + cmpNote})
	add(&Section{"migrace", "Migrace"}, a, b)
	if me.HasModel() {
		rows = nil
		for _, t := range terrs {
			if t.HasModel() {
				ests := map[string]Ests{}
				var all []Ests
				for _, k := range ageKeys {
					ests[k] = t.MigrationAgeM(k)
					all = append(all, ests[k])
				}
				for _, y := range yearsEst(all...) {
					r := cmpRow(t, y)
					r["uzemi"] = t.Label + " (odhad)"
					for _, k := range ageKeys {
						r[ageCol[k]] = permil(ests[k], y)
						r[ageCol[k]+"_od"], r[ageCol[k]+"_do"] = permilLo(ests[k], y), permilHi(ests[k], y)
					}
					rows = append(rows, r)
				}
				if !t.Self {
					continue
				}
			}
			rates := map[string]Values{}
			var all []Values
			for _, k := range ageKeys {
				rates[k] = Rate(t.MigrationAge(k), t.AgeMid(k), 1000, smooth)
				all = append(all, rates[k])
			}
			for _, y := range yearsAny(all...) {
				r := cmpRow(t, y)
				if t.Self {
					r["uzemi"], r["obec"] = t.Label+" (skutečnost)", false
				}
				for _, k := range ageKeys {
					r[ageCol[k]] = opt(rates[k], y)
				}
				rows = append(rows, r)
			}
		}
		bm := newChart("migrace-srovnani-odhad", cmpCols("v0", "v1", "v2", "v0_od", "v0_do", "v1_od", "v1_do", "v2_od", "v2_do"),
			rows, chartArgs{
				typ: "line", title: "Míra čisté migrace podle věku ve srovnání: odhad",
				subtitle: fmt.Sprintf("Saldo migrace na 1 000 obyvatel dané věkové skupiny; u obcí odhad modelem za %d roky, u skupin skutečnost", in.Model.Window),
				tabs:     b.Spec.Tabs, aes: b.Spec.Aes,
				options: intervalTable(in.Model.Level, []string{"v0", "v1", "v2"},
					[]string{"0–14 let", "15–64 let", "65+ let"}),
				sources: []Source{srcMig, srcAge},
				note:    in.Model.note() + " " + cmpNote})
		charts[bm.Spec.ID] = bm
		pairs[len(pairs)-1].CompareModel = bm.Spec.ID
	}

	return charts, pairs
}

func (m ModelInfo) note() string {
	return fmt.Sprintf("Odhad modelem: události obce za %d roky doplněné o zkušenost srovnatelných obcí (%s), "+
		"tím víc, čím je obec menší. Obec je v grafu i se skutečnými hodnotami. Tabulka a CSV uvádějí %.0f%% interval odhadu.",
		m.Window, m.Prior, 100*m.Level)
}

// intervalTable: extra table columns with the bounds of the estimates.
func intervalTable(level float64, fields, labels []string) map[string]any {
	var cols []map[string]any
	for i, f := range fields {
		pct := fmt.Sprintf("%.0f %%", 100*level)
		cols = append(cols,
			map[string]any{"field": f + "_od", "label": "Odhad " + labels[i] + ", dolní mez " + pct, "unit": "‰"},
			map[string]any{"field": f + "_do", "label": "Odhad " + labels[i] + ", horní mez " + pct, "unit": "‰"})
	}
	return map[string]any{"table": cols}
}

// yearsEst returns the sorted years present in all of es.
func yearsEst(es ...Ests) []int {
	vs := make([]Values, len(es))
	for i, e := range es {
		vs[i] = Values{}
		for y := range e {
			vs[i][y] = 0
		}
	}
	return years(vs...)
}

func permil(e Ests, y int) any {
	if v, ok := e[y]; ok {
		return 1000 * v.Rate
	}
	return nil
}
func permilLo(e Ests, y int) any {
	if v, ok := e[y]; ok {
		return 1000 * v.Lo
	}
	return nil
}
func permilHi(e Ests, y int) any {
	if v, ok := e[y]; ok {
		return 1000 * v.Hi
	}
	return nil
}

// Datasets whose sources the dashboard cites.
var Datasets = []string{"OBY01B01", "OBY02E", "OBY06A"}
