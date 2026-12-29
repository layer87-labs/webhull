package events

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

// Export describes how an event is addressed in one language.
type Export struct {
	Lang        string
	DefaultLang string
	// PageURL is the absolute URL of the events page.
	PageURL string
	// BaseURL resolves site-local paths.
	BaseURL string
}

func (x Export) abs(u string) string {
	if strings.HasPrefix(u, "/") {
		return x.BaseURL + u
	}
	return u
}

type ldAddress struct {
	Type       string `json:"@type"`
	Street     string `json:"streetAddress,omitempty"`
	PostalCode string `json:"postalCode,omitempty"`
	Locality   string `json:"addressLocality,omitempty"`
	Country    string `json:"addressCountry,omitempty"`
}

type ldPlace struct {
	Type    string     `json:"@type"`
	Name    string     `json:"name,omitempty"`
	Address *ldAddress `json:"address,omitempty"`
}

type ldParty struct {
	Type string `json:"@type"`
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

type ldOffer struct {
	Type string `json:"@type"`
	URL  string `json:"url"`
}

type ldEvent struct {
	Context   string   `json:"@context"`
	Type      string   `json:"@type"`
	Name      string   `json:"name"`
	StartDate string   `json:"startDate"`
	EndDate   string   `json:"endDate,omitempty"`
	Desc      string   `json:"description,omitempty"`
	URL       string   `json:"url"`
	Location  *ldPlace `json:"location,omitempty"`
	Organizer *ldParty `json:"organizer,omitempty"`
	Performer *ldParty `json:"performer,omitempty"`
	Free      bool     `json:"isAccessibleForFree,omitempty"`
	Offers    *ldOffer `json:"offers,omitempty"`
	Capacity  int      `json:"maximumAttendeeCapacity,omitempty"`
}

func party(p Party, def string, x Export) *ldParty {
	if p.Name == "" {
		return nil
	}
	t := p.Type
	if t == "" {
		t = def
	}
	out := &ldParty{Type: t, Name: p.Name}
	if p.URL != "" {
		out.URL = x.abs(p.URL)
	}
	return out
}

// JSONLD returns the schema.org Event of e. Only known fields are emitted.
// encoding/json escapes "<", ">" and "&", so the result is safe in a script
// element.
func (e *Event) JSONLD(x Export) string {
	ld := ldEvent{
		Context:   "https://schema.org",
		Type:      "Event",
		Name:      e.Title.For(x.Lang, x.DefaultLang),
		StartDate: e.Date,
		Desc:      e.Description.For(x.Lang, x.DefaultLang),
		URL:       x.PageURL + "#" + e.Anchor,
		Organizer: party(e.Organiser, "Organization", x),
		Performer: party(e.Performer, "Person", x),
		Free:      e.Free,
		Capacity:  e.Seats,
	}
	if !e.StartAt.IsZero() {
		ld.StartDate = e.StartAt.Format(time.RFC3339)
	}
	if !e.EndAt.IsZero() {
		ld.EndDate = e.EndAt.Format(time.RFC3339)
	}
	l := e.Location
	if l != (Location{}) {
		ld.Location = &ldPlace{Type: "Place", Name: l.Name}
		if l.Street != "" || l.PostalCode != "" || l.City != "" || l.Country != "" {
			ld.Location.Address = &ldAddress{
				Type: "PostalAddress", Street: l.Street,
				PostalCode: l.PostalCode, Locality: l.City, Country: l.Country,
			}
		}
	}
	if u := e.Registration.URL; strings.HasPrefix(u, "http") || strings.HasPrefix(u, "/") {
		ld.Offers = &ldOffer{Type: "Offer", URL: x.abs(u)}
	}
	out, err := json.Marshal(ld)
	if err != nil {
		return ""
	}
	return string(out)
}

var icsEscaper = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)

// writeLine writes a content line folded at 75 octets (RFC 5545).
func writeLine(b *strings.Builder, line string) {
	limit := 75
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		b.WriteString(line[:cut] + "\r\n ")
		line = line[cut:]
		limit = 74
	}
	b.WriteString(line + "\r\n")
}

// ICS renders an iCalendar document for the events. Times are written in UTC;
// events without a start time are all-day entries.
func ICS(list []Event, x Export, host string, now time.Time) string {
	const utc = "20060102T150405Z"
	var b strings.Builder
	writeLine(&b, "BEGIN:VCALENDAR")
	writeLine(&b, "VERSION:2.0")
	writeLine(&b, "PRODID:-//webhull//events//EN")
	for _, e := range list {
		writeLine(&b, "BEGIN:VEVENT")
		writeLine(&b, "UID:"+e.Anchor+"@"+host)
		writeLine(&b, "DTSTAMP:"+now.UTC().Format(utc))
		if e.StartAt.IsZero() {
			writeLine(&b, "DTSTART;VALUE=DATE:"+e.Day.Format("20060102"))
		} else {
			writeLine(&b, "DTSTART:"+e.StartAt.UTC().Format(utc))
		}
		if !e.EndAt.IsZero() {
			writeLine(&b, "DTEND:"+e.EndAt.UTC().Format(utc))
		}
		writeLine(&b, "SUMMARY:"+icsEscaper.Replace(e.Title.For(x.Lang, x.DefaultLang)))
		if d := e.Description.For(x.Lang, x.DefaultLang); d != "" {
			writeLine(&b, "DESCRIPTION:"+icsEscaper.Replace(d))
		}
		var place []string
		for _, p := range []string{
			e.Location.Name, e.Location.Street,
			strings.TrimSpace(e.Location.PostalCode + " " + e.Location.City), e.Location.Country,
		} {
			if p != "" {
				place = append(place, p)
			}
		}
		if len(place) > 0 {
			writeLine(&b, "LOCATION:"+icsEscaper.Replace(strings.Join(place, ", ")))
		}
		writeLine(&b, "URL:"+x.PageURL+"#"+e.Anchor)
		writeLine(&b, "END:VEVENT")
	}
	writeLine(&b, "END:VCALENDAR")
	return b.String()
}
