package narrative

import (
	"math"
	"strconv"
	"strings"
)

// Number formatting and agreement in Czech.

// Int: 9716 -> "9 716" (non-breaking space as thousands separator).
func Int(v float64) string {
	n := int64(math.Round(v))
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(c)
	}
	if neg {
		return "−" + b.String()
	}
	return b.String()
}

// Dec: one decimal with a comma; whole numbers lose ",0".
func Dec(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if digits > 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.Replace(strings.Replace(s, ".", ",", 1), "-", "−", 1)
}

// Pct: a share 0.183 -> "18 %" (one decimal below 10 %).
func Pct(share float64) string {
	p := 100 * share
	if math.Abs(p) < 10 {
		return Dec(p, 1) + " %"
	}
	return Int(p) + " %"
}

// Plural picks the form for n: 1 -> one, 2–4 -> few, else many.
func Plural(n float64, one, few, many string) string {
	k := int64(math.Abs(math.Round(n)))
	switch {
	case k == 1:
		return one
	case k >= 2 && k <= 4:
		return few
	}
	return many
}

// Count: "36 obyvatel", "1 dítě", "3 děti".
func Count(n float64, one, few, many string) string {
	return Int(n) + " " + Plural(n, one, few, many)
}

// Subject is how a sentence names the obec, with the grammatical gender of its head noun.
type Subject struct {
	Name   string // "Obec Radešínská Svratka"
	Gender byte   // 'f', 'n' or 'm'
}

// Past: the past tense of a verb stem agreeing with the subject: Past("měl") -> měla/mělo/měl.
func (s Subject) Past(stem string) string {
	switch s.Gender {
	case 'f':
		return stem + "a"
	case 'n':
		return stem + "o"
	}
	return stem
}

// NewSubject: "Obec X" (f), "Město X" (n), "Městys X" (m) from the type label.
func NewSubject(typeLabel, name string) Subject {
	g := byte('f')
	switch {
	case strings.Contains(strings.ToLower(typeLabel), "město"):
		g = 'n'
	case strings.ToLower(typeLabel) == "městys":
		g = 'm'
	}
	if strings.HasPrefix(name, typeLabel) {
		return Subject{Name: name, Gender: g}
	}
	return Subject{Name: typeLabel + " " + name, Gender: g}
}
