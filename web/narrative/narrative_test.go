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
		{Pct(0.183), "18 %"},
		{Count(1, "dítě", "děti", "dětí"), "1 dítě"},
		{Count(3, "dítě", "děti", "dětí"), "3 děti"},
		{Count(77, "dítě", "děti", "dětí"), "77 dětí"},
		{NewSubject("Město", "Nové Město na Moravě").Past("měl"), "mělo"},
		{NewSubject("Obec", "Radešínská Svratka").Past("měl"), "měla"},
		{NewSubject("Městys", "Bobrová").Past("měl"), "měl"},
		{NewSubject("Hlavní město", "Praha").Name, "Hlavní město Praha"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestComposeKeepsBestPerSlotAndFallsBackToTypical(t *testing.T) {
	facts := []Fact{
		{ID: "state", Slot: SlotState, Always: true, Text: "A."},
		{ID: "weak", Slot: SlotCompare, Score: Score{Deviation: 0.1, Policy: 1, Reliability: 1}, Text: "weak"},
		{ID: "age1", Slot: SlotAge, Score: Score{Deviation: 1, Policy: 1, Reliability: 1}, Text: "B."},
		{ID: "age2", Slot: SlotAge, Score: Score{Deviation: 2, Policy: 1, Reliability: 1}, Text: "C."},
	}
	typical := &Fact{ID: "typical", Slot: SlotCompare, Always: true, Text: "T."}
	s := Compose(facts, typical, nil)
	var ids []string
	for _, x := range s.Sentences {
		ids = append(ids, x.ID)
	}
	if got := strings.Join(ids, ","); got != "state,typical,age2" {
		t.Fatalf("sentences %s", got)
	}
}

// A small obec, growing, with a high modelled birth rate against its group.
func TestDemografieSmallObec(t *testing.T) {
	var rows, base []dash.Row
	for y := 2000; y <= 2025; y++ {
		pop := 580 + float64(y-2000)*1.5
		rows = append(rows,
			dash.Row{Indicator: "czso.2406K", Year: y, Value: pop},
			dash.Row{Indicator: "czso.9379W", Year: y, Value: pop},
			dash.Row{Indicator: "czso.4355ZN", Year: y, Value: 8},
			dash.Row{Indicator: "czso.5393", Year: y, Value: 6},
			dash.Row{Indicator: "czso.5402", Year: y, Value: 0},
		)
		base = append(base,
			dash.Row{Indicator: "czso.2406K", Year: y, Value: 40000},
			dash.Row{Indicator: "czso.9379W", Year: y, Value: 40000},
			dash.Row{Indicator: "czso.4355ZN", Year: y, Value: 360},
			dash.Row{Indicator: "czso.5393", Year: y, Value: 400},
			dash.Row{Indicator: "czso.5402", Year: y, Value: 0},
		)
	}
	me := dash.NewTerritory("Ves", true, rows)
	me.SetModel([]dash.ModelRow{
		{Indicator: "czso.4355ZN", Year: 2025, Rate: 0.0125, Lo: 0.0110, Hi: 0.0140, Shape: 400, PostRate: 32000, Exposure: 1850, K: 9000},
		{Indicator: "czso.5393", Year: 2025, Rate: 0.0100, Lo: 0.0085, Hi: 0.0115, Shape: 300, PostRate: 30000, Exposure: 1850, K: 5000},
	})
	s := Demografie(Input{Subject: NewSubject("Obec", "Ves"), Obec: me,
		Base: dash.NewTerritory("SO ORP Město", false, base), BaseLabel: "SO ORP Město",
		Model: dash.ModelInfo{Window: 3, Level: 0.9, Prior: "srovnatelné obce"}})
	text := s.Plain()
	for _, want := range []string{
		"Obec Ves měla k 31. 12. 2025 celkem 618 obyvatel",
		"Porodnost je zřetelně vyšší než ve srovnávací skupině (SO ORP Město)",
		"V malé obci",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if s.Charts["fakt-porodnost"] == nil {
		t.Error("no chart for the birth-rate fact")
	}
}
