package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/core"
)

// readBack opens an .xlsx made by Write and returns each sheet's cells, keyed by sheet file name and
// cell reference, plus every file's raw text.
func readBack(t *testing.T, data []byte) (cells map[string]map[string]string, files map[string]string) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("the file is not a zip: %v", err)
	}
	cells, files = map[string]map[string]string{}, map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(raw)
		// Every part must be well-formed XML.
		d := xml.NewDecoder(bytes.NewReader(raw))
		sheet := map[string]string{}
		var ref, text string
		for {
			tok, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s is not well-formed XML: %v", f.Name, err)
			}
			switch el := tok.(type) {
			case xml.StartElement:
				if el.Name.Local == "c" {
					text = ""
					for _, a := range el.Attr {
						if a.Name.Local == "r" {
							ref = a.Value
						}
					}
				}
			case xml.CharData:
				text += string(el)
			case xml.EndElement:
				if el.Name.Local == "c" {
					sheet[ref] = text
				}
			}
		}
		if strings.HasPrefix(f.Name, "xl/worksheets/") {
			cells[f.Name] = sheet
		}
	}
	return cells, files
}

func TestWriteMakesAWorkbookThatReadsBack(t *testing.T) {
	book := &core.Workbook{Sheets: []core.Sheet{
		{Name: "Contacts", Filter: true, Widths: []int{12, 26}, Rows: [][]any{
			{"ID", "Name", "Count"},
			{"c1", "Ada <Example> & \"Co\"", 3},
			{"c2", "line one\nline two\ttabbed\x00\x07 end", 0},
			{"c3", "", 12},
		}},
		{Name: "About: the/file", Rows: [][]any{{"Made-up export"}}},
	}}
	var buf bytes.Buffer
	if err := Write(&buf, book); err != nil {
		t.Fatal(err)
	}
	cells, files := readBack(t, buf.Bytes())
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml"} {
		if files[name] == "" {
			t.Errorf("the file has no part %s", name)
		}
	}
	s1 := cells["xl/worksheets/sheet1.xml"]
	want := map[string]string{"A1": "ID", "B1": "Name", "C1": "Count", "A2": "c1", "B2": "Ada <Example> & \"Co\"", "C2": "3",
		"A3": "c2", "B3": "line one\nline two\ttabbed end", "C3": "0", "A4": "c3", "C4": "12"}
	for ref, text := range want {
		if s1[ref] != text {
			t.Errorf("cell %s = %q, want %q", ref, s1[ref], text)
		}
	}
	if _, there := s1["B4"]; there {
		t.Error("an empty cell was written")
	}
	sheet := files["xl/worksheets/sheet1.xml"]
	for _, piece := range []string{`<autoFilter ref="A1:C4"/>`, `<col min="2" max="2" width="26" customWidth="1"/>`, `<dimension ref="A1:C4"/>`, `<c r="C2"><v>3</v></c>`} {
		if !strings.Contains(sheet, piece) {
			t.Errorf("sheet 1 lacks %s", piece)
		}
	}
	if strings.Contains(files["xl/worksheets/sheet2.xml"], "autoFilter") {
		t.Error("the About sheet has filter buttons")
	}
	if !strings.Contains(files["xl/workbook.xml"], `name="About  the file"`) {
		t.Errorf("a sheet name with characters a spreadsheet refuses was not tidied: %s", files["xl/workbook.xml"])
	}
}

func TestColumnLetters(t *testing.T) {
	for i, want := range map[int]string{0: "A", 24: "Y", 25: "Z", 26: "AA", 51: "AZ", 52: "BA", 701: "ZZ", 702: "AAA"} {
		if got := column(i); got != want {
			t.Errorf("column(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestWriteRefusesWhatItCannotWrite(t *testing.T) {
	if err := Write(io.Discard, &core.Workbook{}); err == nil {
		t.Error("a workbook with no sheets was written")
	}
	bad := &core.Workbook{Sheets: []core.Sheet{{Name: "X", Rows: [][]any{{1.5}}}}}
	if err := Write(io.Discard, bad); err == nil {
		t.Error("a cell that is neither text nor a whole number was written")
	}
}
