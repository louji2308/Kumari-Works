package service

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestRegisterFormats(t *testing.T) {
	read := func(ext string) []M {
		t.Helper()
		data, err := os.ReadFile("../../examples/works." + ext)
		if err != nil {
			t.Fatal(err)
		}
		return parseRegister(data, nil)
	}
	csv := read("csv")
	if !bytes.Equal(bytesOf(csv), bytesOf(read("xlsx"))) {
		t.Fatal("spreadsheet projection differs from CSV")
	}
	row := csv[0]
	expected := bytesOf([]M{row})
	var xml strings.Builder
	xml.WriteString("<works><work>")
	for key, value := range row {
		if n, ok := value.(float64); ok {
			value = int(n)
		}
		fmt.Fprintf(&xml, "<%s>%v</%s>", key, value, key)
	}
	xml.WriteString("</work></works>")
	delete(row, "progressBps")
	delete(row, "ratePaise")
	row["progress_percent"] = 80
	row["rateRupees"] = "1250.00"
	for _, data := range [][]byte{[]byte(xml.String()), bytesOf(row), bytesOf([]M{row})} {
		if !bytes.Equal(expected, bytesOf(parseRegister(data, nil))) {
			t.Errorf("different %s projection", formatOf(data))
		}
	}
	row["ratePaise"] = 125000
	expectsIssue(t, func() { parseRegister(bytesOf(row), nil) })
	delete(row, "ratePaise")
	row["rateRupees"] = "0.001"
	expectsIssue(t, func() { parseRegister(bytesOf(row), nil) })
}

func TestMalformedRegisters(t *testing.T) {
	for _, invalid := range []string{
		`[{"code":"one","code":"two"}]`, `[{"code":{}}]`, `[]`, `[{}]{}`,
		`<works><work><code>one</code><code>two</code></work></works>`,
		`<works><work><code>bad</work></works>`,
		`<!DOCTYPE work><works><work/></works>`, `PK`,
	} {
		expectsIssue(t, func() { parseRegister([]byte(invalid), nil) })
	}
	for _, cells := range []string{
		`<c r="A1"><f>1+1</f><v>2</v></c>`,
		`<c r="A1"/><c r="A1"><v>2</v></c>`,
	} {
		var raw bytes.Buffer
		w := zip.NewWriter(&raw)
		sheet, err := w.Create("xl/worksheets/sheet1.xml")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(sheet, `<worksheet><sheetData><row>%s</row></sheetData></worksheet>`, cells)
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		expectsIssue(t, func() { workbook(raw.Bytes()) })
	}
}

func TestShortCSVRowReportsMissingField(t *testing.T) {
	data, err := os.ReadFile("../../examples/works.csv")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	short := lines[1][:strings.LastIndex(lines[1], ",")]
	rows := readRows([]byte(lines[0]+"\n"+short), "csv")
	var issues []M
	inspect(&issues, 1, func() { canonical(rows[0]) })
	if len(issues) != 1 || issues[0]["code"] != "INCOMPLETE" || issues[0]["column"] != "asOf" || issues[0]["row"] != 1 {
		t.Fatalf("expected missing asOf on record 1, got %v", issues)
	}
}
