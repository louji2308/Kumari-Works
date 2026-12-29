package service

import "time"

// Indian local time for this single-district reference profile. ISO weekdays 1..7.
func workingDue(start time.Time, minutes int, calendar M) time.Time {
	input(minutes > 0 && minutes <= 525600, "Target outside supported range")
	local := time.FixedZone("IST", 19800)
	t := start.In(local)
	days := map[int]bool{}
	holidays := map[string]bool{}
	for _, n := range list(calendar["weekdays"]) {
		days[num(n)] = true
	}
	for _, s := range list(calendar["holidays"]) {
		holidays[s.(string)] = true
	}
	a, _ := time.Parse("15:04", get(calendar, "opens"))
	b, _ := time.Parse("15:04", get(calendar, "closes"))
	duration := time.Duration(minutes) * time.Minute
	for pass := 0; pass < 3660; pass++ {
		y, m, d := t.Date()
		mid := time.Date(y, m, d, 0, 0, 0, 0, local)
		if days[(int(t.Weekday())+6)%7+1] && !holidays[mid.Format("2006-01-02")] {
			lo := mid.Add(time.Duration(60*a.Hour()+a.Minute()) * time.Minute)
			hi := mid.Add(time.Duration(60*b.Hour()+b.Minute()) * time.Minute)
			if t.Before(lo) {
				t = lo
			}
			if t.Before(hi) {
				if hi.Sub(t) >= duration {
					return t.Add(duration).UTC()
				}
				duration -= hi.Sub(t)
			}
		}
		t = mid.AddDate(0, 0, 1)
	}
	fail(422, "CALENDAR", "No feasible deadline within 10 years")
	return start
}
func (q *req) stageDue(work, stage string) time.Time {
	rule := q.policy(work)
	if rule != nil {
		for _, x := range list(rule["spec"].(M)["route"]) {
			step := x.(M)
			if step["stage"] == stage {
				cal := q.one("select schedule from calendars where id=$1", step["calendarId"])
				return workingDue(q.now, num(step["targetMinutes"]), cal)
			}
		}
	}
	return q.now.Add(72 * time.Hour)
}
