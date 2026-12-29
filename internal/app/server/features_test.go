package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/layer87-labs/webhull/internal/pkg/config"
)

const featureHours = `{"version":1,"timeZone":"Europe/Berlin","weekly":[
{"day":"mon","open":true,"intervals":[{"from":"08:00","to":"17:00"}]},
{"day":"tue","open":false,"intervals":[]},{"day":"wed","open":false,"intervals":[]},
{"day":"thu","open":false,"intervals":[]},{"day":"fri","open":false,"intervals":[]},
{"day":"sat","open":false,"intervals":[]},{"day":"sun","open":false,"intervals":[]}]}`

const featureEvents = `events:
  - date: 2026-05-04
    title: "Old talk"
  - date: 2026-06-01
    start: "18:00"
    title: "New <talk>"
    registration:
      booking: seat
`

const featureBody = `---
id: home
slug: termine
template: default
title: "Termine"
---
<!-- section[block]: Alle -->
<!-- events: list -->
<!-- hours: block -->
<!-- booking: widget -->
<!-- booking: widget -->
<!-- booking: calendar -->
`

func featureConfig(t *testing.T, body string) *config.SiteConfig {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"events.yaml":          featureEvents,
		"hours.json":           featureHours,
		"content/de/page.html": body,
		"pages.yaml": `
site: {name: "Shop", baseURL: "https://example.com", timeZone: "Europe/Berlin"}
i18n: {defaultLanguage: de, languages: [de]}
contentDir: content
events: {file: events.yaml, page: home}
openingHours: {file: hours.json, footer: true}
booking:
  frameOrigins: ["https://frames.example.com"]
  scriptOrigins: ["https://widgets.example.com"]
  connectOrigins: ["https://api.example.com"]
  offers:
    seat: {url: "https://example.org/seat", label: "Platz buchen"}
    calendar: {type: iframe, url: "https://frames.example.com/c", title: "Kalender"}
    widget:
      type: component
      url: "https://example.org/w"
      script: "https://widgets.example.com/w.js"
      element: booking-widget
      attributes: {data-offer: "a\"b"}
`,
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(filepath.Join(dir, "pages.yaml"), "")
	if err != nil {
		t.Fatal(err)
	}
	disabled := false
	cfg.Health.Enabled = &disabled
	return cfg
}

func get(t *testing.T, srv *Server, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	return rec
}

func TestFeaturePage(t *testing.T) {
	srv, err := New(featureConfig(t, featureBody), zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 5, 4, 21, 59, 0, 0, time.UTC) // Monday 23:59 in Berlin
	srv.now = func() time.Time { return now }

	rec := get(t, srv, "/termine")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	wantCSP := "default-src 'self'; script-src 'self' https://widgets.example.com; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; font-src 'self'; connect-src 'self' https://api.example.com; " +
		"frame-src https://frames.example.com; object-src 'none'; base-uri 'self'; form-action 'self'"
	if got := rec.Header().Get("Content-Security-Policy"); got != wantCSP {
		t.Errorf("CSP:\n got %s\nwant %s", got, wantCSP)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<article class="wh-event" id="2026-06-01-new-talk">`,
		`<a href="#2026-06-01-new-talk">New &lt;talk&gt;</a>`,
		`<time datetime="2026-06-01T18:00:00+02:00">Montag, 1. Juni 2026, 18:00 Uhr</time>`,
		`<a class="btn btn-gradient" href="https://example.org/seat" rel="noopener">Platz buchen</a>`,
		`<booking-widget data-offer="a&#34;b"><a class="btn btn-gradient" href="https://example.org/w" rel="noopener">Online buchen</a></booking-widget>`,
		`<iframe src="https://frames.example.com/c" title="Kalender" height="700" loading="lazy" sandbox="`,
		`Geschlossen · öffnet am 11. Mai um 08:00 Uhr`,
		`<a href="/calendar/2026-06-01-new-talk.ics">In den Kalender</a>`,
		`"@type":"Event","name":"New \u003ctalk\u003e"`,
		`"@type":"LocalBusiness","name":"Shop"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body misses %s", want)
		}
	}
	if n := strings.Count(body, `<script defer src="https://widgets.example.com/w.js">`); n != 1 {
		t.Errorf("component script included %d times, want once", n)
	}
	if strings.Count(body, `"@type":"Event"`) != 2 { // today's and June's
		t.Error("JSON-LD must list upcoming events only")
	}
	// Today's event is still upcoming one minute before midnight ...
	upcoming, past, _ := strings.Cut(body, "Vergangene Termine")
	if !strings.Contains(upcoming, `id="2026-05-04-old-talk"`) || past != "" {
		t.Error("event of today must still be upcoming")
	}

	// ... and past one minute later; the ETag changes with the page.
	etag := rec.Header().Get("ETag")
	if got := get(t, srv, "/termine", "If-None-Match", etag).Code; got != http.StatusNotModified {
		t.Errorf("same instant: status %d, want 304", got)
	}
	now = now.Add(time.Minute)
	later := get(t, srv, "/termine", "If-None-Match", etag)
	if later.Code != http.StatusOK {
		t.Fatalf("after midnight: status %d, want 200", later.Code)
	}
	_, past, _ = strings.Cut(later.Body.String(), "Vergangene Termine")
	if !strings.Contains(past, `id="2026-05-04-old-talk"`) {
		t.Error("yesterday's event must be listed as past")
	}
}

func TestOpenStatusChangesWithTheClock(t *testing.T) {
	srv, err := New(featureConfig(t, featureBody), zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[string]string{
		"2026-05-04T14:59:00Z": "Jetzt geöffnet · schließt um 17:00 Uhr",
		"2026-05-04T15:00:00Z": "Geschlossen · öffnet am 11. Mai um 08:00 Uhr",
		"2026-05-10T10:00:00Z": "Geschlossen · öffnet morgen um 08:00 Uhr",
		"2026-05-11T05:00:00Z": "Geschlossen · öffnet heute um 08:00 Uhr",
	} {
		now, _ := time.Parse(time.RFC3339, at)
		srv.now = func() time.Time { return now }
		if body := get(t, srv, "/termine").Body.String(); !strings.Contains(body, want) {
			t.Errorf("%s: page misses %q", at, want)
		}
	}
}

func TestCalendarRoutes(t *testing.T) {
	srv, err := New(featureConfig(t, featureBody), zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	rec := get(t, srv, "/calendar/2026-06-01-new-talk.ics")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/calendar; charset=utf-8" {
		t.Fatalf("status %d type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if strings.Count(rec.Body.String(), "BEGIN:VEVENT") != 1 {
		t.Error("single event file must hold one event")
	}
	if got := strings.Count(get(t, srv, "/events.ics").Body.String(), "BEGIN:VEVENT"); got != 2 {
		t.Errorf("feed holds %d events, want 2", got)
	}
}

func TestFeatureMistakesFailStartup(t *testing.T) {
	for marker, want := range map[string]string{
		"<!-- events: nxt -->":      "unknown marker",
		"<!-- hours: now -->":       "unknown marker",
		"<!-- booking: nothing -->": "unknown marker",
	} {
		_, err := New(featureConfig(t, featureBody+marker+"\n"), zap.NewNop())
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v", marker, err)
		}
	}
}
