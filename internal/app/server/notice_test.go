package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/layer87-labs/webhull/internal/pkg/config"
)

const noticeDoc = `{"version":1,"timeZone":"Europe/Berlin","weekly":[
{"day":"mon","open":true,"intervals":[{"from":"08:00","to":"17:00"}]},
{"day":"tue","open":false},{"day":"wed","open":false},{"day":"thu","open":false},
{"day":"fri","open":false},{"day":"sat","open":false},{"day":"sun","open":false}],
"closings":[{"from":"2026-05-18","to":"2026-05-19","reason":"<Audit> & \"more\""}],
"holidayMode":"closed","updatedAt":"2026-05-01T00:00:00Z"}`

const noticeBody = `---
id: home
slug: start
template: default
title: "Start"
---
<p>Hello</p>
<!-- hours: table -->
`

func noticeServer(t *testing.T, openingHours string) (*Server, error) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"content/de/page.html": noticeBody,
		"pages.yaml": `
site: {name: "Shop", baseURL: "https://example.com", timeZone: "Europe/Berlin"}
i18n: {defaultLanguage: de, languages: [de]}
contentDir: content
openingHours: ` + openingHours,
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
		return nil, err
	}
	disabled := false
	cfg.Health.Enabled = &disabled
	srv, err := New(cfg, zap.NewNop())
	if err == nil {
		t.Cleanup(srv.Close)
	}
	return srv, err
}

func TestClosureNoticeFromURL(t *testing.T) {
	var requests atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(noticeDoc))
	}))
	defer source.Close()
	srv, err := noticeServer(t, `{url: "`+source.URL+`", footer: true, notice: {enabled: true, leadDays: 7, dismissible: true}}`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC) // 8 days ahead
	srv.now = func() time.Time { return now }

	before := get(t, srv, "/start")
	if strings.Contains(before.Body.String(), "wh-notice") {
		t.Error("notice shown before the lead time")
	}
	if !strings.Contains(before.Body.String(), `class="wh-hours`) {
		t.Error("hours blocks must use the URL source")
	}

	now = now.AddDate(0, 0, 1)
	for path, status := range map[string]int{"/start": http.StatusOK, "/missing": http.StatusNotFound} {
		rec := get(t, srv, path, "If-None-Match", before.Header().Get("ETag"))
		if rec.Code != status {
			t.Errorf("%s: status %d, want %d", path, rec.Code, status)
		}
		for _, want := range []string{
			`<section class="wh-notice wh-notice--below" aria-label="Hinweis zu Schließzeiten" data-notice-key="2026-05-18/2026-05-19/upcoming">`,
			`<p class="wh-notice-text">Wir schließen vom 18. Mai 2026 bis 19. Mai 2026 (&lt;Audit&gt; &amp; &#34;more&#34;).</p>`,
			`<button type="button" class="wh-notice-close" aria-label="Hinweis ausblenden" hidden>`,
			`<script src="/static/js/notice.js?v=`,
		} {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("%s misses %s", path, want)
			}
		}
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("%d requests to the source, want 1", n)
	}
}

func TestDismissKeyChangesWhenTheClosureStarts(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(noticeDoc))
	}))
	defer source.Close()
	srv, err := noticeServer(t, `{url: "`+source.URL+`", notice: {enabled: true, dismissible: true}}`)
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[string]string{
		"2026-05-17T12:00:00Z": `data-notice-key="2026-05-18/2026-05-19/upcoming"`,
		"2026-05-18T12:00:00Z": `data-notice-key="2026-05-18/2026-05-19/active"`,
	} {
		now, _ := time.Parse(time.RFC3339, at)
		srv.now = func() time.Time { return now }
		if body := get(t, srv, "/start").Body.String(); !strings.Contains(body, want) {
			t.Errorf("%s: page misses %s", at, want)
		}
	}
}

func TestSourceWithoutData(t *testing.T) {
	source := httptest.NewServer(http.NotFoundHandler())
	defer source.Close()
	srv, err := noticeServer(t, `{url: "`+source.URL+`", footer: true, notice: {enabled: true}}`)
	if err != nil {
		t.Fatal(err)
	}
	rec := get(t, srv, "/start")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "<p>Hello</p>") {
		t.Fatalf("status %d", rec.Code)
	}
	for _, unwanted := range []string{"wh-notice", "wh-hours", "openingHoursSpecification", "<!-- hours:"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("page contains %s", unwanted)
		}
	}
}

func TestOpeningHoursSettings(t *testing.T) {
	t.Setenv("HOURS_URL", "")
	if _, err := noticeServer(t, `{url: "${HOURS_URL:}", notice: {enabled: true}}`); err != nil {
		t.Errorf("an empty url must disable the source: %v", err)
	}
	for yaml, want := range map[string]string{
		`{file: h.json, url: "https://example.com/h"}`: "either file or url",
		`{url: "file:///etc/passwd"}`:                  "absolute http(s) URL",
		`{notice: {leadDays: -1}, url: "http://x"}`:    "leadDays",
		`{notice: {position: top}, url: "http://x"}`:   "position",
	} {
		if _, err := noticeServer(t, yaml); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", yaml, err, want)
		}
	}
}
