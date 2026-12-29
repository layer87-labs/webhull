package hours

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type stub struct {
	mu     sync.Mutex
	status int
	body   string
}

func (s *stub) set(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

func (s *stub) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.WriteHeader(s.status)
	_, _ = w.Write([]byte(s.body))
}

const remoteDoc = `{"version":1,"timeZone":"Europe/Berlin","updatedAt":"2026-05-01T00:00:00Z",` + noticeWeek + `}`

func newTestRemote(t *testing.T, url string) (*Remote, *observer.ObservedLogs, *time.Time) {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	r := NewRemote(url, "", RemoteOptions{Refresh: time.Hour, StaleWhileError: 48 * time.Hour}, zap.New(core))
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return now }
	return r, logs, &now
}

func TestRemoteKeepsLastGoodUntilStale(t *testing.T) {
	src := &stub{status: http.StatusOK, body: remoteDoc}
	srv := httptest.NewServer(src)
	defer srv.Close()
	r, logs, now := newTestRemote(t, strings.Replace(srv.URL, "http://", "http://user:pw@", 1)+"/feed/secret?token=secret")
	r.Start()
	defer r.Stop()

	if r.Current() == nil || logs.Len() != 0 { // updatedAt is a known key
		t.Fatalf("first fetch: %v, logs %v", r.Current(), logs.All())
	}
	src.set(http.StatusBadGateway, "")
	r.refresh(t.Context(), time.Second)
	*now = now.Add(48 * time.Hour)
	r.refresh(t.Context(), time.Second)
	if r.Current() == nil {
		t.Fatal("dropped within staleWhileError")
	}
	*now = now.Add(time.Second)
	if r.Current() != nil {
		t.Fatal("still served after staleWhileError")
	}
	warnings := logs.FilterLevelExact(zapcore.WarnLevel).All()
	if len(warnings) != 1 {
		t.Fatalf("%d warnings for one outage, want 1", len(warnings))
	}
	if got := warnings[0].ContextMap()["url"]; got != srv.URL {
		t.Errorf("logged url %v", got)
	}
	src.set(http.StatusOK, remoteDoc)
	r.refresh(t.Context(), time.Second)
	if r.Current() == nil {
		t.Fatal("not recovered")
	}
}

func TestRemoteBadSources(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"not found":    {http.StatusNotFound, remoteDoc},
		"invalid JSON": {http.StatusOK, "{"},
		"HTML":         {http.StatusOK, "<html></html>"},
		"too large":    {http.StatusOK, remoteDoc + strings.Repeat(" ", maxDocument)},
	} {
		srv := httptest.NewServer(&stub{status: tc.status, body: tc.body})
		r, logs, _ := newTestRemote(t, srv.URL)
		r.Start()
		if r.Current() != nil {
			t.Errorf("%s: got a document", name)
		}
		if n := logs.FilterLevelExact(zapcore.WarnLevel).Len(); n != 1 {
			t.Errorf("%s: %d warnings, want 1", name, n)
		}
		r.Stop()
		r.Stop()
		srv.Close()
	}
}

func TestRemoteRefreshesInTheBackground(t *testing.T) {
	src := &stub{status: http.StatusInternalServerError}
	srv := httptest.NewServer(src)
	defer srv.Close()
	r := NewRemote(srv.URL, "", RemoteOptions{Refresh: 5 * time.Millisecond}, zap.NewNop())
	r.Start()
	defer r.Stop()
	src.set(http.StatusOK, remoteDoc)
	deadline := time.Now().Add(5 * time.Second)
	for r.Current() == nil {
		if time.Now().After(deadline) {
			t.Fatal("no refresh")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
