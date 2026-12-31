package service

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

var importMIME = map[string]string{
	"text/csv":         "csv",
	"application/json": "normalized_json",
	"application/xml":  "xml",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "xlsx",
}

// RegisterRow is the common snapshot after decoding transport-specific types.
// Quantities keep their exact decimal spelling for existing snapshot fingerprints.
type RegisterRow struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Block     string `json:"block"`
	Scheme    string `json:"scheme"`
	Basis     string `json:"basis"`
	Progress  int    `json:"progressBps"`
	Trigger   int    `json:"triggerBps"`
	Estimate  int    `json:"estimatePaise"`
	Cap       string `json:"capQty"`
	Measured  string `json:"measuredQty"`
	Covered   string `json:"coveredQty"`
	Reserved  string `json:"reservedQty"`
	Rate      int    `json:"ratePaise"`
	Checked   bool   `json:"checked"`
	QC        string `json:"qc"`
	Approved  bool   `json:"scopeApproved"`
	Complete  bool   `json:"registerComplete"`
	Revision  int    `json:"revision"`
	Agreement string `json:"agreement"`
	Book      string `json:"bookRef"`
	Unit      string `json:"unit"`
	AsOf      string `json:"asOf"`
}

type fields map[string]string

// maxProviderColumns bounds a provider export. Unmapped columns still fail canonical validation unless an
// input profile ignores them. Workbooks read literal cells A to V only.
const maxProviderColumns = 64

// Unit conversion requires an explicit header. Never guess a scale from a value.
var aliases = func() map[string]string {
	m := map[string]string{"workcode": "code", "workname": "name", "measurementbook": "bookRef", "agreementref": "agreement"}
	for _, key := range strings.Split(cols, ",") {
		m[strings.ToLower(key)] = key
	}
	return m
}()
var scaled = map[string]string{"progresspercent": "progressBps", "triggerpercent": "triggerBps", "estimaterupees": "estimatePaise", "raterupees": "ratePaise"}

func canonical(row fields) M {
	values := fields{}
	for key, value := range row {
		name := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(key), "_", ""), " ", ""))
		target := aliases[name]
		value = strings.TrimSpace(value)
		input(len(value) <= 250 && !strings.ContainsRune(value, 0), "Invalid or oversized cell")
		if unit, ok := scaled[name]; ok {
			target = unit
			if value != "" {
				amount := d(value).Mul(decimal.NewFromInt(100))
				input(amount.Equal(amount.Truncate(0)), "Use at most two decimal places for percentages or rupees")
				value = amount.String()
			}
		}
		input(target != "", "Unknown field. Use the register template")
		_, duplicate := values[target]
		input(!duplicate, "Duplicate field "+target)
		values[target] = value
	}
	for _, key := range strings.Split(cols, ",") {
		if values[key] == "" {
			fail(422, "INCOMPLETE", "Missing "+key)
		}
	}
	integer := func(key string) int {
		n, err := strconv.Atoi(values[key])
		input(err == nil && n >= 0 && n <= 9007199254740991, "Invalid integer for "+key)
		return n
	}
	flag := func(key string) bool {
		v := strings.ToLower(values[key])
		input(v == "true" || v == "false", "Use true or false for "+key)
		return v == "true"
	}
	record := RegisterRow{
		Code: values["code"], Name: values["name"], Block: values["block"], Scheme: values["scheme"], Basis: values["basis"],
		Progress: integer("progressBps"), Trigger: integer("triggerBps"), Estimate: integer("estimatePaise"),
		Cap: values["capQty"], Measured: values["measuredQty"], Covered: values["coveredQty"], Reserved: values["reservedQty"],
		Rate: integer("ratePaise"), Checked: flag("checked"), QC: values["qc"], Approved: flag("scopeApproved"), Complete: flag("registerComplete"),
		Revision: integer("revision"), Agreement: values["agreement"], Book: values["bookRef"], Unit: values["unit"], AsOf: values["asOf"],
	}
	input(has([]string{"running", "single", "monthly", "service", "retention", "advance", "milestone"}, record.Basis), "Unknown basis")
	input(has([]string{"accepted", "missing", "rejected", "not_required"}, record.QC), "Unknown QC state")
	input(record.Trigger <= 10000 && record.Progress <= 10000 && record.Rate > 0 && record.Revision > 0, "Invalid progress, rate or revision")
	measured := d(record.Measured)
	used := d(record.Covered).Add(d(record.Reserved))
	input(d(record.Cap).IsPositive() && used.LessThanOrEqual(measured), "Prior scope exceeds measured quantity")
	gross(measured, record.Rate)
	gross(measured.Sub(used), record.Rate)
	if record.AsOf != "TEST_NOW" {
		_, err := time.Parse(time.RFC3339, record.AsOf)
		input(err == nil, "Invalid asOf")
	}
	return normalized(record).(M)
}

func formatOf(raw []byte) string {
	data := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return "xlsx"
	case len(data) > 0 && (data[0] == '[' || data[0] == '{'):
		return "normalized_json"
	case len(data) > 0 && data[0] == '<':
		return "xml"
	default:
		return "csv"
	}
}

func readRows(raw []byte, format string) []fields {
	input(len(raw) > 0 && len(raw) <= 8<<20, "Provide up to 8 MiB")
	input(formatOf(raw) == format, "File contents do not match the declared format")
	if format != "xlsx" {
		input(utf8.Valid(raw), "Use UTF-8 text")
		raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	}
	var rows []fields
	switch format {
	case "normalized_json":
		rows = jsonRows(raw)
	case "xml":
		rows = xmlRows(raw)
	case "xlsx":
		rows = tableRows(workbook(raw))
	case "csv":
		r := csv.NewReader(bytes.NewReader(raw))
		r.TrimLeadingSpace = true
		// Leave absent trailing fields empty so the preview can identify them.
		r.FieldsPerRecord = -1
		var table [][]string
		for {
			row, err := r.Read()
			if err == io.EOF {
				break
			}
			var syntax *csv.ParseError
			if errors.As(err, &syntax) {
				fail(422, "INVALID", "Row "+strconv.Itoa(syntax.Line)+": malformed CSV")
			}
			input(err == nil && len(row) <= maxProviderColumns && len(table) < 1001, "Check CSV dimensions and quoting")
			table = append(table, row)
		}
		rows = tableRows(table)
	}
	input(len(rows) > 0 && len(rows) <= 1000, "Provide 1 to 1000 works")
	return rows
}

func tableRows(table [][]string) []fields {
	input(len(table) > 1 && len(table[0]) <= maxProviderColumns, "Provide a register header and data")
	rows := make([]fields, 0, len(table)-1)
	for _, values := range table[1:] {
		input(len(values) <= len(table[0]), "More fields than the register header")
		row := fields{}
		for i, key := range table[0] {
			_, duplicate := row[key]
			input(!duplicate, "Duplicate column in header")
			row[key] = ""
			if i < len(values) {
				row[key] = values[i]
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// Read individual JSON tokens to preserve decimal precision and reject duplicate keys.
func jsonRows(raw []byte) []fields {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	next := func() any { v, err := decoder.Token(); input(err == nil, "Malformed JSON"); return v }
	first := next()
	isList := first == json.Delim('[')
	var rows []fields
	for !isList || decoder.More() {
		if isList {
			first = next()
		}
		input(first == json.Delim('{') && len(rows) < 1000, "Expected an object or array of work objects")
		row := fields{}
		for decoder.More() {
			key, ok := next().(string)
			_, duplicate := row[key]
			input(ok && !duplicate && len(row) < maxProviderColumns, "Check JSON field names")
			value := next()
			_, nested := value.(json.Delim)
			input(!nested, "Expected flat JSON work records")
			if value == nil {
				value = ""
			}
			row[key] = fmt.Sprint(value)
		}
		input(next() == json.Delim('}'), "Unclosed JSON object")
		rows = append(rows, row)
		if !isList {
			break
		}
	}
	if isList {
		input(next() == json.Delim(']'), "Unclosed array")
	}
	_, err := decoder.Token()
	input(err == io.EOF, "Trailing JSON data")
	return rows
}

func xmlRows(raw []byte) []fields {
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	var rows []fields
	var row fields
	var key string
	depth := 0
	root := false
	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		input(err == nil, "Malformed XML")
		switch v := tok.(type) {
		case xml.StartElement:
			input(len(v.Attr) == 0, "Use XML elements without attributes")
			switch depth {
			case 0:
				input(!root && v.Name.Local == "works", "Expected <works>")
				root = true
			case 1:
				input(v.Name.Local == "work" && len(rows) < 1000, "Expected <work>")
				row = fields{}
			case 2:
				key = v.Name.Local
				_, duplicate := row[key]
				input(!duplicate && len(row) < maxProviderColumns, "Check XML field names")
				row[key] = ""
			default:
				input(false, "Expected flat work elements")
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 1 {
				rows = append(rows, row)
			}
		case xml.CharData:
			if depth == 3 {
				input(len(row[key])+len(v) <= 250, "Oversized field")
				row[key] += string(v)
			} else {
				input(len(bytes.TrimSpace(v)) == 0, "Unexpected XML text")
			}
		case xml.Directive:
			input(false, "XML directives are unsupported")
		}
	}
	return rows
}

// Decode one bounded sheet of literals. No macros, formulas, links or file extraction.
func workbook(raw []byte) [][]string {
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	input(err == nil && len(z.File) <= 200, "Invalid or oversized workbook")
	var total uint64
	files := map[string]*zip.File{}
	for _, f := range z.File {
		name := strings.ToLower(f.Name)
		input(files[name] == nil && !strings.Contains(name, "vba") && !strings.Contains(name, "externallinks"), "Remove macros, duplicate parts and external links")
		if strings.HasPrefix(name, "xl/worksheets/") && strings.HasSuffix(name, ".xml") {
			input(name == "xl/worksheets/sheet1.xml", "Use one worksheet")
		}
		input(f.UncompressedSize64 <= 24<<20-total, "Workbook expands beyond 24 MiB")
		total += f.UncompressedSize64
		files[name] = f
	}
	read := func(name string) []byte {
		f := files[name]
		input(f != nil, "Missing workbook part")
		r, err := f.Open()
		input(err == nil, "Cannot open worksheet")
		defer r.Close()
		data, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		input(err == nil, "Invalid workbook part")
		return data
	}
	var shared struct {
		Strings []string `xml:"si>t"`
	}
	if files["xl/sharedstrings.xml"] != nil {
		input(xml.Unmarshal(read("xl/sharedstrings.xml"), &shared) == nil, "Invalid workbook text table")
	}
	type cell struct {
		Ref     string  `xml:"r,attr"`
		Kind    string  `xml:"t,attr"`
		Formula *string `xml:"f"`
		Value   string  `xml:"v"`
		Inline  string  `xml:"is>t"`
	}
	decoder := xml.NewDecoder(bytes.NewReader(read("xl/worksheets/sheet1.xml")))
	var table [][]string
	var elements []string
	var seen [22]bool
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		input(err == nil, "Invalid workbook XML")
		switch element := token.(type) {
		case xml.StartElement:
			elements = append(elements, element.Name.Local)
			switch strings.Join(elements, "/") {
			case "worksheet", "worksheet/sheetData":
			case "worksheet/sheetData/row":
				input(len(table) < 1001, "Worksheet exceeds 1,000 works")
				table = append(table, make([]string, 22))
				seen = [22]bool{}
			case "worksheet/sheetData/row/c":
				var c cell
				input(decoder.DecodeElement(&c, &element) == nil, "Invalid workbook cell")
				elements = elements[:len(elements)-1]
				input(c.Formula == nil && len(c.Ref) > 1 && c.Ref[0] >= 'A' && c.Ref[0] <= 'V' && c.Ref[1:] == strconv.Itoa(len(table)), "Use consecutive rows and literal cells A through V")
				col := int(c.Ref[0] - 'A')
				input(!seen[col], "Duplicate workbook cell")
				seen[col] = true
				values := table[len(table)-1]
				switch c.Kind {
				case "s":
					n, err := strconv.Atoi(c.Value)
					input(err == nil && n >= 0 && n < len(shared.Strings), "Unknown workbook text reference")
					values[col] = shared.Strings[n]
				case "inlineStr":
					values[col] = c.Inline
				case "b":
					input(c.Value == "0" || c.Value == "1", "Invalid boolean cell")
					values[col] = strconv.FormatBool(c.Value == "1")
				case "", "n":
					values[col] = c.Value
				default:
					input(false, "Use plain text, numbers and booleans only")
				}
			default:
				input(decoder.Skip() == nil, "Invalid workbook XML")
				elements = elements[:len(elements)-1]
			}
		case xml.EndElement:
			elements = elements[:len(elements)-1]
		}
	}
	return table
}
