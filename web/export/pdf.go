package export

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"strings"

	"github.com/go-pdf/fpdf"
)

// Lato (SIL Open Font License 1.1): the PDF's font, with every Czech letter and the minus,
// per mille and quotes the text uses.
var (
	//go:embed fonts/Lato-Regular.ttf
	latoRegular []byte
	//go:embed fonts/Lato-Bold.ttf
	latoBold []byte
)

// PDF writes the document as an A4 PDF.
func (d Doc) PDF(w io.Writer) error {
	const margin, lh = 20.0, 5.6 // mm; line height of the text
	p := fpdf.New("P", "mm", "A4", "")
	p.SetMargins(margin, margin, margin)
	p.SetAutoPageBreak(true, margin)
	p.AddUTF8FontFromBytes("lato", "", latoRegular)
	p.AddUTF8FontFromBytes("lato", "B", latoBold)
	p.SetTitle(d.Title, true)
	p.SetCreator("Obce v kostce", true)
	p.AliasNbPages("")
	p.SetFooterFunc(func() {
		p.SetY(-12)
		p.SetFont("lato", "", 8)
		p.SetTextColor(102, 102, 102)
		p.CellFormat(0, 4, fmt.Sprintf("%s · %d/{nb}", d.Title, p.PageNo()), "", 0, "R", false, 0, "")
	})
	p.AddPage()
	pageW, pageH := p.GetPageSize()
	textW := pageW - 2*margin

	text := func(size float64, style string, gray int, h float64, s string) {
		p.SetFont("lato", style, size)
		p.SetTextColor(gray, gray, gray)
		p.MultiCell(0, h, s, "", "L", false)
	}
	text(18, "B", 0, 9, d.Title)
	p.Ln(1)
	for _, l := range d.Lines {
		text(8.5, "", 102, 4.2, l)
	}
	for i, s := range d.Sections {
		p.Ln(6)
		if p.GetY() > pageH-margin-30 { // a heading at the foot of a page goes to the next
			p.AddPage()
		}
		text(13, "B", 0, 7, s.Heading)
		p.Ln(1)
		for j, b := range s.Blocks {
			if j > 0 {
				p.Ln(3)
			}
			if b.Text != "" {
				text(10.5, "", 34, lh, b.Text)
			}
			for k, img := range b.Images {
				caption := b.caption(k)
				pw, ph := pngSize(img)
				if pw == 0 || ph == 0 {
					continue
				}
				h := textW * float64(ph) / float64(pw)
				p.Ln(3)
				if p.GetY()+h > pageH-margin {
					p.AddPage()
				}
				name := fmt.Sprintf("graf-%d-%d-%d", i, j, k)
				p.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(img))
				p.ImageOptions(name, margin, p.GetY(), textW, h, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
				p.SetY(p.GetY() + h)
				if caption != "" {
					p.Ln(1)
					text(8, "", 102, 3.8, caption)
				}
			}
			if b.Notes != "" {
				p.Ln(1)
				text(9, "", 102, 4.6, b.Notes)
			}
		}
	}
	if d.Notes != "" {
		p.Ln(6)
		text(9.5, "", 102, 5, d.Notes)
	}
	if len(d.Glossary) > 0 {
		p.Ln(6)
		text(13, "B", 0, 7, "Jak to měříme")
		p.Ln(1)
		for _, t := range d.Glossary {
			text(9.5, "B", 0, 5, t.Term)
			for _, s := range strings.Split(t.Text, "\n\n") {
				text(9.5, "", 34, 5, s)
				p.Ln(1.5)
			}
			p.Ln(1)
		}
	}
	if d.Footer != "" {
		p.Ln(4)
		text(8.5, "", 102, 4.2, d.Footer)
	}
	if err := p.Error(); err != nil {
		return err
	}
	return p.Output(w)
}
