// Package narrative turns the numbers of a dashboard into a short article.
//
// An article is a fixed sequence of paragraphs (the template in spec.md);
// each sentence is a Fact computed from the same data as the charts. Facts
// that compare the obec with other territories carry one Cmp per comparison
// territory with a verdict from a statistical test, and the sentence names
// all of them, grouped by verdict. Nothing is written by a language model.
// This file is theme-agnostic; demografie.go holds the demography article.
package narrative

import (
	"fmt"
	"strings"

	"obcevkostce/web/dash"
)

// Comparator is a territory the text compares with, and how Czech names it.
type Comparator struct {
	Label string // full name: "SO ORP Nové Město na Moravě"
	Short string // in the text: "SO ORP"
	Nom   string // as a subject: "SO ORP", "kraj", "ČR"
	Gen   string // "obcí SO ORP / okresu / kraje"
	Loc   string // "v SO ORP"
	Ins   string // "se SO ORP"
	Type  string // group type (kraj, SO ORP, velikost, stát …) or "skupina"
	T     *dash.Territory
}

// NewComparator names a comparison territory by its role. `taken` holds the
// short names already used, so a second kraj is named by its label instead.
func NewComparator(label, groupType string, t *dash.Territory, taken map[string]bool) *Comparator {
	c := &Comparator{Label: label, Type: groupType, T: t}
	switch groupType {
	case "SO ORP":
		c.Short, c.Gen, c.Loc, c.Ins = "SO ORP", "SO ORP", "v SO ORP", "se SO ORP"
	case "okres":
		c.Short, c.Gen, c.Loc, c.Ins = "okres", "okresu", "v okrese", "s okresem"
	case "kraj":
		c.Short, c.Gen, c.Loc, c.Ins = "kraj", "kraje", "v kraji", "s krajem"
	case "velikost":
		c.Short, c.Gen, c.Loc, c.Ins = "podobně velké obce", "podobně velkých obcí", "v podobně velkých obcích", "s podobně velkými obcemi"
	case "stát":
		c.Short, c.Gen, c.Loc, c.Ins = "ČR", "ČR", "v ČR", "s ČR"
	}
	c.Nom = c.Short
	if c.Short == "" || taken[c.Short] {
		c.Short, c.Loc, c.Ins = "„"+label+"“", "ve skupině „"+label+"“", "se skupinou „"+label+"“"
		c.Nom, c.Gen = "skupina „"+label+"“", "skupiny „"+label+"“"
	}
	taken[c.Short] = true
	return c
}

// Verdict of a comparison.
type Verdict int

const (
	Similar   Verdict = iota // practically the same
	Higher                   // higher, beyond chance
	Lower                    // lower, beyond chance
	Uncertain                // a gap too big to call similar but within chance; Lean says which way
)

// Cmp is the obec against one comparator on one measure.
type Cmp struct {
	With     *Comparator
	Value    float64 // the comparator's value
	Verdict  Verdict
	Strong   bool    // "výrazně"
	Interest float64 // how notable, for ordering (e.g. certainty, or difference in standard errors)
	Test     string  // what decided it, for the review table
	Lean     Verdict // for Uncertain: Higher or Lower
	Show     string  // the comparator's value as the text quotes it ("5,3 ‰")
}

// Fact is one sentence (or two) of the article with what it rests on.
type Fact struct {
	ID         string
	Text       string
	Values     string      // the numbers behind it, for the review table
	Cmps       []Cmp       // comparisons, if any
	Chart      *dash.Chart // a chart made for this fact (nil: see ChartRef)
	ChartRef   string      // or an existing dashboard chart
	ChartTab   string      // the tab the chart opens on ("" = its first)
	ChartFacet bool        // open the chart split into small multiples
	Glosses    []string
	About      string // a caveat: the fact whose charts it explains (it is shown under them)
	// Headline: the chart's title when this fact introduces it, its takeaway ("Ubývá hlavně
	// stěhováním"); the chart's own name moves into its subtitle. "" = the chart's own title.
	Headline string

	Eye        bool   // show the eye button: the last fact of the paragraph with this view
	ChartTitle string // the chart's title (and tab), next to the eye
	TabIndex   int    // position of ChartTab among the chart's tabs, -1 = none
}

// View identifies what the eye shows: the chart, its tab and whether it is split.
func (f Fact) View() string {
	if f.ChartID() == "" {
		return ""
	}
	return fmt.Sprintf("%s|%s|%t", f.ChartID(), f.ChartTab, f.ChartFacet)
}

// ChartID is the chart the eye button opens ("" = none).
func (f Fact) ChartID() string {
	if f.Chart != nil {
		return f.Chart.Spec.ID
	}
	return f.ChartRef
}

// Paragraph of the article.
type Paragraph struct {
	ID, Title string
	Facts     []Fact
	Blocks    []Block // the facts split by chart (set by finish)
}

// Block is a run of sentences with the charts they introduce: a new block starts at each
// sentence with a chart (view) the paragraph has not shown yet. On the page each block's
// charts sit beside it, in the documents under it.
type Block struct {
	Facts  []Fact
	Charts []Fact // the facts whose view the block shows, in order of first use
	Notes  []Fact // caveats about these charts
}

// Text of the block's sentences.
func (b Block) Text() string {
	var s []string
	for _, f := range b.Facts {
		s = append(s, f.Text)
	}
	return strings.Join(s, " ")
}

// blocks splits the paragraph's facts; see Block.
func (p Paragraph) blocks() []Block {
	var out []Block
	seen := map[string]bool{}
	for _, f := range p.Facts {
		v := f.View()
		fresh := v != "" && !seen[v]
		if len(out) == 0 || (fresh && len(out[len(out)-1].Charts) > 0) {
			out = append(out, Block{})
		}
		b := &out[len(out)-1]
		b.Facts = append(b.Facts, f)
		if fresh {
			seen[v] = true
			b.Charts = append(b.Charts, f)
		}
	}
	return out
}

// FirstEye is the key of the paragraph's first eye (opened by default), "" if it has none.
func (p Paragraph) FirstEye() string {
	for _, f := range p.Facts {
		if f.Eye {
			return p.ID + "/" + f.ID
		}
	}
	return ""
}

// Charts: the facts that show a chart, one per view (chart, tab, split), in the order of the
// first sentence that uses it.
func (p Paragraph) Charts() []Fact {
	var out []Fact
	seen := map[string]bool{}
	for _, f := range p.Facts {
		if v := f.View(); v != "" && !seen[v] {
			seen[v] = true
			out = append(out, f)
		}
	}
	return out
}

// Article is the composed text.
type Article struct {
	Paragraphs  []Paragraph
	Caveats     []Fact // all of them; each also sits in the block of the fact it is about
	Loose       []Fact // caveats with no block to sit in (their fact is not in the text)
	Glossary    []Gloss
	Comparators []*Comparator
	Charts      map[string]*dash.Chart // charts made for facts, by id
}

// Gloss is a short explanation of how something is measured.
type Gloss struct{ ID, Term, Text string }

// Plain is the article as plain text, for copying.
func (a Article) Plain() string {
	var paras []string
	for _, p := range a.Paragraphs {
		var s []string
		for _, f := range p.Facts {
			s = append(s, f.Text)
		}
		paras = append(paras, strings.Join(s, " "))
	}
	var c []string
	for _, f := range a.Caveats {
		c = append(c, f.Text)
	}
	if len(c) > 0 {
		paras = append(paras, strings.Join(c, " "))
	}
	return strings.Join(paras, "\n\n")
}

// SetChartTitles names the view behind each eye from the charts (the dashboard's and the
// fact charts) and finds the position of its tab.
func (a *Article) SetChartTitles(charts map[string]*dash.Chart) {
	for i := range a.Paragraphs {
		for j := range a.Paragraphs[i].Facts {
			f := &a.Paragraphs[i].Facts[j]
			f.TabIndex = -1
			c := charts[f.ChartID()]
			if c == nil {
				continue
			}
			f.ChartTitle = c.Spec.Title
			for k, t := range c.Spec.Tabs {
				if t.ID == f.ChartTab {
					f.TabIndex = k
					if k > 0 || f.ChartFacet {
						f.ChartTitle += ": " + t.Label
					}
				}
			}
			if f.ChartFacet {
				f.ChartTitle += " (rozděleně)"
			}
		}
	}
}

// finish marks the eyes, and collects the charts and the explanations the facts use.
func (a *Article) finish(glossary map[string]Gloss) {
	for i := range a.Paragraphs {
		// one eye per view in a paragraph: on the last sentence that uses it
		fs := a.Paragraphs[i].Facts
		last := map[string]int{}
		for j := range fs {
			if v := fs[j].View(); v != "" {
				last[v] = j
			}
		}
		for j := range fs {
			v := fs[j].View()
			fs[j].Eye = v != "" && last[v] == j
		}
	}
	// blocks, and each caveat under the charts of the fact it is about
	for i := range a.Paragraphs {
		a.Paragraphs[i].Blocks = a.Paragraphs[i].blocks()
	}
	for _, c := range a.Caveats {
		if !a.place(c) {
			a.Loose = append(a.Loose, c)
		}
	}
	a.Charts = map[string]*dash.Chart{}
	used := map[string]bool{}
	visit := func(f Fact) {
		if f.Chart != nil {
			a.Charts[f.Chart.Spec.ID] = f.Chart
		}
		for _, g := range f.Glosses {
			if gl, ok := glossary[g]; ok && !used[g] {
				a.Glossary = append(a.Glossary, gl)
				used[g] = true
			}
		}
	}
	for _, p := range a.Paragraphs {
		for _, f := range p.Facts {
			visit(f)
		}
	}
	for _, f := range a.Caveats {
		visit(f)
	}
}

// place puts caveat c into the block that holds the fact it is about.
func (a *Article) place(c Fact) bool {
	for i := range a.Paragraphs {
		for j := range a.Paragraphs[i].Blocks {
			b := &a.Paragraphs[i].Blocks[j]
			for _, f := range b.Facts {
				if c.About != "" && f.ID == c.About {
					b.Notes = append(b.Notes, c)
					return true
				}
			}
		}
	}
	return false
}

// Forms of a comparison phrase for one measure: "vyšší", "nižší",
// and how to say "about the same": "srovnatelná s" + Ins, or "přibližně stejně stará jako" + Loc.
type Forms struct {
	Higher, Lower string
	Similar       string
	SimilarLoc    bool // Similar takes the locative ("jako v ČR") instead of the instrumental ("s ČR")
}

// Phrase: "srovnatelná s krajem, výrazně nižší než v podobně velkých obcích i v ČR".
// Every comparator is named, always in the order of the selection (cmps come in that order),
// so the groups stand in the same order in every sentence; comparators with the same verdict
// share one clause, placed where the first of them stands. An unproven gap joins a clause of
// the same direction ("nižší než v ČR i v kraji (3,6 ‰, zde rozdíl není průkazný)"); the
// others follow, hedged. Three or more groups with one verdict are "všechny srovnávané skupiny".
func Phrase(cmps []Cmp, f Forms) string { return phrase(cmps, f, true) }

// Proven: Phrase of the proven differences only ("výrazně vyšší než v ČR i v kraji"); "" if none.
func Proven(cmps []Cmp, f Forms) string {
	var d []Cmp
	for _, c := range cmps {
		if c.Verdict == Higher || c.Verdict == Lower {
			d = append(d, c)
		}
	}
	if len(d) == 0 {
		return ""
	}
	return phrase(d, f, len(d) == len(cmps))
}

// phrase: Phrase of cmps, which are every comparator of the selection only when complete.
func phrase(cmps []Cmp, f Forms, complete bool) string {
	type clause struct {
		head  string
		names []string
	}
	var clauses []*clause
	byHead := map[string]*clause{}
	add := func(head, name string) {
		c := byHead[head]
		if c == nil {
			c = &clause{head: head}
			byHead[head] = c
			clauses = append(clauses, c)
		}
		c.names = append(c.names, name)
	}
	word := func(v Verdict) string {
		if v == Higher {
			return f.Higher
		}
		return f.Lower
	}
	var unsure []*clause
	unsureBy := map[Verdict]*clause{}
	// directions with a plain (not "výrazně") proven clause take their unproven gaps in
	plain := map[Verdict]bool{}
	for _, c := range cmps {
		if (c.Verdict == Higher || c.Verdict == Lower) && !c.Strong {
			plain[c.Verdict] = true
		}
	}
	for _, c := range cmps {
		switch c.Verdict {
		case Higher, Lower:
			head := word(c.Verdict) + " než "
			if c.Strong {
				head = "výrazně " + head
			}
			add(head, c.With.Loc)
		case Similar:
			if f.SimilarLoc {
				add(f.Similar+" ", c.With.Loc)
			} else {
				add(f.Similar+" ", c.With.Ins)
			}
		case Uncertain:
			if plain[c.Lean] {
				add(word(c.Lean)+" než ", fmt.Sprintf("%s (%s, zde rozdíl není průkazný)", c.With.Loc, c.Show))
				continue
			}
			u := unsureBy[c.Lean]
			if u == nil {
				u = &clause{head: word(c.Lean) + " než "}
				unsureBy[c.Lean] = u
				unsure = append(unsure, u)
			}
			u.names = append(u.names, fmt.Sprintf("%s (%s)", c.With.Loc, c.Show))
		}
	}
	text := func(cs []*clause) string {
		var parts []string
		for _, c := range cs {
			parts = append(parts, c.head+join(c.names, " i "))
		}
		return join(parts, " a ")
	}
	if complete && len(cmps) >= 3 && len(clauses) == 1 && len(unsure) == 0 && !strings.Contains(strings.Join(clauses[0].names, ""), "(") {
		all := "ve všech srovnávaných skupinách"
		if clauses[0].head == f.Similar+" " && !f.SimilarLoc {
			all = "se všemi srovnávanými skupinami"
		}
		return clauses[0].head + all
	}
	sure := text(clauses)
	if len(unsure) == 0 {
		return sure
	}
	u := text(unsure) + ", rozdíl ale není průkazný"
	if sure == "" {
		return u
	}
	return sure + "; " + u
}

// join: "a", "a i b", "a, b i c".
func join(items []string, last string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + last + items[len(items)-1]
}

// describe a comparison for the review table.
func (c Cmp) String() string {
	v := map[Verdict]string{Similar: "≈", Higher: ">", Lower: "<"}[c.Verdict]
	if c.Strong {
		v += v
	}
	if c.Verdict == Uncertain {
		v = "?" + map[Verdict]string{Higher: ">", Lower: "<"}[c.Lean]
	}
	return fmt.Sprintf("%s %s (%s)", v, c.With.Short, c.Test)
}
