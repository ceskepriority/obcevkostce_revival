package narrative

import (
	"strings"
	"testing"

	"obcevkostce/web/dash"
)

func TestCzech(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{Int(9716), "9 716"},
		{Int(-1234567), "−1 234 567"},
		{Dec(8.26, 1), "8,3"},
		{Dec(4.0, 1), "4"},
		{Pct(0.062), "6,2 %"},
		{SignedPct(-0.015), "−1,5 %"},
		{Count(3, "dítě", "děti", "dětí"), "3 děti"},
		{Count(77, "dítě", "děti", "dětí"), "77 dětí"},
		{NewSubject("Město", "Nové Město na Moravě").In, "Ve městě Nové Město na Moravě"},
		{NewSubject("Obec", "Radešínská Svratka").Past("měl"), "měla"},
		{NewSubject("Městys", "Bobrová").In, "V městysi Bobrová"},
		{NewSubject("Hlavní město", "Praha").In, "V Praze"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestPhraseNamesEveryComparatorInSelectionOrder(t *testing.T) {
	taken := map[string]bool{}
	orp := NewComparator("SO ORP X", "SO ORP", nil, taken)
	cr := NewComparator("Česko", "stát", nil, taken)
	band := NewComparator("Obce 500–999 obyvatel", "velikost", nil, taken)
	kraj2 := NewComparator("Kraj Y", "kraj", nil, taken)
	kraj3 := NewComparator("Kraj Z", "kraj", nil, taken)
	if kraj3.Loc != "ve skupině „Kraj Z“" || kraj2.Loc != "v kraji" {
		t.Fatalf("second kraj named %q", kraj3.Loc)
	}
	got := Phrase([]Cmp{
		{With: orp, Verdict: Higher, Interest: 0.95},
		{With: band, Verdict: Similar},
		{With: cr, Verdict: Higher, Strong: true, Interest: 0.99},
		{With: kraj2, Verdict: Higher, Interest: 0.93},
	}, Forms{"vyšší", "nižší", "srovnatelná", false})
	// the selection's order, whatever the strength; same verdicts share the first one's place
	if want := "vyšší než v SO ORP i v kraji, srovnatelná s podobně velkými obcemi a výrazně vyšší než v ČR"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A small growing obec with a high birth rate, against a big region.
func TestDemografieSmallObec(t *testing.T) {
	var rows, base []dash.Row
	age := func(a string) map[string]string { return map[string]string{"věk": a} }
	for y := 2000; y <= 2025; y++ {
		pop := 580 + float64(y-2000)*1.5
		rows = append(rows,
			dash.Row{Indicator: "czso.2406K", Year: y, Value: pop},
			dash.Row{Indicator: "czso.9379W", Year: y, Value: pop},
			dash.Row{Indicator: "czso.4355ZN", Year: y, Value: 8},
			dash.Row{Indicator: "czso.5393", Year: y, Value: 6},
			dash.Row{Indicator: "czso.5401", Year: y, Value: 2},
			dash.Row{Indicator: "czso.5402", Year: y, Value: 0},
			dash.Row{Indicator: "czso.5436", Year: y, Value: 38 + float64(y-2000)*0.1},
			dash.Row{Indicator: "czso.2406K2", Year: y, Value: pop},
			dash.Row{Indicator: "czso.2406K2", Breakdown: age("0 - 14 let"), Year: y, Value: 0.2 * pop},
			dash.Row{Indicator: "czso.2406K2", Breakdown: age("15 - 64 let"), Year: y, Value: 0.65 * pop},
			dash.Row{Indicator: "czso.2406K2", Breakdown: age("65 a více let"), Year: y, Value: 0.15 * pop},
		)
		base = append(base,
			dash.Row{Indicator: "czso.2406K", Year: y, Value: 40000 - float64(y-2000)*20},
			dash.Row{Indicator: "czso.9379W", Year: y, Value: 40000},
			dash.Row{Indicator: "czso.4355ZN", Year: y, Value: 360},
			dash.Row{Indicator: "czso.5393", Year: y, Value: 400},
			dash.Row{Indicator: "czso.5402", Year: y, Value: 0},
			dash.Row{Indicator: "czso.5436", Year: y, Value: 43},
			dash.Row{Indicator: "czso.2406K2", Year: y, Value: 40000},
			dash.Row{Indicator: "czso.2406K2", Breakdown: age("0 - 14 let"), Year: y, Value: 6000},
			dash.Row{Indicator: "czso.2406K2", Breakdown: age("15 - 64 let"), Year: y, Value: 25000},
			dash.Row{Indicator: "czso.2406K2", Breakdown: age("65 a více let"), Year: y, Value: 9000},
		)
	}
	me := dash.NewTerritory("Ves", true, rows)
	me.SetModel([]dash.ModelRow{
		{Indicator: "czso.4355ZN", Year: 2025, Rate: 0.0125, Lo: 0.0110, Hi: 0.0140, Shape: 400, PostRate: 32000, Exposure: 1850, K: 9000},
		{Indicator: "czso.5393", Year: 2025, Rate: 0.0100, Lo: 0.0085, Hi: 0.0115, Shape: 300, PostRate: 30000, Exposure: 1850, K: 5000},
	})
	orp := NewComparator("SO ORP Město", "SO ORP", dash.NewTerritory("SO ORP Město", false, base), map[string]bool{})
	a := Demografie(Input{Subject: NewSubject("Obec", "Ves"), Obec: me, Comparators: []*Comparator{orp},
		Ranks: &Ranks{Region: orp, RegionRank: 3, RegN: 30, CRRank: 1500, CRN: 6258},
		Model: dash.ModelInfo{Window: 3, Level: 0.9, Prior: "srovnatelné obce"}})
	text := a.Plain()
	for _, want := range []string{
		"V obci Ves žije 618 obyvatel – jde o 3. největší obec v SO ORP (z 30).",
		"Počet obyvatel dlouhodobě roste",
		"Obyvatel tu přibývá, zatímco v SO ORP ubylo 1,2\u00a0%.",
		"Odhadovaná porodnost je 12,5 ‰ (za 2023–2025 se narodilo 24\u00a0dětí) – výrazně vyšší než v SO ORP.",
		"průměrný věk 40,5\u00a0roku – populace je tedy mladší než v SO ORP",
		"Ve srovnání se SO ORP má obec výrazně vyšší podíl dětí, vyšší podíl lidí v produktivním věku a výrazně nižší podíl seniorů.",
		"převažují narození nad zemřelými, v průměru o 2 ročně",
		"Index závislosti je",
		"V malé obci",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if a.Charts["fakt-porodnost"] == nil || a.Charts["fakt-prumerny-vek"] == nil {
		t.Error("fact charts missing")
	}
}

func TestOneEyePerChartPerParagraph(t *testing.T) {
	a := Article{Paragraphs: []Paragraph{{Facts: []Fact{
		{ID: "a", ChartRef: "pop"}, {ID: "b", ChartRef: "cmp"}, {ID: "c", ChartRef: "pop"}, {ID: "d"},
	}}}}
	a.finish(nil)
	var eyes []string
	for _, f := range a.Paragraphs[0].Facts {
		if f.Eye {
			eyes = append(eyes, f.ID)
		}
	}
	if got := strings.Join(eyes, ","); got != "b,c" {
		t.Errorf("eyes on %s, want b,c", got)
	}
}

// popOnly: a territory with just its population in 2000 and 2025.
func popOnly(label string, self bool, p0, p1 float64) *dash.Territory {
	return dash.NewTerritory(label, self, []dash.Row{
		{Indicator: "czso.2406K", Year: 2000, Value: p0}, {Indicator: "czso.2406K", Year: 2025, Value: p1}})
}

func TestTrendCompare(t *testing.T) {
	for _, c := range []struct {
		name                string
		own, region, cr     float64 // change since 2000
		regionType          string
		changeRank, changeN int
		want, notWant       string
	}{
		{"much faster, ČR opposite, bottom decile", -0.16, -0.025, 0.063, "kraj", 340, 354,
			"Obyvatel tu ubývá výrazně rychleji než v kraji (−2,5\u00a0%); v celé ČR naopak přibylo 6,3\u00a0%. " +
				"Patří tak k 10\u00a0% obcí kraje, kde počet obyvatel klesal nejrychleji.", ""},
		{"similar, ČR says the same", -0.03, -0.025, -0.02, "SO ORP", 15, 30,
			"Podobný vývoj má i SO ORP (−2,5\u00a0%).", "ČR"},
		{"opposite, similar to ČR", 0.05, -0.02, 0.06, "kraj", 100, 300,
			"Obyvatel tu přibývá, zatímco v kraji ubylo 2\u00a0%, podobně jako v celé ČR (+6\u00a0%).", "Patří"},
		{"slower", -0.04, -0.12, -0.12, "okres", 10, 80,
			"Obyvatel tu ubývá pomaleji než v okrese (−12\u00a0%).", "ČR"},
		{"own stable", 0.002, -0.043, -0.04, "SO ORP", 15, 30,
			"Zatímco v SO ORP ubylo 4,3\u00a0% obyvatel, v obci se počet obyvatel téměř nezměnil", "tady"},
	} {
		taken := map[string]bool{}
		region := NewComparator("Region", c.regionType, popOnly("Region", false, 100000, 100000*(1+c.region)), taken)
		cr := NewComparator("Česko", "stát", popOnly("Česko", false, 1e7, 1e7*(1+c.cr)), taken)
		band := NewComparator("Obce", "velikost", popOnly("Obce", false, 1000, 1500), taken)
		in := Input{Obec: popOnly("Obec", true, 10000, 10000*(1+c.own)),
			Comparators: []*Comparator{region, band, cr},
			Ranks:       &Ranks{Region: region, ChangeRank: c.changeRank, ChangeN: c.changeN}}
		f := trendCompare(in)
		if f == nil || !strings.Contains(f.Text, c.want) {
			t.Errorf("%s: got %q\nwant %q", c.name, f.Text, c.want)
			continue
		}
		if c.notWant != "" && strings.Contains(f.Text, c.notWant) {
			t.Errorf("%s: %q should not mention %q", c.name, f.Text, c.notWant)
		}
		if strings.Contains(f.Text, "podobně velkých") {
			t.Errorf("%s: the size band is left out: %q", c.name, f.Text)
		}
	}
}

func TestPhraseNamesGroupsTheDataCannotTell(t *testing.T) {
	taken := map[string]bool{}
	orp := NewComparator("SO ORP X", "SO ORP", nil, taken)
	band := NewComparator("Obce", "velikost", nil, taken)
	cr := NewComparator("Česko", "stát", nil, taken)
	f := Forms{"vyšší", "nižší", "srovnatelné", false}
	got := Phrase([]Cmp{
		{With: orp, Verdict: Similar},
		{With: band, Verdict: Uncertain, Show: "3,8 ‰", Interest: 0.73},
		{With: cr, Verdict: Uncertain, Show: "5,3 ‰", Interest: 0.8},
	}, f)
	want := "srovnatelné se SO ORP; od podobně velkých obcí ani od ČR se statisticky neliší"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// nothing can be told: the groups are not listed one by one
	got = Phrase([]Cmp{{With: orp, Verdict: Uncertain}, {With: band, Verdict: Uncertain}, {With: cr, Verdict: Uncertain}}, f)
	if want := "od srovnávaných skupin obcí se statisticky neliší"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestBlocksSplitAtNewCharts(t *testing.T) {
	a := Article{Paragraphs: []Paragraph{{ID: "p", Facts: []Fact{
		{ID: "intro"}, {ID: "a", ChartRef: "x"}, {ID: "a2", ChartRef: "x"}, {ID: "none"},
		{ID: "b", ChartRef: "y"}, {ID: "c", ChartRef: "z"}, {ID: "back", ChartRef: "x"},
	}}}, Caveats: []Fact{{ID: "n1", About: "b"}, {ID: "n2", About: "missing"}}}
	a.finish(nil)
	var got []string
	for _, b := range a.Paragraphs[0].Blocks {
		var ids, charts, notes []string
		for _, f := range b.Facts {
			ids = append(ids, f.ID)
		}
		for _, f := range b.Charts {
			charts = append(charts, f.ChartRef)
		}
		for _, f := range b.Notes {
			notes = append(notes, f.ID)
		}
		got = append(got, strings.Join(ids, ",")+"|"+strings.Join(charts, ",")+"|"+strings.Join(notes, ","))
	}
	want := []string{"intro,a,a2,none|x|", "b|y|n1", "c,back|z|"}
	if strings.Join(got, " / ") != strings.Join(want, " / ") {
		t.Errorf("blocks %v, want %v", got, want)
	}
	if len(a.Loose) != 1 || a.Loose[0].ID != "n2" {
		t.Errorf("loose %v, want n2", a.Loose)
	}
}

func TestSpikeFromUsualLevel(t *testing.T) {
	steady := func(level, y22 float64) dash.Values {
		v := dash.Values{}
		for y := 2010; y <= 2025; y++ {
			v[y] = level + float64(y%3*10)
		}
		v[2022] = y22
		return v
	}
	if !spike(steady(-170, 240), 2022) {
		t.Error("a town that usually loses 170 a year and gains 240 has a spike")
	}
	if !spike(steady(5, 90), 2022) {
		t.Error("+90 against about +5 a year is a spike")
	}
	if spike(steady(-170, -150), 2022) {
		t.Error("an ordinary year is no spike")
	}
}

func TestPhraseMergesAndCollapses(t *testing.T) {
	taken := map[string]bool{}
	kraj := NewComparator("Kraj X", "kraj", nil, taken)
	band := NewComparator("Obce", "velikost", nil, taken)
	cr := NewComparator("Česko", "stát", nil, taken)
	f := Forms{"vyšší", "nižší", "srovnatelné", false}
	// a group the data cannot tell comes after the verdicts
	got := Phrase([]Cmp{
		{With: kraj, Verdict: Similar},
		{With: band, Verdict: Uncertain, Show: "3,6 ‰"},
		{With: cr, Verdict: Lower},
	}, f)
	if want := "srovnatelné s krajem a nižší než v ČR; od podobně velkých obcí se statisticky neliší"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// three groups, one verdict
	got = Phrase([]Cmp{{With: kraj, Verdict: Higher}, {With: band, Verdict: Higher}, {With: cr, Verdict: Higher}}, f)
	if want := "vyšší než ve všech srovnávaných skupinách obcí"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	got = Phrase([]Cmp{{With: kraj, Verdict: Similar}, {With: band, Verdict: Similar}, {With: cr, Verdict: Similar}}, f)
	if want := "srovnatelné se všemi srovnávanými skupinami obcí"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
