package service

import (
	"strings"
	"testing"
)

// A provider export with its own headers, units and labels. It is synthetic.
const profileHeader = "Work ID,Work name,Block,Scheme,Basis,Progress %,Trigger %,Estimate (Rs),Cap qty,Measured qty,Covered,Reserved,Rate (Rs),Checked,QC,Scope approved,Register complete,Revision,Agreement,Measurement book,Unit,Watermark"
const profileRow = `KW-900,Culvert repair,BLK-1,PIPE,Running Account,35%,35,"1,50,000.00",100,40,0,0,"150.50",Yes,Accepted,Yes,Yes,1,AGR-9,MB-9,sqm,21/12/2026 10:30`

const profileJSON = `{
 "columns":{"code":"Work ID","name":"Work name","block":"Block","scheme":"Scheme","basis":"Basis","progressBps":"Progress %",
  "triggerBps":"Trigger %","estimatePaise":"Estimate (Rs)","capQty":"Cap qty","measuredQty":"Measured qty","coveredQty":"Covered",
  "reservedQty":"Reserved","ratePaise":"Rate (Rs)","checked":"Checked","qc":"QC","scopeApproved":"Scope approved",
  "registerComplete":"Register complete","revision":"Revision","agreement":"Agreement","bookRef":"Measurement book","unit":"Unit","asOf":"Watermark"},
 "scale":{"progressBps":"percent","triggerBps":"percent","estimatePaise":"rupees","ratePaise":"rupees"},
 "values":{"basis":{"Running Account":"running"},"qc":{"Accepted":"accepted"},
  "checked":{"Yes":"true","No":"false"},"scopeApproved":{"Yes":"true","No":"false"},"registerComplete":{"Yes":"true","No":"false"}},
 "asOf":{"format":"dd/mm/yyyy hh:mm","timezone":"Asia/Kolkata"}
}`

func testProfile(t *testing.T) *importProfile {
	t.Helper()
	spec, err := parseMappingSpec([]byte(profileJSON))
	if err != nil {
		t.Fatal(err)
	}
	return &importProfile{ID: "00000000-0000-4000-8000-000000000001", Spec: spec}
}

func TestProfileMapsProviderExport(t *testing.T) {
	csv := profileHeader + "\n" + profileRow + "\n"
	records := parseRegister([]byte(csv), testProfile(t))
	if len(records) != 1 {
		t.Fatalf("want 1 record, got %d", len(records))
	}
	r := records[0]
	checks := map[string]bool{
		"code":        get(r, "code") == "KW-900",
		"basis":       get(r, "basis") == "running",
		"qc":          get(r, "qc") == "accepted",
		"progressBps": num(r["progressBps"]) == 3500,
		"triggerBps":  num(r["triggerBps"]) == 3500,
		"estimate":    num(r["estimatePaise"]) == 15000000, // 1,50,000.00 rupees
		"rate":        num(r["ratePaise"]) == 15050,        // 150.50 rupees
		"checked":     r["checked"] == true,
		"asOf":        get(r, "asOf") == "2026-12-21T10:30:00+05:30",
	}
	for name, ok := range checks {
		if !ok {
			t.Errorf("%s not mapped as expected: %v", name, r)
		}
	}
}

func TestProfileSpecIsStrict(t *testing.T) {
	bad := []string{
		`{"columns":{"code":"A"},"unknown":1}`,
		`{"columns":{"nope":"A"}}`,
		`{"columns":{"code":"Work","name":"work"}}`,
		`{"scale":{"capQty":"percent"}}`,
		`{"scale":{"progressBps":"rupees"}}`,
		`{"values":{"estimatePaise":{"a":"b"}}}`,
		`{"asOf":{"format":"dd/mm/yyyy hh:mm"}}`,
		`{"asOf":{"format":"dd/mm/yyyy hh:mm","timezone":"Mars/Olympus"}}`,
		`{"asOf":{"format":"yyyy-mm-dd","timezone":"Asia/Kolkata"}}`,
		`{"ignore":[""]}`,
	}
	for _, raw := range bad {
		if _, err := parseMappingSpec([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestProfileRefusesWithoutGuessing(t *testing.T) {
	profile := testProfile(t)
	csv := func(header, row string) []byte { return []byte(header + "\n" + row + "\n") }

	// Three decimals cannot become whole basis points.
	expectsIssue(t, func() { parseRegister(csv(profileHeader, strings.Replace(profileRow, "35%", "35.125%", 1)), profile) })

	// A mapped column that is absent leaves the register field empty, so it reports missing information.
	expectsIssue(t, func() {
		parseRegister(csv(strings.Replace(profileHeader, ",Watermark", "", 1), strings.Replace(profileRow, ",21/12/2026 10:30", "", 1)), profile)
	})

	// An unmapped extra column is refused, because the profile does not say what it means.
	expectsIssue(t, func() { parseRegister(csv(profileHeader+",Old ref", profileRow+",X1"), profile) })

	// The same column becomes acceptable once the profile says to ignore it.
	spec := *profile.Spec
	spec.Ignore = []string{"Old ref"}
	records := parseRegister(csv(profileHeader+",Old ref", profileRow+",X1"), &importProfile{ID: profile.ID, Spec: &spec})
	if len(records) != 1 {
		t.Fatalf("ignored column should not block the record, got %d records", len(records))
	}
}

func TestProfileRejectsBadTimestamp(t *testing.T) {
	profile := testProfile(t)
	bad := strings.Replace(profileRow, "21/12/2026 10:30", "2026-12-21 10:30", 1)
	expectsIssue(t, func() { parseRegister([]byte(profileHeader+"\n"+bad+"\n"), profile) })
}
