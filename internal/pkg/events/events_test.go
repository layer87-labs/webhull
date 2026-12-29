package events

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const data = `
venues:
  hall:
    name: "Hall"
    street: "Main Street 1"
    postalCode: "12345"
    city: "Town"
    country: "DE"
    website: "https://example.com/hall"
    organiser: "Venue Org"
    registration:
      url: "https://example.com/venue-signup"
      text: "Sign up at the desk."
      contact: "Desk"
      phones: ["+49 (0)1 23"]
      email: "desk@example.com"
events:
  - date: 2026-03-05
    start: "18:00"
    end: "19:30"
    title: "Über <Wärme> & Kälte"
    venue: hall
    free: true
    seats: 12
    performer: "Jo Doe"
    registration:
      url: "https://example.com/own-signup"
    location:
      name: "Room 2"
  - date: 2026-03-04
    title: "All day"
    short: "open-day"
  - date: 2026-03-06
    title: "Third"
    anchor: "keep-this-one"
`

func load(t *testing.T, body string) (*Calendar, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "events.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return Load(path, loc, "de")
}

func anchors(list []Event) string {
	var out []string
	for _, e := range list {
		out = append(out, e.Anchor)
	}
	return strings.Join(out, " ")
}

func TestAnchorsAndVenueDefaults(t *testing.T) {
	cal, err := load(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := anchors(cal.Events), "2026-03-04-open-day 2026-03-05-ueber-waerme-kaelte keep-this-one"; got != want {
		t.Errorf("anchors = %q, want %q", got, want)
	}
	e := cal.Events[1]
	got := []string{
		e.Location.Name, e.Location.City, e.Website, e.Organiser.Name,
		e.Registration.URL, e.Registration.Text.For("de", ""), e.Registration.Email,
	}
	want := []string{
		"Room 2", "Town", "https://example.com/hall", "Venue Org",
		"https://example.com/own-signup", "Sign up at the desk.", "desk@example.com",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("merged = %v, want %v", got, want)
	}
}

func TestSplitAroundMidnightAndEndTime(t *testing.T) {
	cal, err := load(t, data)
	if err != nil {
		t.Fatal(err)
	}
	// Berlin is UTC+1 in March.
	tests := []struct{ now, upcoming, past string }{
		{"2026-03-04T22:59:59Z", "2026-03-04-open-day 2026-03-05-ueber-waerme-kaelte keep-this-one", ""},
		{"2026-03-04T23:00:00Z", "2026-03-05-ueber-waerme-kaelte keep-this-one", "2026-03-04-open-day"},
		{"2026-03-05T18:29:59Z", "2026-03-05-ueber-waerme-kaelte keep-this-one", "2026-03-04-open-day"},
		{"2026-03-05T18:30:00Z", "keep-this-one", "2026-03-05-ueber-waerme-kaelte 2026-03-04-open-day"},
	}
	for _, tc := range tests {
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		up, past := cal.Split(now)
		if anchors(up) != tc.upcoming || anchors(past) != tc.past {
			t.Errorf("%s: upcoming %q past %q, want %q / %q", tc.now, anchors(up), anchors(past), tc.upcoming, tc.past)
		}
	}
}

var export = Export{Lang: "de", DefaultLang: "de", PageURL: "https://example.com/termine", BaseURL: "https://example.com"}

func TestJSONLDOnlyKnownFields(t *testing.T) {
	cal, err := load(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cal.Events[0].JSONLD(export), `{"@context":"https://schema.org","@type":"Event","name":"All day","startDate":"2026-03-04","url":"https://example.com/termine#2026-03-04-open-day"}`; got != want {
		t.Errorf("minimal:\n got %s\nwant %s", got, want)
	}
	want := `{"@context":"https://schema.org","@type":"Event","name":"Über \u003cWärme\u003e \u0026 Kälte",` +
		`"startDate":"2026-03-05T18:00:00+01:00","endDate":"2026-03-05T19:30:00+01:00",` +
		`"url":"https://example.com/termine#2026-03-05-ueber-waerme-kaelte",` +
		`"location":{"@type":"Place","name":"Room 2","address":{"@type":"PostalAddress","streetAddress":"Main Street 1","postalCode":"12345","addressLocality":"Town","addressCountry":"DE"}},` +
		`"organizer":{"@type":"Organization","name":"Venue Org"},"performer":{"@type":"Person","name":"Jo Doe"},` +
		`"isAccessibleForFree":true,"offers":{"@type":"Offer","url":"https://example.com/own-signup"},"maximumAttendeeCapacity":12}`
	if got := cal.Events[1].JSONLD(export); got != want {
		t.Errorf("full:\n got %s\nwant %s", got, want)
	}
}

func TestICS(t *testing.T) {
	cal, err := load(t, `events:
  - date: 2026-07-01
    start: "18:00"
    end: "19:00"
    title: "A, B; C"
    description: "Line one\nLine two with a very long tail that needs folding because it exceeds the limit ää"
  - date: 2026-07-02
    title: "Day"
`)
	if err != nil {
		t.Fatal(err)
	}
	got := ICS(cal.Events, export, "example.com", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	want := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//webhull//events//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:2026-07-01-a-b-c@example.com\r\nDTSTAMP:20260102T030405Z\r\n" +
		"DTSTART:20260701T160000Z\r\nDTEND:20260701T170000Z\r\nSUMMARY:A\\, B\\; C\r\n" +
		"DESCRIPTION:Line one\\nLine two with a very long tail that needs folding bec\r\n" +
		" ause it exceeds the limit ää\r\n" +
		"URL:https://example.com/termine#2026-07-01-a-b-c\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:2026-07-02-day@example.com\r\nDTSTAMP:20260102T030405Z\r\n" +
		"DTSTART;VALUE=DATE:20260702\r\nSUMMARY:Day\r\nURL:https://example.com/termine#2026-07-02-day\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	if got != want {
		t.Errorf("ICS:\n got %q\nwant %q", got, want)
	}
}

func TestInvalidData(t *testing.T) {
	tests := map[string]string{
		"field titel not found": `events: [{date: 2026-01-01, titel: x}]`,
		"title is required":     `events: [{date: 2026-01-01}]`,
		"YYYY-MM-DD":            `events: [{date: 1.1.2026, title: x}]`,
		"must be HH:MM":         `events: [{date: 2026-01-01, title: x, start: "25:00"}]`,
		"end requires a start":  `events: [{date: 2026-01-01, title: x, end: "10:00"}]`,
		"must differ":           `events: [{date: 2026-01-01, title: x, start: "10:00", end: "10:00"}]`,
		"end must differ":         `events: [{date: 2026-01-01, title: x, start: "9:00", end: "09:00"}]`,
		"unknown venue":         `events: [{date: 2026-01-01, title: x, venue: nope}]`,
		"duplicate anchor":      `events: [{date: 2026-01-01, title: x}, {date: 2026-01-01, title: X}]`,
		"must be http(s)":       `events: [{date: 2026-01-01, title: x, flyer: "javascript:alert(1)"}]`,
		"starting with":         `events: [{date: 2026-01-01, title: x, registration: {url: "//evil.example"}}]`,
		"not an e-mail":         `events: [{date: 2026-01-01, title: x, registration: {email: "a@b.de?cc=c@d.de"}}]`,
		"not a phone":           `events: [{date: 2026-01-01, title: x, registration: {phones: ["call me"]}}]`,
	}
	for want, body := range tests {
		_, err := load(t, body)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v, want it to mention %q", body, err, want)
		}
	}
}

func TestEventPastMidnight(t *testing.T) {
	cal, err := load(t, `events: [{date: 2026-03-28, start: "22:00", end: "04:00", title: Night}]`)
	if err != nil {
		t.Fatal(err)
	}
	e := cal.Events[0]
	// Clocks jump forward in that night, so the end is in summer time.
	if got, want := e.EndAt.Format(time.RFC3339), "2026-03-29T04:00:00+02:00"; got != want {
		t.Errorf("end = %s, want %s", got, want)
	}
	if e.IsPast(time.Date(2026, 3, 29, 1, 59, 0, 0, time.UTC)) || !e.IsPast(time.Date(2026, 3, 29, 2, 0, 0, 0, time.UTC)) {
		t.Error("the event must be past exactly from 04:00 local time")
	}
}
