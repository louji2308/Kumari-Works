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
	if len(parseRegister(raw)) != 8 {
		t.Fatal("fixture")
	}
	for _, s := range []string{strings.Replace(string(raw), "KW-002", "KW-001", 1), strings.Replace(string(raw), ",800,500,", ",400,500,", 1), strings.Replace(string(raw), ",10000,", ",10001,", 1), "wrong,columns\n1,2"} {
		expectsIssue(t, func() { parseRegister([]byte(s)) })
	}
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
		for _, path := range []string{"test/clock", "test/events", "test/batch", "claims", "claims/123/approve", "measurements", "rules"} {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			// Dummy calls lack valid input. Route availability is the property under test.
			hidden := w.Code == 404 || w.Code == 405
			if hidden != (mode == "pilot") || (!hidden && w.Code != 422) {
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
