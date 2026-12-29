package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBookingValidation(t *testing.T) {
	frames := []string{"https://ok.example.com"}
	tests := []struct {
		want   string
		origin []string
		offer  BookingOffer
	}{
		{"url is required", frames, BookingOffer{}},
		{"must be http(s)", frames, BookingOffer{URL: "javascript:alert(1)"}},
		{"frameOrigins", frames, BookingOffer{Type: BookingIframe, URL: "https://other.example.com/x", Title: Text{"": "t"}}},
		{"title is required", frames, BookingOffer{Type: BookingIframe, URL: "https://ok.example.com/x"}},
		{"scriptOrigins", frames, BookingOffer{Type: BookingComponent, URL: "https://ok.example.com", Script: "https://ok.example.com/w.js"}},
		{"unknown type", frames, BookingOffer{Type: "popup", URL: "https://ok.example.com"}},
		{"lower-case https origin", []string{"https://ok.example.com; script-src *"}, BookingOffer{URL: "https://ok.example.com"}},
	}
	for _, tc := range tests {
		err := validateBooking(BookingConfig{FrameOrigins: tc.origin, Offers: map[string]BookingOffer{"a": tc.offer}})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("error = %v, want it to mention %q", err, tc.want)
		}
	}
}

func TestSplitModeKeepsBookingOriginsWithoutOffers(t *testing.T) {
	cfg := &SiteConfig{}
	if err := mergePages(cfg, []byte(`booking: {frameOrigins: ["https://ok.example.com"]}`)); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.Booking.FrameOrigins, " "); got != "https://ok.example.com" {
		t.Errorf("frameOrigins = %q", got)
	}
}

func TestSplitConfigKeepsNoticeAndSource(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cfg, err := Load(
		write("config.yaml", "openingHours: {url: \"https://example.com/hours\", refresh: 5m}\n"),
		write("pages.yaml", `
site: {name: "Shop", baseURL: "https://example.com"}
i18n: {defaultLanguage: de, languages: [de]}
openingHours: {footer: true, notice: {enabled: true, text: "Closed until {to}"}}
`))
	if err != nil {
		t.Fatal(err)
	}
	o := cfg.OpeningHours
	if o.URL != "https://example.com/hours" || o.Refresh != 5*time.Minute || !o.Footer ||
		!o.Notice.Enabled || o.Notice.Text.For("de", "de") != "Closed until {to}" {
		t.Errorf("got %+v", o)
	}
}
