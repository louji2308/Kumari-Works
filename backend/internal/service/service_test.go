package service

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func expectsIssue(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if _, ok := r.(issue); !ok {
			t.Fatalf("expected validation issue, got %v", r)
		}
	}()
	f()
}
func TestQuantities(t *testing.T) {
	for _, test := range []struct {
		qty        string
		rate, want int
	}{{"300", 125000, 37500000}, {"0.25", 400, 100}, {"800.000000", 1, 800}} {
		if gross(d(test.qty), test.rate) != test.want {
			t.Fatal(test.qty)
		}
	}
	for _, bad := range []string{"NaN", "-1", "0.0000001", "1000000000000"} {
		expectsIssue(t, func() { d(bad) })
	}
	expectsIssue(t, func() { gross(d("0.001"), 1) })
}
func TestRejectSnapshot(t *testing.T) {
	raw, e := os.ReadFile("../../examples/works.csv")
	if e != nil {
		t.Fatal(e)
	}
	if len(parseRegister(raw, nil)) != 8 {
		t.Fatal("fixture")
	}
	for _, s := range []string{strings.Replace(string(raw), "KW-002", "KW-001", 1), strings.Replace(string(raw), ",800,500,", ",400,500,", 1), strings.Replace(string(raw), ",10000,", ",10001,", 1), "wrong,columns\n1,2"} {
		expectsIssue(t, func() { parseRegister([]byte(s), nil) })
	}
}

// expectsDetail checks the exact message of a rejected register snapshot. The message names the row and never echoes its contents.
func expectsDetail(t *testing.T, raw []byte, want string) {
	t.Helper()
	defer func() {
		r := recover()
		if is, ok := r.(issue); !ok || is.detail != want || strings.Contains(is.detail, "Canal bund") || strings.Contains(is.detail, "KW-001") {
			t.Fatalf("got %v, want detail %q", r, want)
		}
	}()
	parseRegister(raw, nil)
}
func TestRejectedRowIsNamed(t *testing.T) {
	raw, e := os.ReadFile("../../examples/works.csv")
	if e != nil {
		t.Fatal(e)
	}
	// Line numbers in the file: 1 header, 2 KW-001 ... 5 KW-004 ("Canal bund").
	edit := func(n int, from, to string) []byte {
		lines := strings.Split(string(raw), "\n")
		if !strings.Contains(lines[n-1], from) {
			t.Fatalf("fixture line %d changed", n)
		}
		lines[n-1] = strings.Replace(lines[n-1], from, to, 1)
		return []byte(strings.Join(lines, "\n"))
	}
	// 160.25 m at 1 paisa per metre is not whole paise.
	expectsDetail(t, edit(5, ",160,0,0,90000,", ",160.25,0,0,1,"), "Row 5: Amount needs review for precision or range")
	// Duplicate work codes are rejected without echoing the code.
	expectsDetail(t, edit(3, "KW-002,", "KW-001,"), "Row 3: Duplicate work code")
	// A short record reports the first missing field at its CSV line (FieldsPerRecord = -1 preserves incomplete staging).
	lines := strings.Split(string(raw), "\n")
	lines[3] = "KW-003,short"
	expectsDetail(t, []byte(strings.Join(lines, "\n")), "Row 4: Missing block")
	// A syntax/quoting error is reported as malformed CSV at its own line.
	malformed := strings.Split(string(raw), "\n")
	malformed[3] = "KW-003,\"bad\"trailing"
	expectsDetail(t, []byte(strings.Join(malformed, "\n")), "Row 4: malformed CSV")
}
func TestRevision(t *testing.T) {
	a := func(s string) M { return M{"lines": []M{{"qty": s, "lotId": "A"}}} }
	if !sameScope(a("100"), a("100.000000")) || sameScope(a("100"), a("10")) {
		t.Fatal("scope comparison")
	}
}
func TestRouteProfiles(t *testing.T) {
	for _, mode := range []string{"test", "pilot"} {
		a := &App{Mode: mode}
		handler := a.Handler()
		// Synthetic commands exist only in test. Officer writes, including connector administration, are mounted in both modes.
		for _, path := range []string{"test/clock", "test/events", "test/batch"} {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			// Dummy calls lack valid input. Route availability is the property under test.
			hidden := w.Code == 404 || w.Code == 405
			if hidden != (mode == "pilot") || (!hidden && w.Code != 422) {
				t.Fatalf("%s %s got %d", mode, path, w.Code)
			}
		}
		for _, path := range []string{"claims", "claims/123/approve", "measurements", "rules", "assignments", "calendars", "connectors"} {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 422 {
				t.Fatalf("%s %s got %d", mode, path, w.Code)
			}
		}
	}
}
func TestCalendar(t *testing.T) {
	start, _ := time.Parse(time.RFC3339, "2026-12-25T16:30:00+05:30")
	cal := M{"weekdays": []int{1, 2, 3, 4, 5}, "opens": "09:00", "closes": "17:00", "holidays": []string{"2026-12-28"}}
	due := workingDue(start, 90, cal)
	if due.Format(time.RFC3339) != "2026-12-29T04:30:00Z" {
		t.Fatal(due)
	}
}
