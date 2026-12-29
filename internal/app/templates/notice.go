package templates

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/layer87-labs/webhull/internal/pkg/config"
	"github.com/layer87-labs/webhull/internal/pkg/hours"
)

// NoticeData is the rendered closure notice.
type NoticeData struct {
	Label, Text, DismissLabel string
	// Key identifies the closing period and whether it has started, so a
	// dismissed announcement does not hide the running closure.
	Key                string
	Above, Dismissible bool
}

// NewNotice builds the notice for lang from the configured or built-in texts.
func NewNotice(cfg config.HoursNoticeConfig, ui config.HoursUI, n hours.Notice, lang, defaultLang string) *NoticeData {
	// Built-in texts and dates exist in German and English.
	builtIn := "en"
	if lang == "de" {
		builtIn = "de"
	}
	custom := cfg.UpcomingText
	if n.Active {
		custom = cfg.Text
	}
	tmpl := custom.For(lang, defaultLang)
	if tmpl == "" {
		tmpl = defaultNoticeText(builtIn, n.Active, n.From == n.To)
	}
	r := &BlockRenderer{Lang: builtIn}
	date := func(v string) string {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return v
		}
		return r.dayMonth(t) + " " + strconv.Itoa(t.Year())
	}
	phase := "upcoming"
	if n.Active {
		phase = "active"
	}
	return &NoticeData{
		Label:        pick(ui.NoticeLabel, "Hinweis zu Schließzeiten", "Closure notice", builtIn),
		DismissLabel: pick(ui.NoticeDismiss, "Hinweis ausblenden", "Dismiss notice", builtIn),
		Text:         fillNotice(tmpl, date(n.From), date(n.To), n.Reason),
		Key:          n.From + "/" + n.To + "/" + phase,
		Above:        cfg.Position == config.NoticeAbove,
		Dismissible:  cfg.Dismissible,
	}
}

func defaultNoticeText(lang string, active, oneDay bool) string {
	switch {
	case lang == "de" && active && oneDay:
		return "Wir haben am {from} geschlossen ({reason})."
	case lang == "de" && active:
		return "Wir haben vom {from} bis {to} geschlossen ({reason})."
	case lang == "de" && oneDay:
		return "Wir schließen am {from} ({reason})."
	case lang == "de":
		return "Wir schließen vom {from} bis {to} ({reason})."
	case active && oneDay:
		return "We are closed on {from} ({reason})."
	case active:
		return "We are closed from {from} to {to} ({reason})."
	case oneDay:
		return "We will be closed on {from} ({reason})."
	default:
		return "We will be closed from {from} to {to} ({reason})."
	}
}

// An empty reason takes its brackets or separator with it.
var (
	bracketedReason = regexp.MustCompile(`\s*(\(\s*\{reason\}\s*\)|\[\s*\{reason\}\s*\])`)
	leadingReason   = regexp.MustCompile(`^\s*\{reason\}\s*[:;,.–—-]*\s*`)
	otherReason     = regexp.MustCompile(`\s*[:;,–—-]?\s*\{reason\}`)
)

func fillNotice(tmpl, from, to, reason string) string {
	if reason == "" {
		tmpl = bracketedReason.ReplaceAllString(tmpl, "")
		tmpl = leadingReason.ReplaceAllString(tmpl, "")
		tmpl = otherReason.ReplaceAllString(tmpl, "")
	}
	return strings.TrimSpace(strings.NewReplacer("{from}", from, "{to}", to, "{reason}", reason).Replace(tmpl))
}
