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
		return parseRegister(data)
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
		if !bytes.Equal(expected, bytesOf(parseRegister(data))) {
			t.Errorf("different %s projection", formatOf(data))
		}
	}
	row["ratePaise"] = 125000
	expectsIssue(t, func() { parseRegister(bytesOf(row)) })
	delete(row, "ratePaise")
	row["rateRupees"] = "0.001"
	expectsIssue(t, func() { parseRegister(bytesOf(row)) })
}

func TestMalformedRegisters(t *testing.T) {
	for _, invalid := range []string{
		`[{"code":"one","code":"two"}]`, `[{"code":{}}]`, `[]`, `[{}]{}`,
		`<works><work><code>one</code><code>two</code></work></works>`,
		`<works><work><code>bad</work></works>`,
		`<!DOCTYPE work><works><work/></works>`, `PK`,
	} {
		expectsIssue(t, func() { parseRegister([]byte(invalid)) })
	}
	var raw bytes.Buffer
	w := zip.NewWriter(&raw)
	sheet, err := w.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(sheet, `<worksheet><sheetData><row><c r="A1"><f>1+1</f><v>2</v></c></row></sheetData></worksheet>`)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	expectsIssue(t, func() { workbook(raw.Bytes()) })
}
