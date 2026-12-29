package templates

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/layer87-labs/webhull/internal/pkg/config"
	"github.com/layer87-labs/webhull/internal/pkg/events"
	"github.com/layer87-labs/webhull/internal/pkg/hours"
)

// FeatureMarker matches "<!-- events: next -->", "<!-- hours: status -->" and
// "<!-- booking: name -->".
var FeatureMarker = regexp.MustCompile(`<!--\s*(events|hours|booking):\s*([a-zA-Z0-9_-]+)\s*-->`)

// Marker names per feature. Booking markers name an offer instead.
var (
	EventBlocks = []string{"next", "upcoming", "past", "list"}
	HoursBlocks = []string{"status", "table", "block"}
)

// Expand replaces feature markers in raw HTML. A marker of a feature that is
// not configured stays the HTML comment it was.
func (pd *PageData) Expand(raw string) string {
	if pd.Block == nil || !strings.Contains(raw, "<!--") {
		return raw
	}
	return FeatureMarker.ReplaceAllStringFunc(raw, func(m string) string {
		sub := FeatureMarker.FindStringSubmatch(m)
		if out, ok := pd.Block(sub[1], sub[2]); ok {
			return out
		}
		return m
	})
}

// BlockRenderer renders the native feature blocks for one request.
type BlockRenderer struct {
	Ctx  context.Context
	Lang string
	// DefaultLang is the fallback for per-language data texts.
	DefaultLang string
	Now         time.Time

	UI config.UIStringsConfig

	Events    *events.Calendar // nil when disabled
	EventsURL string           // path of the events page in Lang
	Hours     *hours.Schedule  // nil when disabled or without data
	// HasHours is set when a source is configured: its markers then render
	// nothing while there is no data.
	HasHours bool
	Booking  config.BookingConfig

	scripts map[string]bool // component script URL → load as module
}

// Block implements the PageData.Block function.
func (r *BlockRenderer) Block(feature, name string) (string, bool) {
	switch feature {
	case "events":
		if r.Events == nil {
			return "", false
		}
		upcoming, past := r.Events.Split(r.Now)
		switch name {
		case "next":
			return r.render(nextEvent(r, upcoming)), true
		case "upcoming":
			return r.render(eventList(r, upcoming, false)), true
		case "past":
			return r.render(eventList(r, past, true)), true
		case "list":
			return r.render(eventOverview(r, upcoming, past)), true
		}
	case "hours":
		if r.Hours == nil {
			return "", r.HasHours && slices.Contains(HoursBlocks, name)
		}
		switch name {
		case "status":
			return r.render(hoursStatus(r)), true
		case "table":
			return r.render(hoursTable(r)), true
		case "block":
			return r.render(hoursBlock(r)), true
		}
	case "booking":
		if _, ok := r.Booking.Offers[name]; ok {
			return r.bookingHTML(name), true
		}
	}
	return "", false
}

func (r *BlockRenderer) render(c templ.Component) string {
	var buf bytes.Buffer
	if err := c.Render(r.Ctx, &buf); err != nil {
		return ""
	}
	return buf.String()
}

// Script is one external web component script.
type Script struct {
	URL    string
	Module bool
}

// Scripts returns the component scripts used by the blocks rendered so far,
// each once.
func (r *BlockRenderer) Scripts() []Script {
	out := make([]Script, 0, len(r.scripts))
	for u, m := range r.scripts {
		out = append(out, Script{URL: u, Module: m})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URL < out[j].URL })
	return out
}

// bookingHTML builds an offer by hand because a web component needs a tag name
// from configuration, which templ cannot express. Every value is escaped, and
// element and attribute names are validated at startup.
func (r *BlockRenderer) bookingHTML(name string) string {
	o := r.Booking.Offers[name]
	t := r.bookingTexts()
	label := o.Label.For(r.Lang, r.DefaultLang)
	if label == "" {
		label = t.Label
	}
	esc := html.EscapeString
	link := func(class, text string) string {
		return fmt.Sprintf(`<a class="%s" href="%s" rel="noopener">%s</a>`, class, esc(o.URL), esc(text))
	}
	switch o.Type {
	case config.BookingIframe:
		height := o.Height
		if height == 0 {
			height = 700
		}
		return fmt.Sprintf(`<div class="wh-booking"><iframe src="%s" title="%s" height="%d" loading="lazy" `+
			`sandbox="allow-forms allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox" `+
			`referrerpolicy="strict-origin-when-cross-origin"></iframe><p>%s</p></div>`,
			esc(o.URL), esc(o.Title.For(r.Lang, r.DefaultLang)), height, link("wh-booking-fallback", t.OpenInPage))
	case config.BookingComponent:
		if r.scripts == nil {
			r.scripts = map[string]bool{}
		}
		r.scripts[o.Script] = o.Module
		keys := make([]string, 0, len(o.Attributes))
		for k := range o.Attributes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var attrs strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&attrs, ` %s="%s"`, k, esc(o.Attributes[k]))
		}
		return fmt.Sprintf(`<div class="wh-booking"><%s%s>%s</%s></div>`,
			o.Element, attrs.String(), link("btn btn-gradient", label), o.Element)
	default:
		return fmt.Sprintf(`<p class="wh-booking">%s</p>`, link("btn btn-gradient", label))
	}
}

// ── Texts ────────────────────────────────────────────────────────────────────

func pick(override, de, en, lang string) string {
	if override != "" {
		return override
	}
	if lang == "en" {
		return en
	}
	return de
}

func (r *BlockRenderer) eventTexts() config.EventsUI {
	o, l := r.UI.Events, r.Lang
	return config.EventsUI{
		Upcoming:     pick(o.Upcoming, "Kommende Termine", "Upcoming events", l),
		Past:         pick(o.Past, "Vergangene Termine", "Past events", l),
		None:         pick(o.None, "Derzeit sind keine Termine geplant.", "There are no upcoming events.", l),
		Next:         pick(o.Next, "Nächster Termin", "Next event", l),
		Free:         pick(o.Free, "Kostenlos", "Free", l),
		Organiser:    pick(o.Organiser, "Veranstalter", "Organiser", l),
		Speaker:      pick(o.Speaker, "Mit", "With", l),
		Seats:        pick(o.Seats, "{n} Plätze", "{n} seats", l),
		Register:     pick(o.Register, "Anmelden", "Register", l),
		Phone:        pick(o.Phone, "Telefon", "Phone", l),
		Email:        pick(o.Email, "E-Mail", "E-mail", l),
		Flyer:        pick(o.Flyer, "Flyer herunterladen", "Download flyer", l),
		Website:      pick(o.Website, "Website des Veranstaltungsorts", "Venue website", l),
		AddCalendar:  pick(o.AddCalendar, "In den Kalender", "Add to calendar", l),
		Subscribe:    pick(o.Subscribe, "Alle Termine als Kalender (iCal)", "All events as calendar (iCal)", l),
		Details:      pick(o.Details, "Details", "Details", l),
		TimeSuffix:   pick(o.TimeSuffix, " Uhr", "", l),
		OpensNewPage: o.OpensNewPage,
	}
}

func (r *BlockRenderer) hoursTexts() config.HoursUI {
	o, l := r.UI.Hours, r.Lang
	return config.HoursUI{
		Caption:       pick(o.Caption, "Öffnungszeiten", "Opening hours", l),
		OpenNow:       pick(o.OpenNow, "Jetzt geöffnet", "Open now", l),
		OpenUntil:     pick(o.OpenUntil, "Jetzt geöffnet · schließt {day}um {time}", "Open now · closes {day}at {time}", l),
		Closed:        pick(o.Closed, "Geschlossen", "Closed", l),
		ClosedUntil:   pick(o.ClosedUntil, "Geschlossen · öffnet {day}um {time}", "Closed · opens {day}at {time}", l),
		Today:         pick(o.Today, "heute", "today", l),
		Tomorrow:      pick(o.Tomorrow, "morgen", "tomorrow", l),
		OnDay:         pick(o.OnDay, "am {day}", "on {day}", l),
		TodayMarker:   pick(o.TodayMarker, "(heute)", "(today)", l),
		ClosedDay:     pick(o.ClosedDay, "Geschlossen", "Closed", l),
		Closures:      pick(o.Closures, "Schließzeiten", "Closures", l),
		Holidays:      pick(o.Holidays, "Feiertage", "Public holidays", l),
		TimeSuffix:    pick(o.TimeSuffix, " Uhr", "", l),
		HeadingFooter: pick(o.HeadingFooter, "Öffnungszeiten", "Opening hours", l),
	}
}

func (r *BlockRenderer) bookingTexts() config.BookingUI {
	o, l := r.UI.Booking, r.Lang
	return config.BookingUI{
		Label:      pick(o.Label, "Online buchen", "Book online", l),
		OpenInPage: pick(o.OpenInPage, "Buchungsseite öffnen", "Open the booking page", l),
	}
}

// ── Dates ────────────────────────────────────────────────────────────────────

var (
	weekdaysDE = []string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}
	monthsDE   = []string{
		"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August",
		"September", "Oktober", "November", "Dezember",
	}
)

func (r *BlockRenderer) weekday(d time.Weekday) string {
	if r.Lang == "en" {
		return d.String()
	}
	return weekdaysDE[d]
}

// dayMonth is "5. März" or "5 March".
func (r *BlockRenderer) dayMonth(t time.Time) string {
	if r.Lang == "en" {
		return fmt.Sprintf("%d %s", t.Day(), t.Month())
	}
	return fmt.Sprintf("%d. %s", t.Day(), monthsDE[t.Month()-1])
}

// longDate is "Donnerstag, 5. März 2026" or "Thursday, 5 March 2026".
func (r *BlockRenderer) longDate(t time.Time) string {
	return fmt.Sprintf("%s, %s %d", r.weekday(t.Weekday()), r.dayMonth(t), t.Year())
}

// isoDate parses a validated YYYY-MM-DD and renders it long.
func (r *BlockRenderer) isoDate(v string) string {
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return v
	}
	return r.dayMonth(t) + " " + strconv.Itoa(t.Year())
}

// ── Events ───────────────────────────────────────────────────────────────────

func eventDateTime(e events.Event) string {
	if !e.StartAt.IsZero() {
		return e.StartAt.Format(time.RFC3339)
	}
	return e.Date
}

func (r *BlockRenderer) eventWhen(e events.Event) string {
	s := r.longDate(e.Day)
	if e.Start != "" {
		s += ", " + e.Start
		if e.End != "" {
			s += "–" + e.End
		}
		s += r.eventTexts().TimeSuffix
	}
	return s
}

func (r *BlockRenderer) text(t config.Text) string { return t.For(r.Lang, r.DefaultLang) }

func (r *BlockRenderer) paragraphs(t config.Text) []string {
	var out []string
	for _, p := range strings.Split(strings.ReplaceAll(r.text(t), "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func placeLines(l events.Location) []string {
	var out []string
	for _, v := range []string{l.Name, l.Street, strings.TrimSpace(l.PostalCode + " " + l.City), l.Country} {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// shortPlace is "Venue, City".
func shortPlace(l events.Location) string {
	var out []string
	for _, v := range []string{l.Name, l.City} {
		if v != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, ", ")
}

func (r *BlockRenderer) calendarURL(anchor string) string {
	u := "/calendar/" + anchor + ".ics"
	if r.Lang != r.DefaultLang {
		u += "?lang=" + r.Lang
	}
	return u
}

func (r *BlockRenderer) feedURL() string {
	if r.Lang != r.DefaultLang {
		return "/events.ics?lang=" + r.Lang
	}
	return "/events.ics"
}

func telURL(p string) string {
	return "tel:" + strings.Map(func(c rune) rune {
		if c == '+' || (c >= '0' && c <= '9') {
			return c
		}
		return -1
	}, p)
}

// ── Hours ────────────────────────────────────────────────────────────────────

// statusText is the sentence "open now / closed until".
func (r *BlockRenderer) statusText(st hours.Status) string {
	t := r.hoursTexts()
	if st.Until.IsZero() {
		if st.Open {
			return t.OpenNow
		}
		return t.Closed
	}
	now, until := r.Now.In(r.Hours.Location), st.Until.In(r.Hours.Location)
	clock := until.Format("15:04")
	ref := until
	// A closing time of midnight belongs to the day that ends there.
	if st.Open && clock == "00:00" {
		ref = until.Add(-time.Minute)
		clock = "24:00"
	}
	civil := func(v time.Time) time.Time { return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC) }
	diff := int(civil(ref).Sub(civil(now)).Hours() / 24)
	var day string
	switch {
	case diff == 0:
		if !st.Open {
			day = t.Today
		}
	case diff == 1:
		day = t.Tomorrow
	case diff < 7:
		day = strings.ReplaceAll(t.OnDay, "{day}", r.weekday(ref.Weekday()))
	default:
		day = strings.ReplaceAll(t.OnDay, "{day}", r.dayMonth(ref))
	}
	if day != "" {
		day += " "
	}
	tmpl := t.ClosedUntil
	if st.Open {
		tmpl = t.OpenUntil
	}
	out := strings.NewReplacer("{day}", day, "{time}", clock+t.TimeSuffix).Replace(tmpl)
	if !st.Open && st.Reason != "" {
		out += " (" + st.Reason + ")"
	}
	return out
}

type hoursRow struct {
	Day       string
	Today     bool
	Intervals []hours.Interval
}

func (r *BlockRenderer) hoursRows() []hoursRow {
	today := (int(r.Now.In(r.Hours.Location).Weekday()) + 6) % 7
	order := []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}
	rows := make([]hoursRow, 0, 7)
	for i, d := range r.Hours.Weekly {
		row := hoursRow{Day: r.weekday(order[i]), Today: i == today}
		if d.Open {
			row.Intervals = d.Intervals
		}
		rows = append(rows, row)
	}
	return rows
}

// upcomingClosings are the closing periods that are not over.
func (r *BlockRenderer) upcomingClosings() []hours.Closing {
	today := r.Now.In(r.Hours.Location).Format("2006-01-02")
	var out []hours.Closing
	for _, c := range r.Hours.Closings {
		if c.To >= today {
			out = append(out, c)
		}
	}
	return out
}

// holidayHorizon limits the holiday list to the near future.
const holidayHorizon = 60

func (r *BlockRenderer) upcomingHolidays() []hours.Holiday {
	now := r.Now.In(r.Hours.Location)
	today := now.Format("2006-01-02")
	last := now.AddDate(0, 0, holidayHorizon).Format("2006-01-02")
	var out []hours.Holiday
	for _, h := range r.Hours.Holidays {
		if _, closed := r.Hours.ClosingOn(h.Date); closed {
			continue
		}
		if h.Date >= today && h.Date <= last {
			out = append(out, h)
		}
	}
	return out
}

// FooterHoursTitle is the heading of the footer opening hours.
func (r *BlockRenderer) FooterHoursTitle() string { return r.hoursTexts().HeadingFooter }
