package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"strings"
	"time"
)

// Doc is the article of a dashboard as a document: Word (Docx) or PDF (PDF), with each
// chart under its paragraph.
type Doc struct {
	Title    string   // "Drozdov: demografie"
	Lines    []string // small lines under the title: facts, the values shown, the comparison
	Sections []Section
	Notes    string // caveats that belong to no chart, after the text
	Glossary []Term // "Jak to měříme", at the end
	Footer   string // source and address
}

// Section is a paragraph of the article, in blocks: sentences, then their charts (PNG) and
// the caveats about them.
type Section struct {
	Heading string
	Blocks  []Block
}

// Block of a section; a block of the charts at the end has no text.
type Block struct {
	Text     string
	Images   [][]byte
	Captions []string // under each image: its data note ("" = none); parallel to Images
	Notes    string
}

// caption of image i of the block ("" = none).
func (b Block) caption(i int) string {
	if i < len(b.Captions) {
		return b.Captions[i]
	}
	return ""
}

// Term of the glossary.
type Term struct{ Term, Text string }

// pngSize: pixel size of a PNG (0, 0 if it is not one).
func pngSize(b []byte) (int, int) {
	c, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || format != "png" {
		return 0, 0
	}
	return c.Width, c.Height
}

// ---------------------------------------------------------------- Word

const (
	emuPerCm   = 360000
	docxTextCm = 17.0 // A4 minus 2 cm margins
)

// Docx writes the document as a Word file (OOXML, written by hand: text, headings and pictures).
func (d Doc) Docx(w io.Writer) error {
	var body strings.Builder
	var rels []string
	var media [][]byte
	para := func(style, text string, run string) {
		body.WriteString("<w:p>")
		if style != "" {
			fmt.Fprintf(&body, `<w:pPr><w:pStyle w:val="%s"/></w:pPr>`, style)
		}
		fmt.Fprintf(&body, `<w:r>%s<w:t xml:space="preserve">%s</w:t></w:r></w:p>`, run, esc(text))
	}
	para("Title", d.Title, "")
	for _, l := range d.Lines {
		para("Small", l, "")
	}
	for _, s := range d.Sections {
		para("Heading1", s.Heading, "")
		for _, b := range s.Blocks {
			if b.Text != "" {
				para("", b.Text, "")
			}
			for i, img := range b.Images {
				pw, ph := pngSize(img)
				if pw == 0 || ph == 0 {
					continue
				}
				media = append(media, img)
				n := len(media)
				id := fmt.Sprintf("rIdImg%d", n)
				rels = append(rels, fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/graf%d.png"/>`, id, n))
				cx := int(docxTextCm * emuPerCm)
				cy := cx * ph / pw
				fmt.Fprintf(&body, `<w:p><w:pPr><w:pStyle w:val="Chart"/></w:pPr><w:r><w:drawing>`+
					`<wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%[1]d" cy="%[2]d"/><wp:docPr id="%[3]d" name="Graf %[3]d"/>`+
					`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>`+
					`<pic:nvPicPr><pic:cNvPr id="%[3]d" name="graf%[3]d.png"/><pic:cNvPicPr/></pic:nvPicPr>`+
					`<pic:blipFill><a:blip r:embed="%[4]s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
					`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[1]d" cy="%[2]d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>`+
					`</pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`, cx, cy, n, id)
				if c := b.caption(i); c != "" {
					para("Caption", c, "")
				}
			}
			if b.Notes != "" {
				para("Note", b.Notes, "")
			}
		}
	}
	if d.Notes != "" {
		para("Note", d.Notes, "")
	}
	if len(d.Glossary) > 0 {
		para("Heading1", "Jak to měříme", "")
		for _, t := range d.Glossary {
			fmt.Fprintf(&body, `<w:p><w:pPr><w:keepNext/><w:spacing w:before="160" w:after="40"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, esc(t.Term))
			for _, s := range strings.Split(t.Text, "\n\n") {
				para("Normal", s, "")
			}
		}
	}
	if d.Footer != "" {
		para("Small", d.Footer, "")
	}

	z, now := zip.NewWriter(w), time.Now()
	files := []struct{ name, body string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Default Extension="png" ContentType="image/png"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>
</Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>
</Relationships>`},
		{"docProps/core.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:title>` + esc(d.Title) + `</dc:title><dc:creator>Obce v kostce</dc:creator><dc:language>cs-CZ</dc:language>
</cp:coreProperties>`},
		{"word/_rels/document.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
` + strings.Join(rels, "\n") + `
</Relationships>`},
		{"word/styles.xml", docxStyles},
		{"word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
 xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">
<w:body>` + body.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/>` +
			`<w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr>` +
			`</w:body></w:document>`},
	}
	for _, f := range files {
		fw, err := z.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, f.body); err != nil {
			return err
		}
	}
	for i, m := range media {
		// deflated: LibreOffice refuses stored entries with a data descriptor
		fw, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("word/media/graf%d.png", i+1), Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		if _, err := fw.Write(m); err != nil {
			return err
		}
	}
	return z.Close()
}

const docxStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:docDefaults>
 <w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:cs="Calibri"/><w:sz w:val="22"/><w:lang w:val="cs-CZ"/></w:rPr></w:rPrDefault>
 <w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="300" w:lineRule="auto"/></w:pPr></w:pPrDefault>
</w:docDefaults>
<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/>
 <w:pPr><w:spacing w:after="80"/></w:pPr><w:rPr><w:b/><w:sz w:val="40"/></w:rPr></w:style>
<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/>
 <w:pPr><w:keepNext/><w:spacing w:before="360" w:after="80"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="28"/></w:rPr></w:style>
<w:style w:type="paragraph" w:styleId="Small"><w:name w:val="Small"/><w:basedOn w:val="Normal"/>
 <w:pPr><w:spacing w:after="40"/></w:pPr><w:rPr><w:color w:val="666666"/><w:sz w:val="18"/></w:rPr></w:style>
<w:style w:type="paragraph" w:styleId="Note"><w:name w:val="Note"/><w:basedOn w:val="Normal"/>
 <w:rPr><w:i/><w:color w:val="666666"/><w:sz w:val="20"/></w:rPr></w:style>
<w:style w:type="paragraph" w:styleId="Chart"><w:name w:val="Chart"/><w:basedOn w:val="Normal"/>
 <w:pPr><w:keepLines/><w:spacing w:before="120" w:after="240" w:line="240" w:lineRule="auto"/></w:pPr></w:style>
<w:style w:type="paragraph" w:styleId="Caption"><w:name w:val="caption"/><w:basedOn w:val="Normal"/>
 <w:pPr><w:spacing w:before="0" w:after="240" w:line="240" w:lineRule="auto"/></w:pPr><w:rPr><w:color w:val="666666"/><w:sz w:val="17"/></w:rPr></w:style>
</w:styles>`

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}
