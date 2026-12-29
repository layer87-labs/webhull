package hours

import (
	"testing"
	"time"
)

const noticeWeek = `"weekly":[{"day":"mon","open":false},{"day":"tue","open":false},{"day":"wed","open":false},
{"day":"thu","open":false},{"day":"fri","open":false},{"day":"sat","open":false},{"day":"sun","open":false}]`

func noticeSchedule(t *testing.T, closings string) *Schedule {
	t.Helper()
	s, err := parse([]byte(`{"version":1,"timeZone":"Europe/Berlin",`+noticeWeek+`,"closings":[`+closings+`]}`), "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNotice(t *testing.T) {
	s := noticeSchedule(t, `{"from":"2026-05-20","to":"2026-05-22","reason":"Inventory"}`)
	upcoming := Notice{From: "2026-05-20", To: "2026-05-22", Reason: "Inventory"}
	active := upcoming
	active.Active = true

	for _, tc := range []struct {
		name, at string
		lead     int
		want     Notice
		ok       bool
	}{
		{"day before the lead time", "2026-05-05T12:00:00Z", 14, Notice{}, false},
		{"exactly lead days ahead", "2026-05-06T12:00:00Z", 14, upcoming, true},
		{"lead 0, day before", "2026-05-19T12:00:00Z", 0, Notice{}, false},
		{"first day", "2026-05-20T12:00:00Z", 0, active, true},
		{"last day", "2026-05-22T12:00:00Z", 0, active, true},
		{"day after", "2026-05-23T12:00:00Z", 14, Notice{}, false},
		// Berlin is two hours ahead of UTC in May.
		{"23:59 local before the first day", "2026-05-19T21:59:00Z", 0, Notice{}, false},
		{"00:00 local on the first day", "2026-05-19T22:00:00Z", 0, active, true},
		{"23:59 local on the last day", "2026-05-22T21:59:00Z", 0, active, true},
		{"00:00 local after the last day", "2026-05-22T22:00:00Z", 0, Notice{}, false},
	} {
		now, err := time.Parse(time.RFC3339, tc.at)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := s.Notice(now, tc.lead)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got %+v %v, want %+v %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNoticeMergesPeriods(t *testing.T) {
	s := noticeSchedule(t, `
		{"from":"2026-12-28","to":"2026-12-31","reason":"Vacation"},
		{"from":"2026-12-24","to":"2026-12-27","reason":"Holidays"},
		{"from":"2026-12-29","to":"2026-12-30","reason":"Vacation"},
		{"from":"2027-01-01","to":"2027-01-03"},
		{"from":"2027-01-05","to":"2027-01-06","reason":"Training"}`)
	got, ok := s.Notice(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC), 14)
	want := Notice{From: "2026-12-24", To: "2027-01-03", Reason: "Holidays, Vacation", Active: true}
	if !ok || got != want {
		t.Errorf("got %+v %v, want %+v", got, ok, want)
	}
}
