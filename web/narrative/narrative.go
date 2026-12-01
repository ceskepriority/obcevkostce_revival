// Package narrative turns the numbers of a dashboard into a few sentences.
//
// A theme computes candidate facts (each with the numbers it quotes, a score
// and the slot of the story it can fill); Compose keeps the best fact per slot
// and lays them out in slot order. Facts are deterministic: every number in the
// text is computed from the same data the charts show, never written by a model.
// This file is theme-agnostic; demografie.go holds the demography facts.
package narrative

import (
	"sort"
	"strings"

	"obcevkostce/web/dash"
)

// Slot is the place of a fact in the story; the text follows this order.
type Slot int

const (
	SlotState   Slot = iota // where things stand
	SlotChange              // how they changed recently
	SlotDriver              // why
	SlotCompare             // how the obec differs from comparable ones
	SlotAge                 // a second theme strand (here: age structure)
	SlotCaveat              // how to read the numbers
)

// slotLimit: how many facts a slot may hold.
var slotLimit = map[Slot]int{SlotState: 1, SlotChange: 1, SlotDriver: 1, SlotCompare: 2, SlotAge: 1, SlotCaveat: 3}

// Score says how worth telling a fact is. Total = Policy × (Deviation + Change) × Reliability.
type Score struct {
	Deviation   float64 // how far from comparable obce, weighted by how sure we are (0 = typical)
	Change      float64 // how large or unusual a change over time
	Policy      float64 // how much the obec can act on it (editorial weight per fact type)
	Reliability float64 // 0–1: small numbers, breaks in the data
}

func (s Score) Total() float64 { return s.Policy * (s.Deviation + s.Change) * s.Reliability }

// Fact is one candidate sentence with what it rests on.
type Fact struct {
	ID       string // stable, e.g. "porodnost-srovnani"; used for anchors and tests
	Slot     Slot
	Score    Score
	Text     string      // the sentence, in Czech
	Chart    *dash.Chart // a chart made for this fact (nil: see ChartRef)
	ChartRef string      // or an existing dashboard chart
	Glosses  []string    // ids of the explanations the sentence relies on
	Always   bool        // shown regardless of score (state, caveats)
}

// MinScore: facts below it are not worth a sentence.
const MinScore = 0.25

// Sentence is a fact as rendered.
type Sentence struct {
	ID, Text, ChartID string
}

// Summary is the composed text.
type Summary struct {
	Sentences []Sentence
	Caveats   []Sentence
	Glossary  []Gloss
	Charts    map[string]*dash.Chart // charts made for facts, by id
	All       []Candidate            // every candidate fact and what happened to it (for review)
}

// Candidate is a fact as Compose saw it.
type Candidate struct {
	Fact
	Status string // "použito", "slot plný", "pod prahem", "náhradní"
}

var slotName = map[Slot]string{SlotState: "stav", SlotChange: "vývoj", SlotDriver: "příčina",
	SlotCompare: "srovnání", SlotAge: "věk", SlotCaveat: "upozornění"}

// SlotName: the Czech name of a fact's slot.
func (f Fact) SlotName() string { return slotName[f.Slot] }

// Gloss is a short explanation of how something is measured.
type Gloss struct{ ID, Term, Text string }

// Plain is the summary as plain text, for copying.
func (s Summary) Plain() string {
	var b strings.Builder
	for i, x := range s.Sentences {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(x.Text)
	}
	for _, x := range s.Caveats {
		b.WriteString(" " + x.Text)
	}
	return b.String()
}

// Compose picks the best facts per slot. `typical` is used when no comparison fact
// is notable enough, so the text says so instead of inflating a small difference.
func Compose(facts []Fact, typical *Fact, glossary map[string]Gloss) Summary {
	status := map[*Fact]string{}
	bySlot := map[Slot][]*Fact{}
	for i := range facts {
		f := &facts[i]
		if f.Always || f.Score.Total() >= MinScore {
			bySlot[f.Slot] = append(bySlot[f.Slot], f)
		} else {
			status[f] = "pod prahem"
		}
	}
	if typical != nil {
		if len(bySlot[SlotCompare]) == 0 {
			bySlot[SlotCompare] = []*Fact{typical}
		} else {
			status[typical] = "náhradní (nepotřeba)"
		}
	}
	sum := Summary{Charts: map[string]*dash.Chart{}}
	used := map[string]bool{}
	for slot := SlotState; slot <= SlotCaveat; slot++ {
		fs := bySlot[slot]
		sort.SliceStable(fs, func(i, j int) bool { return fs[i].Score.Total() > fs[j].Score.Total() })
		for i, f := range fs {
			if i >= slotLimit[slot] {
				status[f] = "slot plný"
				continue
			}
			status[f] = "použito"
			s := Sentence{ID: f.ID, Text: f.Text, ChartID: f.ChartRef}
			if f.Chart != nil {
				s.ChartID = f.Chart.Spec.ID
				sum.Charts[s.ChartID] = f.Chart
			}
			if slot == SlotCaveat {
				sum.Caveats = append(sum.Caveats, s)
			} else {
				sum.Sentences = append(sum.Sentences, s)
			}
			for _, g := range f.Glosses {
				if !used[g] {
					if gl, ok := glossary[g]; ok {
						sum.Glossary = append(sum.Glossary, gl)
					}
					used[g] = true
				}
			}
		}
	}
	all := facts
	if typical != nil {
		all = append(append([]Fact{}, facts...), *typical)
	}
	for i := range all {
		f := &all[i]
		st := status[f]
		if i == len(facts) && typical != nil {
			st = status[typical]
		} else if i < len(facts) {
			st = status[&facts[i]]
		}
		sum.All = append(sum.All, Candidate{Fact: *f, Status: st})
	}
	sort.SliceStable(sum.All, func(i, j int) bool {
		a, b := sum.All[i], sum.All[j]
		if a.Slot != b.Slot {
			return a.Slot < b.Slot
		}
		return a.Score.Total() > b.Score.Total()
	})
	return sum
}
