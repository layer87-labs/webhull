package config

import (
	"strings"
	"testing"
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
