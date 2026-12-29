package templates

import (
	"testing"

	"github.com/layer87-labs/webhull/internal/pkg/config"
	"github.com/layer87-labs/webhull/internal/pkg/hours"
)

func TestNewNoticeText(t *testing.T) {
	span := hours.Notice{From: "2026-12-24", To: "2027-01-15", Reason: "company holidays", Active: true}
	bare := hours.Notice{From: "2026-03-05", To: "2026-03-05"}
	custom := func(s string) config.HoursNoticeConfig {
		return config.HoursNoticeConfig{Text: config.Text{"": s}, UpcomingText: config.Text{"": s}}
	}
	for _, tc := range []struct {
		cfg  config.HoursNoticeConfig
		n    hours.Notice
		lang string
		want string
	}{
		{config.HoursNoticeConfig{}, span, "de", "Wir haben vom 24. Dezember 2026 bis 15. Januar 2027 geschlossen (company holidays)."},
		{config.HoursNoticeConfig{}, span, "en", "We are closed from 24 December 2026 to 15 January 2027 (company holidays)."},
		{config.HoursNoticeConfig{}, bare, "de", "Wir schließen am 5. März 2026."},
		{config.HoursNoticeConfig{}, bare, "en", "We will be closed on 5 March 2026."},
		{custom("Closed until {to}: {reason}"), bare, "en", "Closed until 5 March 2026"},
		{custom("{reason} – closed until {to}."), bare, "en", "closed until 5 March 2026."},
		{custom("Closed until {to} - {reason}."), bare, "en", "Closed until 5 March 2026."},
		{custom("Closed [{reason}] until {to}."), bare, "en", "Closed until 5 March 2026."},
		{custom("{reason}: until {to}"), span, "en", "company holidays: until 15 January 2027"},
	} {
		if got := NewNotice(tc.cfg, config.HoursUI{}, tc.n, tc.lang, "de").Text; got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.lang, got, tc.want)
		}
	}
}
