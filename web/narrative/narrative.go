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
	"sort"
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

// Article is the composed text.
type Article struct {
	Paragraphs  []Paragraph
	Caveats     []Fact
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

// Forms of a comparison phrase for one measure: "vyšší", "nižší",
// and how to say "about the same": "srovnatelná s" + Ins, or "přibližně stejně stará jako" + Loc.
type Forms struct {
	Higher, Lower string
	Similar       string
	SimilarLoc    bool // Similar takes the locative ("jako v ČR") instead of the instrumental ("s ČR")
}

// Phrase: "výrazně vyšší než v ČR, vyšší než v SO ORP a srovnatelná s podobně velkými obcemi".
// Every comparator is named; differences come first, the strongest first.
func Phrase(cmps []Cmp, f Forms) string {
	groups := []struct {
		v      Verdict
		strong bool
		head   string
	}{
		{Higher, true, "výrazně " + f.Higher + " než "}, {Higher, false, f.Higher + " než "},
		{Lower, true, "výrazně " + f.Lower + " než "}, {Lower, false, f.Lower + " než "},
	}
	var parts []string
	for _, g := range groups {
		var names []string
		for _, c := range sorted(cmps) {
			if c.Verdict == g.v && c.Strong == g.strong {
				names = append(names, c.With.Loc)
			}
		}
		if len(names) > 0 {
			parts = append(parts, g.head+join(names, " i "))
		}
	}
	var same []string
	for _, c := range cmps {
		if c.Verdict == Similar {
			if f.SimilarLoc {
				same = append(same, c.With.Loc)
			} else {
				same = append(same, c.With.Ins)
			}
		}
	}
	if len(same) > 0 {
		parts = append(parts, f.Similar+" "+join(same, " i "))
	}
	text := join(parts, " a ")
	// gaps within chance: which way, with the values, and a warning
	var unsure []string
	for _, v := range []Verdict{Higher, Lower} {
		var names []string
		for _, c := range sorted(cmps) {
			if c.Verdict == Uncertain && c.Lean == v {
				names = append(names, fmt.Sprintf("%s (%s)", c.With.Loc, c.Show))
			}
		}
		if len(names) > 0 {
			word := f.Higher
			if v == Lower {
				word = f.Lower
			}
			unsure = append(unsure, word+" než "+join(names, " i "))
		}
	}
	if len(unsure) > 0 {
		u := join(unsure, " a ") + ", u obce této velikosti to ale může být náhoda"
		if text == "" {
			return u
		}
		return text + "; " + u
	}
	return text
}

func sorted(cmps []Cmp) []Cmp {
	out := append([]Cmp{}, cmps...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Interest > out[j].Interest })
	return out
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
