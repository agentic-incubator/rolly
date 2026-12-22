// Package export writes rolly's Excel file. The format is a zip of small XML files; rolly writes them
// itself with the standard library, so nothing is fetched from the internet to make an export (the
// page it replaces loaded a spreadsheet library from a CDN).
package export

import (
	"archive/zip"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/agentic-incubator/rolly/internal/core"
)

// MimeType is what a browser should be told the file is.
const MimeType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Write writes the workbook to w as an .xlsx file.
func Write(w io.Writer, book *core.Workbook) error {
	if len(book.Sheets) == 0 {
		return fmt.Errorf("the export has no sheets")
	}
	z := zip.NewWriter(w)
	add := func(name, body string) error {
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, body)
		return err
	}
	const head = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	var types, sheets, rels strings.Builder
	for i, sh := range book.Sheets {
		n := strconv.Itoa(i + 1)
		types.WriteString(`<Override PartName="/xl/worksheets/sheet` + n + `.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`)
		sheets.WriteString(`<sheet name="` + escape(sheetName(sh.Name)) + `" sheetId="` + n + `" r:id="rId` + n + `"/>`)
		rels.WriteString(`<Relationship Id="rId` + n + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet` + n + `.xml"/>`)
	}
	styleID := strconv.Itoa(len(book.Sheets) + 1)
	files := []struct{ name, body string }{
		{"[Content_Types].xml", head + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` + types.String() + `</Types>`},
		{"_rels/.rels", head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", head + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets>` + sheets.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() +
			`<Relationship Id="rId` + styleID + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", head + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
			`<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
			`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
			`<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs></styleSheet>`},
	}
	for _, f := range files {
		if err := add(f.name, f.body); err != nil {
			return err
		}
	}
	for i, sh := range book.Sheets {
		f, err := z.Create("xl/worksheets/sheet" + strconv.Itoa(i+1) + ".xml")
		if err != nil {
			return err
		}
		if err := writeSheet(f, head, sh); err != nil {
			return err
		}
	}
	return z.Close()
}

func writeSheet(w io.Writer, head string, sh core.Sheet) error {
	var b strings.Builder
	cols := 0
	for _, row := range sh.Rows {
		cols = max(cols, len(row))
	}
	last := "A1"
	if len(sh.Rows) > 0 && cols > 0 {
		last = column(cols-1) + strconv.Itoa(len(sh.Rows))
	}
	b.WriteString(head + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:` + last + `"/>`)
	if len(sh.Widths) > 0 {
		b.WriteString(`<cols>`)
		for i, width := range sh.Widths {
			n := strconv.Itoa(i + 1)
			b.WriteString(`<col min="` + n + `" max="` + n + `" width="` + strconv.Itoa(width) + `" customWidth="1"/>`)
		}
		b.WriteString(`</cols>`)
	}
	b.WriteString(`<sheetData>`)
	for r, row := range sh.Rows {
		rn := strconv.Itoa(r + 1)
		b.WriteString(`<row r="` + rn + `">`)
		for c, v := range row {
			ref := column(c) + rn
			switch v := v.(type) {
			case int:
				b.WriteString(`<c r="` + ref + `"><v>` + strconv.Itoa(v) + `</v></c>`)
			case string:
				if v != "" { // an empty cell is left out, as a spreadsheet app would
					b.WriteString(`<c r="` + ref + `" t="inlineStr"><is><t xml:space="preserve">` + escape(v) + `</t></is></c>`)
				}
			default:
				return fmt.Errorf("the sheet %q holds a cell that is neither text nor a whole number: %T", sh.Name, v)
			}
		}
		b.WriteString(`</row>`)
		if b.Len() > 1<<20 {
			if _, err := io.WriteString(w, b.String()); err != nil {
				return err
			}
			b.Reset()
		}
	}
	b.WriteString(`</sheetData>`)
	if sh.Filter && len(sh.Rows) > 0 && cols > 0 {
		b.WriteString(`<autoFilter ref="A1:` + last + `"/>`)
	}
	b.WriteString(`</worksheet>`)
	_, err := io.WriteString(w, b.String())
	return err
}

// column turns a column number (0 is the first) into its letters: A, B, ..., Z, AA.
func column(i int) string {
	s := ""
	for i >= 0 {
		s = string(rune('A'+i%26)) + s
		i = i/26 - 1
	}
	return s
}

// escape makes text safe inside XML. Characters XML does not allow at all (most control characters)
// are dropped, because a file holding one will not open.
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t', r == '\n', r == '\r':
			b.WriteRune(r)
		case r < 0x20, r == 0xfffe, r == 0xffff:
			// dropped
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sheetName makes a name a spreadsheet app accepts: at most 31 characters, none of \ / ? * [ ] :
func sheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/?*[]:`, r) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	if strings.TrimSpace(s) == "" {
		return "Sheet"
	}
	return s
}
