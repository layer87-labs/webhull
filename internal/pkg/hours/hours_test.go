package hours

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const doc = `{"version":1,"timeZone":"Europe/Berlin","weekly":[
{"day":"mon","open":true,"intervals":[{"from":"08:00","to":"12:00"},{"from":"13:00","to":"17:00"}]},
{"day":"tue","open":false,"intervals":[]},
{"day":"wed","open":false,"intervals":[]},
{"day":"thu","open":false,"intervals":[]},
{"day":"fri","open":true,"intervals":[{"from":"18:00","to":"24:00"}]},
{"day":"sat","open":true,"intervals":[{"from":"00:00","to":"02:00"}]},
{"day":"sun","open":true,"intervals":[{"from":"01:00","to":"04:00"}]}],
"closings":[{"from":"2026-05-11","to":"2026-05-12","reason":"Stocktaking"}],
"holidays":[{"date":"2026-05-18","name":"Holiday","open":false,"intervals":[]},
{"date":"2026-05-25","name":"Short day","open":true,"intervals":[{"from":"10:00","to":"11:00"}]}]}`

func schedule(t *testing.T, body string) *Schedule {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hours.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path, "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStatusAtFixedInstants(t *testing.T) {
	s := schedule(t, doc)
	// All instants are UTC; Berlin is UTC+2 in May.
	tests := []struct {
		name, now string
		open      bool
		until     string
		reason    string
	}{
		{"one minute before opening", "2026-05-04T05:59:00Z", false, "2026-05-04T08:00:00+02:00", ""},
		{"opening minute is open", "2026-05-04T06:00:00Z", true, "2026-05-04T12:00:00+02:00", ""},
		{"closing minute is closed", "2026-05-04T10:00:00Z", false, "2026-05-04T13:00:00+02:00", ""},
		{"after the last interval", "2026-05-04T15:00:00Z", false, "2026-05-08T18:00:00+02:00", ""},
		{"open over midnight", "2026-05-08T20:00:00Z", true, "2026-05-09T02:00:00+02:00", ""},
		{"closing period with reason", "2026-05-11T08:00:00Z", false, "2026-05-15T18:00:00+02:00", "Stocktaking"},
		{"closed holiday", "2026-05-18T08:00:00Z", false, "2026-05-22T18:00:00+02:00", ""},
		{"holiday with own hours", "2026-05-25T08:30:00Z", true, "2026-05-25T11:00:00+02:00", ""},
		// Sunday 29 March 2026: clocks jump from 02:00 to 03:00.
		{"DST: before opening", "2026-03-28T23:30:00Z", false, "2026-03-29T01:00:00+01:00", ""},
		{"DST: open across the jump", "2026-03-29T01:30:00Z", true, "2026-03-29T04:00:00+02:00", ""},
		{"DST: closed at the new 04:00", "2026-03-29T02:00:00Z", false, "2026-03-30T08:00:00+02:00", ""},
		// Sunday 25 October 2026: 02:00-03:00 happens twice.
		{"DST end: still open", "2026-10-25T02:30:00Z", true, "2026-10-25T04:00:00+01:00", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			st := s.At(now)
			if st.Open != tc.open || st.Until.Format(time.RFC3339) != tc.until || st.Reason != tc.reason {
				t.Errorf("At(%s) = open=%v until=%s reason=%q, want open=%v until=%s reason=%q",
					tc.now, st.Open, st.Until.Format(time.RFC3339), st.Reason, tc.open, tc.until, tc.reason)
			}
		})
	}
}

func TestAlwaysOpenAndNeverOpenHaveNoChange(t *testing.T) {
	week := func(day string) string {
		var days []string
		for _, d := range Days {
			days = append(days, strings.ReplaceAll(day, "X", d))
		}
		return `{"version":1,"timeZone":"UTC","weekly":[` + strings.Join(days, ",") + `]}`
	}
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	for body, open := range map[string]bool{
		week(`{"day":"X","open":true,"intervals":[{"from":"00:00","to":"24:00"}]}`): true,
		week(`{"day":"X","open":false,"intervals":[]}`):                             false,
	} {
		st := schedule(t, body).At(now)
		if st.Open != open || !st.Until.IsZero() {
			t.Errorf("got open=%v until=%v, want open=%v and no change", st.Open, st.Until, open)
		}
	}
}

func TestJSONLD(t *testing.T) {
	s := schedule(t, doc)
	got := s.JSONLD(Entity{Name: "Shop", URL: "https://example.com/"}, time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC))
	want := `{"@context":"https://schema.org","@type":"LocalBusiness","name":"Shop","url":"https://example.com/",` +
		`"openingHoursSpecification":[` +
		`{"@type":"OpeningHoursSpecification","dayOfWeek":["https://schema.org/Monday"],"opens":"08:00","closes":"12:00"},` +
		`{"@type":"OpeningHoursSpecification","dayOfWeek":["https://schema.org/Monday"],"opens":"13:00","closes":"17:00"},` +
		`{"@type":"OpeningHoursSpecification","dayOfWeek":["https://schema.org/Friday"],"opens":"18:00","closes":"23:59"},` +
		`{"@type":"OpeningHoursSpecification","dayOfWeek":["https://schema.org/Saturday"],"opens":"00:00","closes":"02:00"},` +
		`{"@type":"OpeningHoursSpecification","dayOfWeek":["https://schema.org/Sunday"],"opens":"01:00","closes":"04:00"}],` +
		`"specialOpeningHoursSpecification":[` +
		`{"@type":"OpeningHoursSpecification","opens":"00:00","closes":"00:00","validFrom":"2026-05-18","validThrough":"2026-05-18"},` +
		`{"@type":"OpeningHoursSpecification","opens":"10:00","closes":"11:00","validFrom":"2026-05-25","validThrough":"2026-05-25"}]}`
	if got != want {
		t.Errorf("JSONLD:\n got %s\nwant %s", got, want)
	}
}

func TestSharedDocumentFormatLoads(t *testing.T) {
	// The fixture of the remote connector is the same format.
	s, err := Load("../plugin/testdata/opening-hours.json", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Closings) != 2 || len(s.Holidays) != 3 || len(s.Unknown) != 0 {
		t.Errorf("closings=%d holidays=%d unknown=%v", len(s.Closings), len(s.Holidays), s.Unknown)
	}
}

func TestInvalidDocuments(t *testing.T) {
	tests := map[string]string{
		"version":   strings.Replace(doc, `"version":1`, `"version":2`, 1),
		"timeZone":  strings.Replace(doc, `Europe/Berlin`, `Nowhere/City`, 1),
		"missing":   strings.Replace(doc, `{"day":"tue","open":false,"intervals":[]},`, "", 1),
		"HH:MM":     strings.Replace(doc, `"08:00"`, `"8 am"`, 1),
		"must end":  strings.Replace(doc, `"to":"12:00"`, `"to":"07:00"`, 1),
		"overlap":   strings.Replace(doc, `"13:00"`, `"11:00"`, 1),
		"closings:": strings.Replace(doc, `"to":"2026-05-12"`, `"to":"2026-05-01"`, 1),
		"holidays:": strings.Replace(doc, `"2026-05-18"`, `"18.05.2026"`, 1),
	}
	for want, body := range tests {
		_, err := parse([]byte(body), "")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want it to mention %q", err, want)
		}
	}
}

func TestTouchingIntervalsAreOneOpening(t *testing.T) {
	body := strings.Replace(doc, `"from":"13:00"`, `"from":"12:00"`, 1)
	st := schedule(t, body).At(time.Date(2026, 5, 4, 7, 0, 0, 0, time.UTC))
	if got, want := st.Until.Format(time.RFC3339), "2026-05-04T17:00:00+02:00"; !st.Open || got != want {
		t.Errorf("open=%v until=%s, want open until %s", st.Open, got, want)
	}
}
