package narrative

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"obcevkostce/web/dash"
)

// The demography article: the template "Narativy / Demografie" in spec.md,
// paragraph by paragraph. Each func below fills one or more of its sentences.

// Input of the demography article.
type Input struct {
	Subject     Subject
	Obec        *dash.Territory
	Comparators []*Comparator // groups of the selection, in order; at least one
	// TrendBase: ČR for the long-term trend when the selection has no region and no ČR (only a
	// size band, whose trend is biased); not named elsewhere in the text. nil = not needed.
	TrendBase *Comparator
	Ranks     *Ranks // population ranks; nil if unknown
	Model     dash.ModelInfo
	Raw       bool // the obec's actual rates (averages over the window), not the model's estimates
	Sources   []dash.Source
}

// Ranks of the obec by population.
type Ranks struct {
	Region              *Comparator // the region ranked in (ORP, okres or kraj of the selection); nil = none
	RegionRank, RegN    int
	CRRank, CRN         int
	ChangeRank, ChangeN int // by relative change since the first year, in the region (1 = largest growth)
}

const (
	avgAge     = "czso.5436"
	arrivals   = "czso.5403"
	departures = "czso.5404"
	kidsAge    = "0 - 14 let"
	workAge    = "15 - 64 let"
	oldAge     = "65 a více let"
)

// Glossary: "Jak to měříme", a short explainer in sections, worked through with the obec's own
// births. Paragraphs of a section are separated by a blank line. Words kept apart on purpose:
// "prostý průměr" (what was counted), "očekávaná míra" (the model's starting point for the obec),
// "srovnávané skupiny" (what the text compares with).
func Glossary(in Input) []Gloss {
	m, w := in.Model, window(in.Model)
	var out []Gloss
	add := func(id, term string, paras ...string) {
		var ps []string
		for _, p := range paras {
			if p != "" {
				ps = append(ps, p)
			}
		}
		out = append(out, Gloss{ID: id, Term: term, Text: strings.Join(ps, "\n\n")})
	}
	est := in.Obec.BirthsM()
	y := 0
	for k := range est {
		y = max(y, k)
	}
	e := est[y]
	model := len(est) > 0 && e.Exposure > 0
	per := func(r float64) string { return strings.Replace(fmt.Sprintf("%.1f", 1000*r), ".", ",", 1) + "\u00a0‰" }

	add("okno", fmt.Sprintf("Proč %d roky", w),
		"Porodnost jsou živě narození na 1 000 obyvatel za rok, úmrtnost zemřelí na 1 000 obyvatel, saldo migrace "+
			"přistěhovalí minus vystěhovalí na 1 000 obyvatel. Počet obyvatel a věkové složení jsou stav k 31. 12.",
		fmt.Sprintf("Narození, úmrtí a stěhování text sčítá za poslední %d roky. Za jediný rok se jich v menší obci ", w)+
			"stane jen pár: jedno dítě navíc by porodnost obce s 500 obyvateli posunulo o 2 ‰. Delší období by zase "+
			"zakrylo, co se děje teď. Srovnávané skupiny obcí text počítá za stejné roky.")

	if model {
		raw := e.Events / e.Exposure
		ex := fmt.Sprintf("Příklad této obce: za %d–%d %s, při průměrně %s obyvatelích. Prostý průměr dává porodnost %s; "+
			"u obce této velikosti v tomto SO ORP by se čekalo %s. ",
			y-w+1, y, birthRate.count(e.Events), Int(math.Round(e.Exposure/float64(w))), per(raw), per(e.Prior))
		switch wt := e.Weight(); {
		case wt < 0.5:
			ex += fmt.Sprintf("%s je na spolehlivý závěr málo, proto se odhad drží blíž očekávané hodnotě: "+
				"vlastní čísla obce tvoří %s odhadu. ", strings.ToUpper(Count(e.Events, "dítě", "děti", "dětí")[:1])+
				Count(e.Events, "dítě", "děti", "dětí")[1:], Pct(wt))
		default:
			ex += fmt.Sprintf("Vlastní čísla obce tvoří %s odhadu, očekávaná hodnota zbytek. ", Pct(wt))
		}
		ex += fmt.Sprintf("Odhad je %s; skutečná porodnost obce leží podle modelu s pravděpodobností %s mezi %s a %s.",
			per(e.Rate), Pct(m.Level), per(e.Lo), per(e.Hi))
		if raw >= e.Lo && raw <= e.Hi {
			ex += " Prostý průměr obce v tomto rozmezí leží také."
		}
		add("odhad", "Odhadovaná porodnost, úmrtnost a migrace",
			"U obcí text neuvádí holý průměr, ale statistický odhad: vlastní čísla obce doplní o to, co je běžné "+
				"v obcích stejné velikosti, upravené podle toho, jak se od nich liší celé SO ORP (samotná obec se do "+
				"toho nepočítá). Čím je obec menší, tím víc odhad stojí na této očekávané hodnotě. U porodnosti tvoří "+
				"vlastní čísla obce s 600 obyvateli zhruba 15 % odhadu, města s 20 000 obyvateli kolem 80 % a přes "+
				"95 % až u měst nad 80 000 obyvatel.",
			ex,
			"Na datech od roku 2002 jsme ověřili, že odhad z jednoho tříletí odpovídá příštímu tříletí lépe než prostý "+
				"průměr: chyba je zhruba o pětinu menší, u obcí pod 500 obyvatel asi o třetinu.",
			"Saldo migrace je rozdíl odhadů přistěhovalých a vystěhovalých. Srovnávané skupiny obcí (SO ORP, kraj, ČR…) mají "+
				"dost obyvatel na to, aby jejich čísla byla spolehlivá: u nich text uvádí prostý průměr.")
	}

	rates := "Porodnost, úmrtnost, migrace: rozdíl musí být větší, než jaký by mohla způsobit náhoda. "
	if model {
		rates = "Porodnost, úmrtnost, migrace: text píše „vyšší“ nebo „nižší“, když je podle modelu skutečná míra obce " +
			"s pravděpodobností přes 90 % vyšší (nižší) než míra skupiny obcí za stejné roky, a „výrazně“ přes 97,5 %. " +
			"To platí i pro malý rozdíl. "
	}
	add("rozdily", "Kdy text píše „vyšší“ a kdy „srovnatelná“",
		rates+"„Srovnatelná“ text píše, jen když už samotná čísla obce (bez doplnění o očekávanou hodnotu) "+
			"ukazují, že se obec od skupiny s pravděpodobností přes 90 % liší o méně než 1 ‰ (u migrace 2 ‰). "+
			"Jinak text napíše, že se obec od skupiny „statisticky neliší“: data obce nestačí ani na prokázání "+
			"rozdílu, ani na prokázání shody. U malých obcí je to běžné; blízkost odhadu ke skupinám tam "+
			"neznamená podobnost, jen to, že se odhad drží očekávané hodnoty.",
		"Věk a index závislosti: jde o přesný stav všech obyvatel, ne o vzorek. Text rozdíl uvádí od 1 procentního "+
			"bodu podílu (1 roku průměrného věku, 2 bodů indexu závislosti, 5 bodů indexu stáří), „výrazně“ od 5 bodů "+
			"(3 let, 8 bodů, 15 bodů). V malé obci ale bod znamená jen pár lidí, takže i skutečný rozdíl může být dílem "+
			"pár rodin.")

	if model {
		view := "Přepínač nahoře ukazuje u obce buď odhady (modelové hodnoty), nebo prosté průměry (surové hodnoty). "
		if in.Raw {
			view = "Teď jsou zobrazené surové hodnoty: text a grafy uvádějí prosté průměry obce. "
		}
		add("pohled", "Modelové a surové hodnoty", view+"Slovní hodnocení se tím nemění: vychází vždy z modelu, "+
			"aby nezáviselo na náhodných výkyvech.")
	}
	add("srovnani", "Srovnávané skupiny obcí", "Text porovnává obec se skupinami z výběru nahoře; změníte je tlačítkem "+
		"„změnit srovnání“. „Podobně velké obce“ jsou všechny obce ČR ve stejné velikostní skupině. Obec sama je "+
		"součástí svého SO ORP, kraje i ČR; u větší obce, která tvoří velkou část svého SO ORP, to rozdíly zmenšuje. "+
		"Jednotlivé obce z výběru jsou jen v grafech.")

	cite := "Pro oficiální čísla (žádosti o dotace, zprávy) uvádějte skutečné počty a prosté průměry: přepněte na " +
		"surové hodnoty nebo stáhněte data u grafu. Odhady slouží ke srovnání s jinými územími. "
	if !model {
		cite = ""
	}
	add("citace", "Co citovat", cite+"Odhady malých obcí se navíc kvůli doplnění o očekávanou hodnotu "+
		"k sobě přibližují, a proto se nehodí k sestavování žebříčků. Zdroj dat: Český statistický úřad; "+
		"výpočet Obce v kostce (obcevkostce.ceske-priority.cz).")

	if model {
		add("model", "Jak model počítá (pro zájemce)",
			"Jde o empirický bayesovský model gama–Poisson. Počet událostí obce za tři roky kolísá náhodně (Poissonovo "+
				"rozdělení) kolem její skutečné míry krát počet osoboroků (osoborok = jeden obyvatel po jeden rok). "+
				"Skutečné míry obcí se kolem očekávané míry rozptylují podle gama rozdělení. Jak moc se obce skutečně "+
				"liší a o kolik víc počty kolísají, protože se třeba rodiny stěhují spolu, model zjišťuje zvlášť pro "+
				"každý ukazatel ze všech obcí ČR.",
			fmt.Sprintf("Odhad je pak (události obce + k × očekávaná míra) / (osoboroky obce + k): jako by obec měla navíc "+
				"k osoboroků s očekávanou mírou. U porodnosti této obce je k zhruba %s. Čím méně se obce skutečně liší a "+
				"čím víc počty náhodně kolísají, tím je k větší. Model dává celé rozdělení pravděpodobnosti skutečné "+
				"míry obce: text uvádí jeho střed, z něj počítá rozmezí i pravděpodobnost rozdílu oproti skupinám obcí.",
				Int(math.Round(e.K/100)*100)),
			"Očekávaná míra nezohledňuje věkové složení obce: u úmrtnosti proto odhad obce se staršími obyvateli "+
				"částečně stahuje k průměru. Ověřovali jsme přesnost odhadů, ne rozmezí. Model se přepočítává "+
				"při každé aktualizaci dat.")
	}
	return out
}

func window(m dash.ModelInfo) int {
	if m.Window > 0 {
		return m.Window
	}
	return 3
}

// Demografie composes the article.
func Demografie(in Input) Article {
	a := Article{Comparators: in.Comparators}
	add := func(id, title string, fs ...*Fact) {
		p := Paragraph{ID: id, Title: title}
		for _, f := range fs {
			if f != nil {
				p.Facts = append(p.Facts, *f)
			}
		}
		if len(p.Facts) > 0 {
			a.Paragraphs = append(a.Paragraphs, p)
		}
	}
	add("obyvatele", "Počet obyvatel", size(in), trend(in), trendCompare(in), recent(in))
	add("pricina", "Příčiny změn", driver(in), naturalRecent(in),
		rateFact(in, birthRate), rateFact(in, deathRate), migrationFact(in))
	add("vek", "Věk", averageAge(in), ageing(in), ageCounts(in), ageCompare(in))
	add("zavislost", "Index závislosti", dependency(in), dependencyTrend(in), dependencyCompare(in), agingIndex(in))
	a.Caveats = caveats(in)
	a.finish(Glossary(in))
	return a
}

// ---------------------------------------------------------------- helpers

func years(v dash.Values) []int {
	ys := make([]int, 0, len(v))
	for y := range v {
		ys = append(ys, y)
	}
	slices.Sort(ys)
	return ys
}

func lastYear(v dash.Values) (int, bool) {
	ys := years(v)
	if len(ys) == 0 {
		return 0, false
	}
	return ys[len(ys)-1], true
}

func lastValue(v dash.Values) (int, float64, bool) {
	y, ok := lastYear(v)
	if !ok {
		return 0, 0, false
	}
	return y, v[y], true
}

// SignedPct: +6,2 % / −1,5 %.
func SignedPct(share float64) string {
	if share >= 0 {
		return "+" + Pct(share)
	}
	return "−" + Pct(-share)
}

// years1: "40,5 roku", "41 let", "2 roky".
func years1(v float64) string {
	d := Dec(v, 1)
	if strings.Contains(d, ",") {
		return d + "\u00a0roku"
	}
	return d + "\u00a0" + Plural(v, "rok", "roky", "let")
}

// nth: "největší", "2. největší".
func nth(rank int) string {
	if rank == 1 {
		return "největší"
	}
	return Int(float64(rank)) + ". největší"
}

// points: "8 bodů", "2 body", "21,2 bodu".
func points(v float64) string {
	d := Dec(v, 1)
	if strings.Contains(d, ",") {
		return d + "\u00a0bodu"
	}
	return d + "\u00a0" + Plural(v, "bod", "body", "bodů")
}

// round1: one decimal below 10, whole numbers above.
func round1(v float64) string {
	if v >= 10 {
		return Int(v)
	}
	return Dec(v, 1)
}

// SignedDec: +3,1 / −2,4.
func SignedDec(v float64) string {
	if v >= 0 {
		return "+" + Dec(v, 1)
	}
	return Dec(v, 1)
}

func moreLess(d float64, more, less string) string {
	if d >= 0 {
		return more
	}
	return less
}

func verdict(higher bool) Verdict {
	if higher {
		return Higher
	}
	return Lower
}

// sumWindow: Σ v over the w years ending in y; false if a year is missing.
func sumWindow(v dash.Values, y, w int) (float64, bool) {
	var s float64
	for k := y - w + 1; k <= y; k++ {
		x, ok := v[k]
		if !ok {
			return 0, false
		}
		s += x
	}
	return s, true
}

// stockCmp compares a value of the obec with each comparator: a difference counts from
// `min` and is strong from `strong`. The values count every inhabitant, not a sample, so a
// difference is not put down to chance.
func stockCmp(in Input, own, min, strong float64, value func(t *dash.Territory) (float64, bool), unit func(float64) string) []Cmp {
	var out []Cmp
	for _, c := range in.Comparators {
		v, ok := value(c.T)
		if !ok {
			continue
		}
		d := own - v
		cmp := Cmp{With: c, Value: v, Interest: math.Abs(d) / min,
			Test: fmt.Sprintf("%s vs %s, hranice %s", unit(own), unit(v), unit(min))}
		cmp.Show = unit(v)
		switch {
		case math.Abs(d) < min:
			cmp.Verdict = Similar
		default:
			cmp.Verdict, cmp.Strong = verdict(d > 0), math.Abs(d) >= strong
		}
		out = append(out, cmp)
	}
	return out
}

// ---------------------------------------------------------------- 1. population

func size(in Input) *Fact {
	pop := in.Obec.Pop()
	y, n, ok := lastValue(pop)
	if !ok {
		return nil
	}
	text := fmt.Sprintf("%s žije %s", in.Subject.In, Count(n, "obyvatel", "obyvatelé", "obyvatel"))
	values := fmt.Sprintf("%s k 31. 12. %d", Int(n), y)
	if r := in.Ranks; r != nil && r.CRN > 0 {
		national := n >= 5000 // a small obec's rank among 6 000 says little
		switch {
		case r.Region != nil && r.RegN > 1 && national:
			text += fmt.Sprintf(" – jde o %s obec %s (z %s) a %s v ČR (z %s)",
				nth(r.RegionRank), r.Region.Loc, Int(float64(r.RegN)), nth(r.CRRank), Int(float64(r.CRN)))
		case r.Region != nil && r.RegN > 1:
			text += fmt.Sprintf(" – jde o %s obec %s (z %s)", nth(r.RegionRank), r.Region.Loc, Int(float64(r.RegN)))
		case national:
			text += fmt.Sprintf(" – jde o %s obec v ČR (z %s)", nth(r.CRRank), Int(float64(r.CRN)))
		}
		values += fmt.Sprintf("; pořadí v regionu %d/%d, v ČR %d/%d", r.RegionRank, r.RegN, r.CRRank, r.CRN)
	}
	// no chart: the population chart goes under the next sentence, the change it shows
	return &Fact{ID: "velikost", Text: text + ".", Values: values}
}

// longChange: the population in the first and the last year of the data.
func longChange(t *dash.Territory) (y0, y1 int, p0, p1 float64, ok bool) {
	pop := t.Pop()
	ys := years(pop)
	if len(ys) < 2 || pop[ys[0]] == 0 {
		return 0, 0, 0, 0, false
	}
	return ys[0], ys[len(ys)-1], pop[ys[0]], pop[ys[len(ys)-1]], true
}

// direction: 1 growing, -1 shrinking, 0 stable (within ±2 % over the period).
func direction(share float64) int {
	switch {
	case share > 0.02:
		return 1
	case share < -0.02:
		return -1
	}
	return 0
}

// plVerb: "přibyl / přibyli / přibylo / ubyl …" agreeing with the count n.
func plVerb(n float64) string {
	if n >= 0 {
		return Plural(n, "přibyl", "přibyli", "přibylo")
	}
	return Plural(n, "ubyl", "ubyli", "ubylo")
}

func trend(in Input) *Fact {
	y0, _, p0, p1, ok := longChange(in.Obec)
	if !ok {
		return nil
	}
	d := p1 - p0
	share := d / p0
	verb := map[int]string{1: "dlouhodobě roste", -1: "dlouhodobě klesá", 0: "zůstává dlouhodobě stabilní"}[direction(share)]
	text := fmt.Sprintf("Počet obyvatel %s: od roku %d %s %s (%s).", verb, y0, plVerb(d),
		Count(math.Abs(d), "obyvatel", "obyvatelé", "obyvatel"), SignedPct(share))
	head := fmt.Sprintf("Od roku %d %s %s", y0, plVerb(d), Count(math.Abs(d), "obyvatel", "obyvatelé", "obyvatel"))
	if direction(share) == 0 {
		head = fmt.Sprintf("Počet obyvatel se od roku %d téměř nezměnil", y0)
	}
	return &Fact{ID: "trend", Text: text, Headline: head, Values: fmt.Sprintf("%s → %s", Int(p0), Int(p1)), ChartRef: "obyvatele"}
}

// trendClass: how the obec's long-term change relates to a comparator's.
type trendClass int

const (
	tSimilar    trendClass = iota
	tFaster                // the same direction, more of it
	tSlower                // the same direction, less of it
	tOpposite              // one grows, the other shrinks
	tCompStable            // the comparator hardly changed, the obec did
	tOwnStable             // the obec hardly changed, the comparator did
)

// classifyTrend compares relative changes over the same years (0.05 = +5 %).
// Similar: a gap below max(3 p.b., 30 % of the comparator's change); much: a gap of 10 p.b. or more.
func classifyTrend(own, comp float64) (c trendClass, much bool) {
	gap := math.Abs(own - comp)
	if gap < math.Max(0.03, 0.3*math.Abs(comp)) {
		return tSimilar, false
	}
	much = gap >= 0.10
	switch {
	case math.Abs(own) < 0.01:
		return tOwnStable, much
	case math.Abs(comp) < 0.01:
		return tCompStable, much
	case (own > 0) != (comp > 0):
		return tOpposite, much
	case math.Abs(own) > math.Abs(comp):
		return tFaster, much
	}
	return tSlower, much
}

// changed: "přibylo 6,3 %" / "ubylo 2,5 %".
func changed(share float64) string {
	return moreLess(share, "přibylo ", "ubylo ") + Pct(math.Abs(share))
}

// trendCompare: how the long-term change of the obec compares with its region (the first region,
// custom set or ČR of the selection), with ČR when it tells a different story, and the obec's rank
// in the region when it is among the 10 % fastest growing or shrinking. The size band is left out:
// its trend since 2000 is biased by bands being defined by today's population.
func trendCompare(in Input) *Fact {
	y0, y1, p0, p1, ok := longChange(in.Obec)
	if !ok {
		return nil
	}
	own := (p1 - p0) / p0
	change := func(c *Comparator) (float64, bool) {
		pop := c.T.Pop()
		b0, b1 := pop[y0], pop[y1]
		return (b1 - b0) / b0, b0 > 0 && b1 > 0
	}
	var anchor, cr *Comparator
	for _, typ := range []string{"SO ORP", "okres", "kraj", "skupina", "stát"} {
		for _, c := range in.Comparators {
			if c.Type == typ && anchor == nil {
				anchor = c
			}
		}
	}
	for _, c := range in.Comparators {
		if c.Type == "stát" {
			cr = c
		}
	}
	if anchor == nil {
		anchor = in.TrendBase
	}
	if anchor == nil {
		return nil
	}
	a, ok := change(anchor)
	if !ok {
		return nil
	}
	cls, much := classifyTrend(own, a)
	verb := moreLess(own, "přibývá", "ubývá")
	strong := map[bool]string{true: "výrazně ", false: ""}[much]
	var text string
	head := map[trendClass]string{
		tSimilar:    "Vývoj je podobný jako " + anchor.Loc,
		tFaster:     fmt.Sprintf("Obyvatel %s rychleji než %s", verb, anchor.Loc),
		tSlower:     fmt.Sprintf("Obyvatel %s pomaleji než %s", verb, anchor.Loc),
		tOpposite:   fmt.Sprintf("Obyvatel %s, %s %s", verb, anchor.Loc, moreLess(a, "přibývá", "ubývá")),
		tCompStable: fmt.Sprintf("Obyvatel %s, %s je jich zhruba stejně", verb, anchor.Loc),
		tOwnStable:  fmt.Sprintf("Obyvatel je zhruba stejně, %s %s", anchor.Loc, moreLess(a, "přibývá", "ubývá")),
	}[cls]
	switch cls {
	case tSimilar:
		text = fmt.Sprintf("Podobný vývoj má i %s (%s)", anchor.Nom, SignedPct(a))
	case tFaster, tSlower:
		text = fmt.Sprintf("Obyvatel tu %s %s%s než %s (%s)", verb, strong,
			map[trendClass]string{tFaster: "rychleji", tSlower: "pomaleji"}[cls], anchor.Loc, SignedPct(a))
	case tOpposite:
		text = fmt.Sprintf("Obyvatel tu %s, zatímco %s %s", verb, anchor.Loc, changed(a))
	case tCompStable:
		text = fmt.Sprintf("Obyvatel tu %s, zatímco %s se jejich počet téměř nezměnil (%s)", verb, anchor.Loc, SignedPct(a))
	case tOwnStable:
		text = fmt.Sprintf("Zatímco %s %s obyvatel, v obci se počet obyvatel téměř nezměnil", anchor.Loc, changed(a))
	}
	verdict := func(cls trendClass, comp float64) Verdict {
		if cls == tSimilar {
			return Similar
		}
		return verdict(own > comp)
	}
	cmps := []Cmp{{With: anchor, Value: a, Verdict: verdict(cls, a), Strong: much,
		Test: fmt.Sprintf("%s vs %s, rozdíl %s p. b.", SignedPct(own), SignedPct(a), Dec(100*math.Abs(own-a), 1))}}

	// ČR, when it tells a different story than the anchor
	if cr != nil && cr != anchor {
		if c, ok := change(cr); ok {
			crCls, crMuch := classifyTrend(own, c)
			cmps = append(cmps, Cmp{With: cr, Value: c, Verdict: verdict(crCls, c), Strong: crMuch,
				Test: fmt.Sprintf("%s vs %s, rozdíl %s p. b.", SignedPct(own), SignedPct(c), Dec(100*math.Abs(own-c), 1))})
			if crCls != cls {
				switch {
				case crCls == tSimilar:
					text += fmt.Sprintf(", podobně jako v celé ČR (%s)", SignedPct(c))
				case math.Abs(c) < 0.01:
					text += fmt.Sprintf("; v celé ČR se počet obyvatel téměř nezměnil (%s)", SignedPct(c))
				case math.Abs(own) < 0.01 || (own > 0) != (c > 0):
					text += "; v celé ČR naopak " + changed(c)
				case math.Abs(c) < math.Abs(own):
					text += "; v celé ČR " + moreLess(c, "přibylo jen ", "ubylo jen ") + Pct(math.Abs(c))
				default:
					text += "; v celé ČR " + moreLess(c, "přibylo dokonce ", "ubylo dokonce ") + Pct(math.Abs(c))
				}
			}
		}
	}
	text += "."

	values := fmt.Sprintf("%d–%d", y0, y1)
	if r := in.Ranks; r != nil && r.Region != nil && r.ChangeN >= 20 {
		q := float64(r.ChangeRank-1) / float64(r.ChangeN-1) // 0 = the largest growth
		switch {
		case q <= 0.1 && own > 0.01:
			text += fmt.Sprintf(" Patří tak k 10\u00a0%% obcí %s, kde počet obyvatel rostl nejrychleji.", r.Region.Gen)
		case q >= 0.9 && own < -0.01:
			text += fmt.Sprintf(" Patří tak k 10\u00a0%% obcí %s, kde počet obyvatel klesal nejrychleji.", r.Region.Gen)
		}
		values += fmt.Sprintf("; pořadí změny %d/%d", r.ChangeRank, r.ChangeN)
	}
	return &Fact{ID: "trend-srovnani", Text: text, Cmps: cmps, Values: values, Headline: head,
		ChartRef: "obyvatele-srovnani"}
}

func recent(in Input) *Fact {
	y0, y1, p0, p1, ok := longChange(in.Obec)
	if !ok {
		return nil
	}
	from := y1 - 5
	pf, ok := in.Obec.Pop()[from]
	if !ok || pf == 0 || from <= y0 {
		return nil
	}
	longRate := (p1 - p0) / p0 / float64(y1-y0) // per year
	d := p1 - pf
	recRate := d / pf / 5
	var how string
	switch {
	case math.Abs(recRate) < 0.001 && math.Abs(longRate) < 0.001:
		how = "V posledních letech zůstává počet obyvatel stabilní"
	case math.Abs(recRate) < 0.001:
		how = "V posledních letech se růst zastavil"
		if longRate < 0 {
			how = "V posledních letech se pokles zastavil"
		}
	case math.Signbit(recRate) != math.Signbit(longRate):
		how = "V posledních letech se trend obrátil"
	case math.Abs(recRate) > 1.5*math.Abs(longRate):
		how = "V posledních letech se trend zrychlil"
	case math.Abs(recRate) < 0.5*math.Abs(longRate):
		how = "V posledních letech se trend zpomalil"
	default:
		how = "V posledních letech trend pokračuje"
	}
	text := fmt.Sprintf("%s: od roku %d %s %s (%s).", how, from, plVerb(d),
		Count(math.Abs(d), "obyvatel", "obyvatelé", "obyvatel"), SignedPct(d/pf))
	if math.Abs(d/pf) < 0.01 { // a few people either way: no trend to name
		text = fmt.Sprintf("Od roku %d se počet obyvatel téměř nezměnil (%s).", from, SignedDec(math.Round(d)))
	}
	return &Fact{ID: "posledni-roky", Text: text, ChartRef: "obyvatele",
		Values: fmt.Sprintf("tempo za rok: celé období %s, posledních 5 let %s", SignedPct(longRate), SignedPct(recRate))}
}

// ---------------------------------------------------------------- 2. drivers

func driver(in Input) *Fact {
	nat, mig := in.Obec.Natural(), in.Obec.Migration()
	var sn, sm float64
	var y0, y1 int
	for _, y := range years(nat) {
		if m, ok := mig[y]; ok {
			sn, sm = sn+nat[y], sm+m
			if y0 == 0 {
				y0 = y
			}
			y1 = y
		}
	}
	if y0 == 0 || math.Abs(sn)+math.Abs(sm) == 0 {
		return nil
	}
	share := math.Abs(sn) / (math.Abs(sn) + math.Abs(sm))
	var what, head string
	switch {
	case share > 2.0/3:
		what = "hlavně " + moreLess(sn, "přirozenému přírůstku", "přirozenému úbytku")
		head = "Změnu tvoří hlavně " + moreLess(sn, "přirozený přírůstek", "přirozený úbytek")
	case share < 1.0/3:
		what = "hlavně migraci"
		head = "Změnu tvoří hlavně stěhování"
	default:
		what = "kombinaci migrace a " + moreLess(sn, "přirozeného přírůstku", "přirozeného úbytku")
		head = "Změnu tvoří stěhování i " + moreLess(sn, "přirozený přírůstek", "přirozený úbytek")
	}
	text := fmt.Sprintf("Změnu počtu obyvatel lze rozdělit na přirozený přírůstek (rozdíl mezi živě narozenými "+
		"a zemřelými) a čistou migraci (rozdíl mezi přistěhovalými a vystěhovalými). %s lze změnu od roku %d připsat %s.",
		in.Subject.In, y0, what)
	return &Fact{ID: "pricina", Text: text, ChartRef: "prirustek", ChartTab: "abs", Headline: head,
		Values: fmt.Sprintf("%d–%d: přirozený přírůstek %s, migrace %s", y0, y1, Int(sn), Int(sm))}
}

func naturalRecent(in Input) *Fact {
	w := window(in.Model)
	b, d := in.Obec.Births(), in.Obec.Deaths()
	y, ok := lastYear(b)
	if !ok {
		return nil
	}
	sb, ok1 := sumWindow(b, y, w)
	sd, ok2 := sumWindow(d, y, w)
	if !ok1 || !ok2 {
		return nil
	}
	diff := (sb - sd) / float64(w)
	var text string
	if math.Abs(diff) < 0.5 {
		text = fmt.Sprintf("V posledních letech (%d–%d) se v průměru narodí zhruba tolik lidí, kolik jich zemře.", y-w+1, y)
	} else {
		text = fmt.Sprintf("V posledních letech (%d–%d) převažují %s, v průměru o %s ročně.",
			y-w+1, y, moreLess(diff, "narození nad zemřelými", "zemřelí nad narozenými"), round1(math.Abs(diff)))
	}
	return &Fact{ID: "narozeni-zemreli", Text: text, ChartRef: "prirustek", ChartTab: "abs",
		Values: fmt.Sprintf("narozeno %s, zemřelo %s za %d roky", Int(sb), Int(sd), w)}
}

// rateMeasure: a rate compared through the model.
type rateMeasure struct {
	id, noun, def string
	count         func(n float64) string // the events after "za 2023–2025": "se narodilo 20 dětí"
	margin        float64                // ‰: a smaller gap is "srovnatelná", a bigger one uncertain unless proven
	forms         Forms
	est           func(t *dash.Territory) dash.Ests
	raw           func(t *dash.Territory) dash.Values
}

var (
	birthRate = rateMeasure{"porodnost", "Porodnost", "živě narození na 1 000 obyvatel",
		func(n float64) string {
			if n == 0 {
				return "se nenarodilo žádné dítě"
			}
			return Plural(n, "se narodilo ", "se narodily ", "se narodilo ") + Count(n, "dítě", "děti", "dětí")
		}, 1,
		Forms{"vyšší", "nižší", "srovnatelná", false}, (*dash.Territory).BirthsM, (*dash.Territory).Births}
	deathRate = rateMeasure{"umrtnost", "Úmrtnost", "zemřelí na 1 000 obyvatel",
		func(n float64) string {
			if n == 0 {
				return "nikdo nezemřel"
			}
			return Plural(n, "zemřel ", "zemřeli ", "zemřelo ") + Count(n, "člověk", "lidé", "lidí")
		}, 1,
		Forms{"vyšší", "nižší", "srovnatelná", false}, (*dash.Territory).DeathsM, (*dash.Territory).Deaths}
	migRate = rateMeasure{"migrace", "Saldo migrace", "přistěhovalí minus vystěhovalí na 1 000 obyvatel",
		nil, 2,
		Forms{"vyšší", "nižší", "srovnatelné", false}, (*dash.Territory).MigrationM, (*dash.Territory).Migration}
)

// modelled: the text and charts give the model's estimate of the obec's rate.
func modelled(in Input, m rateMeasure) bool { return !in.Raw && len(m.est(in.Obec)) > 0 }

// obecRate: the obec's modelled rate in the window ending in its last year, or
// without a model the observed one with a Poisson variance.
func obecRate(in Input, m rateMeasure) (dash.Est, int, bool) {
	w := window(in.Model)
	if est := m.est(in.Obec); len(est) > 0 && !in.Raw {
		y := 0
		for k := range est {
			y = max(y, k)
		}
		return est[y], y, true
	}
	raw := m.raw(in.Obec)
	y, ok := lastYear(raw)
	if !ok {
		return dash.Est{}, 0, false
	}
	ev, ok1 := sumWindow(raw, y, w)
	ex, ok2 := sumWindow(in.Obec.Mid(), y, w)
	if !ok1 || !ok2 || ex == 0 {
		return dash.Est{}, 0, false
	}
	n := math.Abs(ev)
	if m.id == "migrace" { // a difference: the variance is that of arrivals + departures
		a, _ := sumWindow(in.Obec.Get(arrivals, nil), y, w)
		d, _ := sumWindow(in.Obec.Get(departures, nil), y, w)
		n = a + d
	}
	sd := math.Sqrt(math.Max(n, 1)) / ex
	r := ev / ex
	return dash.Est{Rate: r, Var: sd * sd, Lo: r - 1.645*sd, Hi: r + 1.645*sd, Events: ev, Exposure: ex, OwnVar: sd * sd}, y, true
}

func rateCmps(in Input, m rateMeasure, e dash.Est, y int) []Cmp {
	w := window(in.Model)
	var out []Cmp
	for _, c := range in.Comparators {
		r, ok := dash.Rate(m.raw(c.T), c.T.Mid(), 1, w)[y]
		if !ok {
			continue
		}
		p := e.ProbAbove(r)
		conf := math.Max(p, 1-p)
		cmp := Cmp{With: c, Value: r, Interest: conf, Show: Dec(1000*r, 1) + "\u00a0‰",
			Test: fmt.Sprintf("%s vs %s ‰, P(vyšší) = %s", Dec(1000*e.Rate, 1), Dec(1000*r, 1), Pct(p))}
		// three outcomes: proven different; proven close by the obec's own data (an equivalence
		// test: the model's pull towards comparable obce must not make a village look "the same");
		// otherwise the data cannot tell
		eq := e.ProbWithin(r, m.margin/1000)
		cmp.Test += fmt.Sprintf(", P(±%s ‰) = %s", Dec(m.margin, 0), Pct(eq))
		switch {
		case conf > 0.9:
			cmp.Verdict, cmp.Strong = verdict(p > 0.5), conf > 0.975
		case eq > 0.9:
			cmp.Verdict = Similar
		default:
			cmp.Verdict = Uncertain
		}
		out = append(out, cmp)
	}
	return out
}

// verdictCmps: the comparisons of a rate, always judged by the model's estimate when there is
// one, so that showing the actual values changes the numbers but not the conclusions.
func verdictCmps(in Input, m rateMeasure, e dash.Est, y int) []Cmp {
	if in.Raw {
		mi := in
		mi.Raw = false
		if em, ym, ok := obecRate(mi, m); ok && ym == y {
			e = em
		}
	}
	return rateCmps(in, m, e, y)
}

func rateFact(in Input, m rateMeasure) *Fact {
	e, y, ok := obecRate(in, m)
	if !ok {
		return nil
	}
	cmps := verdictCmps(in, m, e, y)
	noun := m.noun
	if modelled(in, m) {
		noun = "Odhadovaná " + strings.ToLower(noun)
	}
	// the definition is in the chart's subtitle and in "Jak to měříme"
	text := fmt.Sprintf("%s je %s ‰", noun, Dec(1000*e.Rate, 1))
	w := window(in.Model)
	if n, ok := sumWindow(m.raw(in.Obec), y, w); ok { // the events themselves: plainly a fact
		text += fmt.Sprintf(" (za %d–%d %s)", y-w+1, y, m.count(n))
	}
	if len(cmps) > 0 {
		text += " – " + Phrase(cmps, m.forms) + tooFew(cmps, m, e)
	}
	return &Fact{ID: m.id, Text: text + ".", Cmps: cmps, Chart: rateChart(in, m, e, y, cmps), Headline: rateHeadline(m.noun, cmps, m.forms),
		Values: fmt.Sprintf("%s ‰ [%s; %s], %d–%d", Dec(1000*e.Rate, 2), Dec(1000*e.Lo, 2), Dec(1000*e.Hi, 2),
			y-window(in.Model)+1, y)}
}

func migrationFact(in Input) *Fact {
	w := window(in.Model)
	e, y, ok := obecRate(in, migRate)
	if !ok {
		return nil
	}
	a, ok1 := sumWindow(in.Obec.Get(arrivals, nil), y, w)
	d, ok2 := sumWindow(in.Obec.Get(departures, nil), y, w)
	saldo := "saldo migrace"
	if modelled(in, migRate) {
		saldo = "odhadované saldo migrace"
	}
	text := "V posledních letech"
	if ok1 && ok2 {
		text += fmt.Sprintf(" se do obce ročně přistěhuje v průměru %s lidí a odstěhuje %s; %s je",
			Int(a/float64(w)), Int(d/float64(w)), saldo)
	} else {
		text += " je " + saldo
	}
	cmps := verdictCmps(in, migRate, e, y)
	text += fmt.Sprintf(" %s ‰", Dec(1000*e.Rate, 1))
	if len(cmps) > 0 {
		text += " – " + Phrase(cmps, migRate.forms) + tooFew(cmps, migRate, e)
	}
	return &Fact{ID: "migrace", Text: text + ".", Cmps: cmps, Chart: rateChart(in, migRate, e, y, cmps), Headline: rateHeadline(migRate.noun, cmps, migRate.forms),
		Values: fmt.Sprintf("přistěhovalí %s, vystěhovalí %s za %d roky; %s ‰", Int(a), Int(d), w, Dec(1000*e.Rate, 2))}
}

// tooFew: why no group could be told apart, when none could and the obec's own events are too
// few to show closeness even if it were exactly like a group (half its 90 % interval wider than
// the margin).
func tooFew(cmps []Cmp, m rateMeasure, e dash.Est) string {
	if 1000*1.645*math.Sqrt(e.OwnVar) < m.margin {
		return ""
	}
	for _, c := range cmps {
		if c.Verdict != Uncertain {
			return ""
		}
	}
	what := map[string]string{"porodnost": "narození", "umrtnost": "úmrtí", "migrace": "stěhování"}[m.id]
	return "; na spolehlivé srovnání je v obci " + what + " příliš málo"
}

// rateHeadline: "Úmrtnost je výrazně vyšší než v ČR i v kraji"; "Porodnost se průkazně neliší od
// srovnávaných skupin".
func rateHeadline(noun string, cmps []Cmp, f Forms) string {
	return cmpHeadline(noun, cmps, f, "se statisticky neliší od srovnávaných skupin obcí")
}

// cmpHeadline: a sentence: noun + "je" + the proven differences, or "je srovnatelná se všemi …"
// when there are none and everything is similar, else noun + none.
func cmpHeadline(noun string, cmps []Cmp, f Forms, none string) string {
	if len(cmps) == 0 {
		return ""
	}
	if p := Proven(cmps, f); p != "" {
		return noun + " je " + p
	}
	for _, c := range cmps {
		if c.Verdict != Similar {
			return noun + " " + none
		}
	}
	return noun + " je " + Phrase(cmps, f)
}

// rateChart: the obec's rate (with its interval) and each comparator's.
func rateChart(in Input, m rateMeasure, e dash.Est, y int, cmps []Cmp) *dash.Chart {
	w := window(in.Model)
	label, id, note := in.Obec.Label, "fakt-"+m.id, "Obec: odhad za %d roky (viz „Jak to měříme“); skupiny: skutečnost za stejné roky."
	if in.Raw {
		id, note = id+"-surove", "Obec i skupiny: skutečnost, průměr za %d roky."
	} else if modelled(in, m) {
		label += " (odhad)"
	}
	rows := []map[string]any{{"uzemi": label, "hodnota": 1000 * e.Rate, "od": 1000 * e.Lo, "do": 1000 * e.Hi, "obec": true}}
	for _, c := range cmps {
		rows = append(rows, map[string]any{"uzemi": c.With.Label, "hodnota": 1000 * c.Value, "od": nil, "do": nil, "obec": false})
	}
	return dash.NewChart(id, []string{"uzemi", "hodnota", "od", "do", "obec"}, rows, dash.ChartArgs{
		Type: "bar", Title: m.noun + ": obec a srovnání",
		Subtitle: fmt.Sprintf("%s, průměr let %d–%d", m.def, y-w+1, y),
		Aes: []dash.Aes{{Type: "x", Field: "uzemi", Label: "Území"},
			{Type: "y", Field: "hodnota", Label: m.noun, Unit: "‰"}, {Type: "highlight", Field: "obec"}},
		Options: map[string]any{"table": []map[string]any{
			{"field": "od", "label": "Obec, dolní mez 90 %", "unit": "‰"},
			{"field": "do", "label": "Obec, horní mez 90 %", "unit": "‰"}}},
		Sources: in.Sources,
		Note:    fmt.Sprintf(note, w),
	})
}

// ---------------------------------------------------------------- 3. age

func averageAge(in Input) *Fact {
	y, own, ok := lastValue(in.Obec.Get(avgAge, nil))
	if !ok {
		return nil
	}
	cmps := stockCmp(in, own, 1, 3, func(t *dash.Territory) (float64, bool) {
		v, ok := t.Get(avgAge, nil)[y]
		return v, ok
	}, func(v float64) string { return years1(v) })
	text := fmt.Sprintf("Obyvatelé mají průměrný věk %s", years1(own))
	if len(cmps) > 0 {
		text += " – populace je tedy " + Phrase(cmps, Forms{"starší", "mladší", "přibližně stejně stará jako", true})
	}
	head := cmpHeadline("Populace", cmps, Forms{"starší", "mladší", "přibližně stejně stará jako", true}, "")
	if p := Proven(cmps, Forms{"starší", "mladší", "", true}); p == "" {
		head = "Průměrný věk je " + years1(own)
	}
	return &Fact{ID: "prumerny-vek", Text: text + ".", Cmps: cmps, Chart: ageChart(in), Headline: head,
		Values: fmt.Sprintf("%s let (%d)", Dec(own, 2), y)}
}

// ageChart: average age of the obec and the comparators over time.
func ageChart(in Input) *dash.Chart {
	var rows []map[string]any
	terrs := []*dash.Territory{in.Obec}
	for _, c := range in.Comparators {
		terrs = append(terrs, c.T)
	}
	for _, t := range terrs {
		v := t.Get(avgAge, nil)
		for _, y := range years(v) {
			rows = append(rows, map[string]any{"rok": y, "uzemi": t.Label, "obec": t.Self, "vek": v[y]})
		}
	}
	return dash.NewChart("fakt-prumerny-vek", []string{"rok", "uzemi", "obec", "vek"}, rows, dash.ChartArgs{
		Type: "line", Title: "Průměrný věk", Subtitle: "Průměrný věk obyvatel k 31. 12., roky",
		Aes: []dash.Aes{{Type: "x", Field: "rok", Label: "Rok", Format: "year"},
			{Type: "y", Field: "vek", Label: "Průměrný věk", Unit: "let"},
			{Type: "colour", Field: "uzemi", Label: "Území"}, {Type: "highlight", Field: "obec"}},
		Options: map[string]any{"y_zero": false}, Sources: in.Sources, Census: true,
		Note: "Skupiny: průměr obcí vážený počtem obyvatel."})
}

func ageing(in Input) *Fact {
	v := in.Obec.Get(avgAge, nil)
	ys := years(v)
	if len(ys) < 2 {
		return nil
	}
	y0, y1 := ys[0], ys[len(ys)-1]
	d := v[y1] - v[y0]
	var text string
	if math.Abs(d) < 0.5 {
		text = fmt.Sprintf("Průměrný věk se od roku %d téměř nezměnil.", y0)
	} else {
		text = fmt.Sprintf("Obyvatelstvo dlouhodobě %s – průměrný věk se od roku %d %s o %s.",
			moreLess(d, "stárne", "mládne"), y0, moreLess(d, "zvýšil", "snížil"), years1(math.Abs(d)))
	}
	return &Fact{ID: "starnuti", Text: text, Chart: ageChart(in), Values: fmt.Sprintf("%s → %s", Dec(v[y0], 1), Dec(v[y1], 1))}
}

func ageCounts(in Input) *Fact {
	y, n, ok := lastValue(in.Obec.AgeEnd(""))
	if !ok || n == 0 {
		return nil
	}
	w, k, o := in.Obec.AgeEnd(workAge)[y], in.Obec.AgeEnd(kidsAge)[y], in.Obec.AgeEnd(oldAge)[y]
	text := fmt.Sprintf("%s %s v produktivním věku 15–64 let (%s), %s v dětském věku 0–14 let (%s) a %s v důchodovém věku 65+ (%s).",
		Count(w, "obyvatel", "obyvatelé", "obyvatel"), Plural(w, "je", "jsou", "je"), Pct(w/n),
		Int(k), Pct(k/n), Int(o), Pct(o/n))
	return &Fact{ID: "vekove-skupiny", Text: text, ChartRef: "vek-skupiny", ChartTab: "abs", ChartFacet: true,
		Headline: fmt.Sprintf("Děti tvoří %s, senioři %s obyvatel", Pct(k/n), Pct(o/n)),
		Values:   fmt.Sprintf("k 31. 12. %d", y)}
}

// ageCompare: the shares of the age groups against each comparator: "vyšší podíl dětí než v ČR".
// When every group that differs differs from the same comparators in one way, they are named
// once: "Ve srovnání s krajem i s ČR má město nižší podíl dětí i lidí v produktivním věku a
// vyšší podíl seniorů."
func ageCompare(in Input) *Fact {
	y, n, ok := lastValue(in.Obec.AgeEnd(""))
	if !ok || n == 0 {
		return nil
	}
	groups := []struct{ age, who string }{
		{kidsAge, "dětí"}, {workAge, "lidí v produktivním věku"}, {oldAge, "seniorů"},
	}
	type part struct {
		who      string
		notable  []Cmp
		complete bool // every comparator differs
	}
	var parts []part
	var all []Cmp
	tab, best := "", 0.0
	tabOf := map[string]string{kidsAge: "v0", workAge: "v1", oldAge: "v2"} // dash's tab ids
	for _, g := range groups {
		p := in.Obec.AgeEnd(g.age)[y] / n
		cmps := stockCmp(in, 100*p, 1, 5, func(t *dash.Territory) (float64, bool) {
			tt := t.AgeEnd("")[y]
			return 100 * t.AgeEnd(g.age)[y] / tt, tt > 0
		}, func(v float64) string { return Dec(v, 1) + " %" })
		var notable []Cmp
		for i, c := range cmps {
			cmps[i].Test = g.who + ": " + c.Test
			if c.Verdict == Higher || c.Verdict == Lower {
				notable = append(notable, c)
				if c.Interest > best {
					tab, best = tabOf[g.age], c.Interest
				}
			}
		}
		all = append(all, cmps...)
		if len(notable) > 0 {
			parts = append(parts, part{g.who, notable, len(notable) == len(cmps)})
		}
	}
	if len(all) == 0 {
		return nil
	}
	head := func(c Cmp) string {
		h := map[Verdict]string{Higher: "vyšší podíl ", Lower: "nižší podíl "}[c.Verdict]
		if c.Strong {
			h = "výrazně " + h
		}
		return h
	}
	// one set of comparators and one verdict per age group: name the comparators once
	shared := len(parts) >= 2
	for _, p := range parts {
		if len(p.notable) != len(parts[0].notable) {
			shared = false
			break
		}
		for i, c := range p.notable {
			if c.With != parts[0].notable[i].With || head(c) != head(p.notable[0]) {
				shared = false
			}
		}
	}
	var text string
	switch {
	case len(parts) == 0:
		var where []string
		for _, c := range in.Comparators {
			where = append(where, c.Gen)
		}
		text = fmt.Sprintf("Podíly dětí, lidí v produktivním věku i seniorů se výrazně neliší od %s.", join(where, " i "))
	case shared:
		var with []string
		for _, c := range parts[0].notable {
			with = append(with, c.With.Ins)
		}
		var cmp string
		if len(with) == len(in.Comparators) && len(with) >= 3 {
			cmp = "se všemi srovnávanými skupinami obcí"
		} else {
			cmp = join(with, " i ")
		}
		// "nižší podíl dětí i lidí v produktivním věku a vyšší podíl seniorů"
		var clauses []string
		for i := 0; i < len(parts); {
			h, whos := head(parts[i].notable[0]), []string{parts[i].who}
			j := i + 1
			for ; j < len(parts) && head(parts[j].notable[0]) == h; j++ {
				whos = append(whos, parts[j].who)
			}
			clauses = append(clauses, h+join(whos, " i "))
			i = j
		}
		text = fmt.Sprintf("Ve srovnání %s má %s %s.", cmp, strings.ToLower(in.Subject.Short), join(clauses, " a "))
	default:
		// neighbouring age groups that differ, each in one way, from the same comparators share
		// them: "nižší podíl lidí v produktivním věku a vyšší podíl seniorů než v kraji i v ČR"
		uniform := func(p part) bool {
			for _, c := range p.notable {
				if head(c) != head(p.notable[0]) {
					return false
				}
			}
			return true
		}
		same := func(p, q part) bool {
			if !uniform(p) || !uniform(q) || len(p.notable) != len(q.notable) {
				return false
			}
			for i := range p.notable {
				if p.notable[i].With != q.notable[i].With {
					return false
				}
			}
			return true
		}
		var clauses []string
		for i := 0; i < len(parts); {
			j := i + 1
			for j < len(parts) && same(parts[i], parts[j]) {
				j++
			}
			if j == i+1 {
				p := parts[i]
				clauses = append(clauses, phrase(p.notable, Forms{"vyšší podíl " + p.who, "nižší podíl " + p.who, "", false}, p.complete))
			} else {
				var heads, where []string
				for _, p := range parts[i:j] {
					heads = append(heads, head(p.notable[0])+p.who)
				}
				for _, c := range parts[i].notable {
					where = append(where, c.With.Loc)
				}
				w := join(where, " i ")
				if parts[i].complete && len(where) >= 3 {
					w = "ve všech srovnávaných skupinách obcí"
				}
				clauses = append(clauses, join(heads, " a ")+" než "+w)
			}
			i = j
		}
		list := join(clauses, " a ") // "x, y a z"; but not "x a y a z" when a clause has its own "a"
		if strings.Contains(strings.Join(clauses, ""), " a ") {
			list = strings.Join(clauses, ", ")
		}
		text = fmt.Sprintf("%s má %s.", in.Subject.Short, list)
	}
	// the headline names no comparator, so it holds whichever tab the chart is switched to
	var heads []string // "nižší podíl dětí i lidí v produktivním věku", "vyšší podíl seniorů"
	last := ""
	for _, p := range parts {
		u := true
		for _, c := range p.notable {
			u = u && head(c) == head(p.notable[0])
		}
		switch h := head(p.notable[0]); {
		case !u:
		case h == last:
			heads[len(heads)-1] += " i " + p.who
		default:
			heads, last = append(heads, h+p.who), h
		}
	}
	headline := "Věková skladba je podobná jako ve srovnávaných skupinách obcí"
	if len(heads) > 0 {
		headline = in.Subject.Short + " má " + join(heads, " a ")
	} else if len(parts) > 0 {
		headline = ""
	}
	return &Fact{ID: "vekove-srovnani", Text: text, Cmps: all, ChartRef: "vek-skupiny-srovnani", ChartTab: tab, Headline: headline}
}

// ---------------------------------------------------------------- 4. dependency

type depIdx struct{ kids, old, total, n, work float64 }

func dependencyAt(t *dash.Territory, y int) (depIdx, bool) {
	k, w, o := t.AgeEnd(kidsAge)[y], t.AgeEnd(workAge)[y], t.AgeEnd(oldAge)[y]
	if w == 0 {
		return depIdx{}, false
	}
	return depIdx{100 * k / w, 100 * o / w, 100 * (k + o) / w, k + w + o, w}, true
}

func dependency(in Input) *Fact {
	y, ok := lastYear(in.Obec.AgeEnd(workAge))
	if !ok {
		return nil
	}
	d, ok := dependencyAt(in.Obec, y)
	if !ok {
		return nil
	}
	text := fmt.Sprintf("Pro ekonomiku je důležitý index závislosti, který říká, kolik závislých osob (dětí a seniorů) "+
		"připadá na 100 osob v produktivním věku. %s připadá na 100 obyvatel produktivního věku %s dětí a %s seniorů, "+
		"celkový index závislosti je tedy %s.", in.Subject.InBare, Dec(d.kids, 0), Dec(d.old, 0), Dec(d.total, 0))
	return &Fact{ID: "zavislost", Text: text, ChartRef: "zavislost",
		Headline: fmt.Sprintf("Na 100 lidí v produktivním věku připadá %s dětí a %s seniorů", Dec(d.kids, 0), Dec(d.old, 0)),
		Values:   fmt.Sprintf("%d: %s + %s = %s", y, Dec(d.kids, 1), Dec(d.old, 1), Dec(d.total, 1))}
}

func dependencyTrend(in Input) *Fact {
	ys := years(in.Obec.AgeEnd(workAge))
	if len(ys) < 2 {
		return nil
	}
	y0, y1 := ys[0], ys[len(ys)-1]
	a, ok1 := dependencyAt(in.Obec, y0)
	b, ok2 := dependencyAt(in.Obec, y1)
	if !ok1 || !ok2 {
		return nil
	}
	d := b.total - a.total
	if math.Abs(d) < 1 {
		return &Fact{ID: "zavislost-trend", Text: fmt.Sprintf("Index se od roku %d téměř nezměnil.", y0), ChartRef: "zavislost"}
	}
	dk, do := b.kids-a.kids, b.old-a.old
	var why string
	if math.Abs(do) >= math.Abs(dk) {
		why = moreLess(do, "přibylo seniorů", "ubylo seniorů")
	} else {
		why = moreLess(dk, "přibylo dětí", "ubylo dětí")
	}
	text := fmt.Sprintf("Index se dlouhodobě %s – od roku %d %s o %s. Trend lze připsat hlavně tomu, že %s.",
		moreLess(d, "zvyšuje", "snižuje"), y0, moreLess(d, "vzrostl", "klesl"), points(math.Round(math.Abs(d))), why)
	return &Fact{ID: "zavislost-trend", Text: text, ChartRef: "zavislost",
		Values: fmt.Sprintf("děti %s, senioři %s bodu", SignedDec(dk), SignedDec(do))}
}

func dependencyCompare(in Input) *Fact {
	y, ok := lastYear(in.Obec.AgeEnd(workAge))
	if !ok {
		return nil
	}
	d, ok := dependencyAt(in.Obec, y)
	if !ok || d.n == 0 {
		return nil
	}
	cmps := stockCmp(in, d.total, 2, 8, func(t *dash.Territory) (float64, bool) {
		x, ok := dependencyAt(t, y)
		return x.total, ok
	}, func(v float64) string { return Dec(v, 1) })
	if len(cmps) == 0 {
		return nil
	}
	text := "Index závislosti je " + Phrase(cmps, Forms{"vyšší", "nižší", "srovnatelný", false}) + "."
	return &Fact{ID: "zavislost-srovnani", Text: text, Cmps: cmps, ChartRef: "zavislost-srovnani", ChartTab: "celkova",
		Headline: cmpHeadline("Index závislosti", cmps, Forms{"vyšší", "nižší", "srovnatelný", false}, "se výrazně neliší od srovnávaných skupin obcí")}
}

// agingIndex: seniors per 100 children (index stáří). No chart of its own: it is a tab of the
// dependency comparison above, so the sentence joins that chart's text instead of adding one.
func agingIndex(in Input) *Fact {
	y, ok := lastYear(in.Obec.AgeEnd(kidsAge))
	if !ok {
		return nil
	}
	at := func(t *dash.Territory) (float64, bool) {
		k := t.AgeEnd(kidsAge)[y]
		return 100 * t.AgeEnd(oldAge)[y] / k, k > 0
	}
	own, ok := at(in.Obec)
	if !ok {
		return nil
	}
	cmps := stockCmp(in, own, 5, 15, at, func(v float64) string { return Dec(v, 0) })
	text := fmt.Sprintf("Na 100 dětí připadá %s %s (index stáří)", Dec(own, 0), Plural(own, "senior", "senioři", "seniorů"))
	if len(cmps) > 0 {
		text += " – " + Phrase(cmps, Forms{"víc", "méně", "přibližně stejně jako", true})
	}
	return &Fact{ID: "index-stari", Text: text + ".", Cmps: cmps,
		Values: fmt.Sprintf("%d: %s", y, Dec(own, 1))}
}

// ---------------------------------------------------------------- caveats

func caveats(in Input) []Fact {
	var out []Fact
	mid := in.Obec.Mid()
	if y, ok := lastYear(mid); ok && mid[y] < 1000 {
		kind := "odhady"
		if in.Raw {
			kind = "průměry"
		}
		out = append(out, Fact{ID: "mala-obec", About: "porodnost",
			Text: fmt.Sprintf("V malé obci se jednotlivé roky liší o pár lidí, které nic neznamenají; porodnost, úmrtnost "+
				"a migrace jsou proto %s za %d roky.", kind, window(in.Model))})
	}
	if unusual(in.Obec.Pop(), 2021) {
		out = append(out, Fact{ID: "scitani", About: "trend",
			Text: "Počty obyvatel od roku 2021 navazují na sčítání lidu, takže část změny mezi lety 2020 a 2021 je jen statistická oprava."})
	}
	if spike(in.Obec.Migration(), 2022) {
		out = append(out, Fact{ID: "uprchlici", About: "pricina",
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

// spike: the value in year y is well above its usual level: further above the median of the other
// years than three times their typical spread (and by at least 10). Measured from the level, not
// from zero, so a town that usually loses 170 people a year and gains 240 counts too.
func spike(v dash.Values, y int) bool {
	x, ok := v[y]
	if !ok {
		return false
	}
	var others []float64
	for k, c := range v {
		if k != y {
			others = append(others, c)
		}
	}
	if len(others) < 5 {
		return false
	}
	med := median(others)
	dev := make([]float64, len(others))
	for i, c := range others {
		dev[i] = math.Abs(c - med)
	}
	return x-med > 3*median(dev) && x-med >= 10
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if n := len(s); n%2 == 1 {
		return s[n/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
