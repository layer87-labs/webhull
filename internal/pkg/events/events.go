// Package events loads the event data file and answers which events are
// upcoming or past at a given instant.
package events

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/layer87-labs/webhull/internal/pkg/config"
)

// Party is an organiser or performer: a plain name, or {name, type, url}.
type Party struct {
	Name string `yaml:"name"`
	// Type is the schema.org type, "Organization" or "Person".
	Type string `yaml:"type"`
	URL  string `yaml:"url"`
}

// UnmarshalYAML accepts a scalar name or a mapping.
func (p *Party) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		p.Name = n.Value
		return nil
	}
	type plain Party
	return n.Decode((*plain)(p))
}

// Registration describes how visitors sign up.
type Registration struct {
	URL     string      `yaml:"url"`
	Label   config.Text `yaml:"label"`
	Text    config.Text `yaml:"text"`
	Contact config.Text `yaml:"contact"`
	Phones  []string    `yaml:"phones"`
	Email   string      `yaml:"email"`
	// Booking names an offer of booking.offers that is shown with the event.
	Booking string `yaml:"booking"`
}

// Location is the place of an event.
type Location struct {
	Name       string `yaml:"name"`
	Street     string `yaml:"street"`
	PostalCode string `yaml:"postalCode"`
	City       string `yaml:"city"`
	Country    string `yaml:"country"`
}

// Venue is a reusable place with defaults for the events held there.
type Venue struct {
	Location     `yaml:",inline"`
	Website      string       `yaml:"website"`
	Organiser    Party        `yaml:"organiser"`
	Registration Registration `yaml:"registration"`
}

// Event is one talk, course or workshop. After Load, venue defaults are
// merged in.
type Event struct {
	Date  string `yaml:"date"`
	Start string `yaml:"start"`
	End   string `yaml:"end"`
	// Short replaces the slugified title in the anchor.
	Short string `yaml:"short"`
	// Anchor replaces the whole anchor.
	Anchor       string       `yaml:"anchor"`
	Title        config.Text  `yaml:"title"`
	Description  config.Text  `yaml:"description"`
	Format       config.Text  `yaml:"format"`
	Free         bool         `yaml:"free"`
	Seats        int          `yaml:"seats"`
	Venue        string       `yaml:"venue"`
	Location     Location     `yaml:"location"`
	Website      string       `yaml:"website"`
	Organiser    Party        `yaml:"organiser"`
	Performer    Party        `yaml:"performer"`
	Registration Registration `yaml:"registration"`
	Flyer        string       `yaml:"flyer"`

	// Day is midnight of Date in the site time zone.
	Day time.Time `yaml:"-"`
	// StartAt and EndAt are zero when the time is not given.
	StartAt time.Time `yaml:"-"`
	EndAt   time.Time `yaml:"-"`
}

type file struct {
	Venues map[string]Venue `yaml:"venues"`
	Events []Event          `yaml:"events"`
}

// Calendar holds all events, sorted by start.
type Calendar struct {
	Location *time.Location
	Events   []Event
}

var (
	anchorPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	phonePattern  = regexp.MustCompile(`^\+?[0-9 ()/.-]+$`)
	emailPattern  = regexp.MustCompile(`^[^@\s<>"',;?&]+@[^@\s<>"',;?&]+$`)
	nonSlug       = regexp.MustCompile(`[^a-z0-9]+`)
	umlauts       = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
		"é", "e", "è", "e", "ê", "e", "à", "a", "á", "a", "ç", "c")
)

// Slugify turns a title into an anchor part.
func Slugify(s string) string {
	s = umlauts.Replace(strings.ToLower(s))
	return strings.Trim(nonSlug.ReplaceAllString(s, "-"), "-")
}

// Load reads and validates the data file. defaultLang is the language used to
// derive anchors from titles.
func Load(path string, loc *time.Location, defaultLang string) (*Calendar, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("events file: %w", err)
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("events file %s: %w", path, err)
	}

	cal := &Calendar{Location: loc, Events: f.Events}
	seen := map[string]bool{}
	for i := range cal.Events {
		e := &cal.Events[i]
		if err := e.resolve(f.Venues, loc, defaultLang); err != nil {
			return nil, fmt.Errorf("events file %s: event %d (%s %q): %w",
				path, i+1, e.Date, e.Title.For(defaultLang, ""), err)
		}
		if seen[e.Anchor] {
			return nil, fmt.Errorf("events file %s: duplicate anchor %q: set \"short\" or \"anchor\" on one of the events", path, e.Anchor)
		}
		seen[e.Anchor] = true
	}
	sort.SliceStable(cal.Events, func(i, j int) bool {
		return cal.Events[i].sortKey().Before(cal.Events[j].sortKey())
	})
	return cal, nil
}

func (e *Event) sortKey() time.Time {
	if !e.StartAt.IsZero() {
		return e.StartAt
	}
	return e.Day
}

func (e *Event) resolve(venues map[string]Venue, loc *time.Location, defaultLang string) error {
	title := e.Title.For(defaultLang, "")
	if title == "" {
		return fmt.Errorf("title is required")
	}
	day, err := time.ParseInLocation("2006-01-02", e.Date, loc)
	if err != nil {
		return fmt.Errorf("date %q must be YYYY-MM-DD", e.Date)
	}
	e.Day = day
	clock := func(key, v string) (time.Time, error) {
		if v == "" {
			return time.Time{}, nil
		}
		t, parseErr := time.Parse("15:04", v)
		if parseErr != nil {
			return time.Time{}, fmt.Errorf("%s %q must be HH:MM", key, v)
		}
		return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, loc), nil
	}
	if e.StartAt, err = clock("start", e.Start); err != nil {
		return err
	}
	if e.EndAt, err = clock("end", e.End); err != nil {
		return err
	}
	if !e.EndAt.IsZero() {
		switch {
		case e.StartAt.IsZero():
			return fmt.Errorf("end requires a start")
		case e.EndAt.Equal(e.StartAt):
			return fmt.Errorf("end must differ from start")
		case e.EndAt.Before(e.StartAt):
			// Past midnight: the event ends on the following day.
			e.EndAt = time.Date(day.Year(), day.Month(), day.Day()+1,
				e.EndAt.Hour(), e.EndAt.Minute(), 0, 0, loc)
		}
	}
	if e.Seats < 0 {
		return fmt.Errorf("seats must not be negative")
	}

	if e.Venue != "" {
		v, ok := venues[e.Venue]
		if !ok {
			return fmt.Errorf("unknown venue %q", e.Venue)
		}
		e.merge(v)
	}

	if e.Anchor == "" {
		part := e.Short
		if part == "" {
			part = title
		}
		e.Anchor = e.Date + "-" + Slugify(part)
	}
	if !anchorPattern.MatchString(e.Anchor) {
		return fmt.Errorf("anchor %q may only contain a-z, 0-9 and single hyphens", e.Anchor)
	}
	return e.validateContacts()
}

// merge fills every field the event leaves empty from the venue.
func (e *Event) merge(v Venue) {
	str := func(dst *string, src string) {
		if *dst == "" {
			*dst = src
		}
	}
	text := func(dst *config.Text, src config.Text) {
		if len(*dst) == 0 {
			*dst = src
		}
	}
	str(&e.Location.Name, v.Name)
	str(&e.Location.Street, v.Street)
	str(&e.Location.PostalCode, v.PostalCode)
	str(&e.Location.City, v.City)
	str(&e.Location.Country, v.Country)
	str(&e.Website, v.Website)
	if e.Organiser.Name == "" {
		e.Organiser = v.Organiser
	}
	r, d := &e.Registration, v.Registration
	str(&r.URL, d.URL)
	text(&r.Label, d.Label)
	text(&r.Text, d.Text)
	text(&r.Contact, d.Contact)
	if len(r.Phones) == 0 {
		r.Phones = d.Phones
	}
	str(&r.Email, d.Email)
	str(&r.Booking, d.Booking)
}

func (e *Event) validateContacts() error {
	for _, u := range []string{e.Website, e.Flyer, e.Registration.URL, e.Organiser.URL, e.Performer.URL} {
		if u != "" {
			if err := config.CheckURL(u); err != nil {
				return err
			}
		}
	}
	if m := e.Registration.Email; m != "" && !emailPattern.MatchString(m) {
		return fmt.Errorf("registration.email %q is not an e-mail address", m)
	}
	for _, p := range e.Registration.Phones {
		if !phonePattern.MatchString(p) {
			return fmt.Errorf("registration.phones %q is not a phone number", p)
		}
	}
	for _, p := range []Party{e.Organiser, e.Performer} {
		if p.Type != "" && p.Type != "Organization" && p.Type != "Person" {
			return fmt.Errorf("type %q must be Organization or Person", p.Type)
		}
	}
	return nil
}

// IsPast reports whether the event is over at now: after its end time, or,
// without an end time, once its day has passed in the site time zone.
func (e *Event) IsPast(now time.Time) bool {
	if !e.EndAt.IsZero() {
		return !now.Before(e.EndAt)
	}
	next := time.Date(e.Day.Year(), e.Day.Month(), e.Day.Day()+1, 0, 0, 0, 0, e.Day.Location())
	return !now.Before(next)
}

// Split returns upcoming events (soonest first) and past events (latest first).
func (c *Calendar) Split(now time.Time) (upcoming, past []Event) {
	for _, e := range c.Events {
		if e.IsPast(now) {
			past = append([]Event{e}, past...)
		} else {
			upcoming = append(upcoming, e)
		}
	}
	return upcoming, past
}
