// Package hours reads an opening-hours document (format version 1, see
// connectors/opening-hours/README.md) and answers whether a business is open
// at a given instant.
package hours

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

// Days lists the day keys of the document, Monday first.
var Days = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// Interval is a local time range; "24:00" is the end of the day.
type Interval struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`

	fromMin, toMin int
}

// Day is one weekday of the weekly hours.
type Day struct {
	Day       string     `yaml:"day"`
	Open      bool       `yaml:"open"`
	Intervals []Interval `yaml:"intervals"`
}

// Closing is a period of whole days, first and last inclusive.
type Closing struct {
	From   string `yaml:"from"`
	To     string `yaml:"to"`
	Reason string `yaml:"reason"`
}

// Holiday is a public holiday with what applies on it.
type Holiday struct {
	Date      string     `yaml:"date"`
	Name      string     `yaml:"name"`
	Open      bool       `yaml:"open"`
	Intervals []Interval `yaml:"intervals"`
}

// Schedule is a parsed and validated document.
type Schedule struct {
	Version  int       `yaml:"version"`
	TimeZone string    `yaml:"timeZone"`
	Weekly   []Day     `yaml:"weekly"`
	Closings []Closing `yaml:"closings"`
	Holidays []Holiday `yaml:"holidays"`

	Location *time.Location `yaml:"-"`
	// Unknown lists top-level keys that were ignored.
	Unknown []string `yaml:"-"`
}

var (
	timePattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$|^24:00$`)
	knownKeys   = map[string]bool{
		"version": true, "timeZone": true, "weekly": true,
		"closings": true, "holidays": true, "holidayMode": true, "holidayState": true,
		"updatedAt": true,
	}
)

const dateLayout = "2006-01-02"

// Load reads a JSON (or YAML) document. defaultZone applies when the document
// names no time zone. Fields added in version 1 are ignored, as the format
// promises; unknown top-level keys are reported in Unknown.
func Load(path, defaultZone string) (*Schedule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("opening hours file: %w", err)
	}
	s, err := parse(data, defaultZone)
	if err != nil {
		return nil, fmt.Errorf("opening hours file %s: %w", path, err)
	}
	return s, nil
}

func parse(data []byte, defaultZone string) (*Schedule, error) {
	s := &Schedule{}
	if err := yaml.Unmarshal(data, s); err != nil {
		return nil, err
	}
	var keys map[string]any
	if err := yaml.Unmarshal(data, &keys); err != nil {
		return nil, err
	}
	for k := range keys {
		if !knownKeys[k] {
			s.Unknown = append(s.Unknown, k)
		}
	}
	sort.Strings(s.Unknown)

	if s.Version != 1 {
		return nil, fmt.Errorf("version must be 1, got %d", s.Version)
	}
	if s.TimeZone == "" {
		s.TimeZone = defaultZone
	}
	if s.TimeZone == "" {
		return nil, fmt.Errorf("timeZone is required (in the document or as site.timeZone)")
	}
	loc, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("timeZone: %w", err)
	}
	s.Location = loc

	byDay := map[string]Day{}
	for _, d := range s.Weekly {
		if _, dup := byDay[d.Day]; dup {
			return nil, fmt.Errorf("weekly: day %q is listed twice", d.Day)
		}
		if err := checkIntervals(d.Open, d.Intervals); err != nil {
			return nil, fmt.Errorf("weekly %s: %w", d.Day, err)
		}
		byDay[d.Day] = d
	}
	ordered := make([]Day, 0, len(Days))
	for _, key := range Days {
		d, ok := byDay[key]
		if !ok {
			return nil, fmt.Errorf("weekly: day %q is missing (seven days mon..sun)", key)
		}
		ordered = append(ordered, d)
	}
	if len(byDay) != len(Days) {
		return nil, fmt.Errorf("weekly: only the days mon..sun are allowed")
	}
	s.Weekly = ordered

	for _, c := range s.Closings {
		from, err1 := time.Parse(dateLayout, c.From)
		to, err2 := time.Parse(dateLayout, c.To)
		if err1 != nil || err2 != nil || to.Before(from) {
			return nil, fmt.Errorf("closings: %q to %q must be dates YYYY-MM-DD in order", c.From, c.To)
		}
	}
	for _, h := range s.Holidays {
		if _, err := time.Parse(dateLayout, h.Date); err != nil {
			return nil, fmt.Errorf("holidays: date %q must be YYYY-MM-DD", h.Date)
		}
		if err := checkIntervals(h.Open, h.Intervals); err != nil {
			return nil, fmt.Errorf("holidays %s: %w", h.Date, err)
		}
	}
	sort.SliceStable(s.Closings, func(i, j int) bool { return s.Closings[i].From < s.Closings[j].From })
	sort.SliceStable(s.Holidays, func(i, j int) bool { return s.Holidays[i].Date < s.Holidays[j].Date })
	return s, nil
}

func minutes(v string) int {
	h, _ := strconv.Atoi(v[:2])
	m, _ := strconv.Atoi(v[3:])
	return h*60 + m
}

func checkIntervals(open bool, list []Interval) error {
	if !open {
		return nil
	}
	if len(list) == 0 {
		return fmt.Errorf("open day without intervals")
	}
	for i := range list {
		iv := &list[i]
		if !timePattern.MatchString(iv.From) || !timePattern.MatchString(iv.To) {
			return fmt.Errorf("interval %q-%q must use HH:MM", iv.From, iv.To)
		}
		iv.fromMin, iv.toMin = minutes(iv.From), minutes(iv.To)
		if iv.toMin <= iv.fromMin {
			return fmt.Errorf("interval %s-%s must end after it starts (split over midnight: ...-24:00 and 00:00-...)", iv.From, iv.To)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].fromMin < list[j].fromMin })
	for i := 1; i < len(list); i++ {
		if list[i].fromMin < list[i-1].toMin {
			return fmt.Errorf("intervals overlap at %s", list[i].From)
		}
	}
	return nil
}

// ClosingOn returns the closing period that covers date (YYYY-MM-DD).
func (s *Schedule) ClosingOn(date string) (Closing, bool) {
	for _, c := range s.Closings {
		if c.From <= date && date <= c.To {
			return c, true
		}
	}
	return Closing{}, false
}

// intervalsOn applies the precedence closing, holiday, weekly hours.
func (s *Schedule) intervalsOn(day time.Time) []Interval {
	date := day.Format(dateLayout)
	if _, ok := s.ClosingOn(date); ok {
		return nil
	}
	for _, h := range s.Holidays {
		if h.Date == date {
			if h.Open {
				return h.Intervals
			}
			return nil
		}
	}
	d := s.Weekly[(int(day.Weekday())+6)%7]
	if d.Open {
		return d.Intervals
	}
	return nil
}

// Status is the state at one instant.
type Status struct {
	Open bool
	// Until is the closing time when open, the next opening when closed.
	// Zero when there is no change within the look-ahead.
	Until time.Time
	// Reason is the reason of a closing period that covers today.
	Reason string
}

// lookAhead bounds the search for the next opening.
const lookAhead = 400

// At returns the status at now.
func (s *Schedule) At(now time.Time) Status {
	local := now.In(s.Location)
	y, m, d := local.Date()
	day := func(i int) time.Time { return time.Date(y, m, d+i, 12, 0, 0, 0, s.Location) }
	instant := func(i, min int) time.Time { return time.Date(y, m, d+i, min/60, min%60, 0, 0, s.Location) }

	var st Status
	if c, ok := s.ClosingOn(local.Format(dateLayout)); ok {
		st.Reason = c.Reason
	}
	for i := 0; i <= lookAhead; i++ {
		for _, iv := range s.intervalsOn(day(i)) {
			start, end := instant(i, iv.fromMin), instant(i, iv.toMin)
			if !end.After(now) {
				continue
			}
			if start.After(now) {
				st.Until = start
				return st
			}
			st.Open, st.Until = true, s.openUntil(day, instant, i, iv.toMin)
			return st
		}
	}
	return st
}

// openUntil follows touching intervals, on the same day and over midnight,
// from an opening that ends at minute end of day i. It returns the zero time
// when the business does not close within the look-ahead.
func (s *Schedule) openUntil(day func(int) time.Time, instant func(int, int) time.Time, i, end int) time.Time {
	for j := i; j <= lookAhead; j++ {
		if j > i {
			end = 0
		}
		// Intervals are sorted and do not overlap.
		for _, iv := range s.intervalsOn(day(j)) {
			if iv.fromMin == end {
				end = iv.toMin
			}
		}
		if end == 0 {
			// Nothing continues from midnight: closed at the end of day j-1.
			return instant(j, 0)
		}
		if end != 24*60 {
			return instant(j, end)
		}
	}
	return time.Time{}
}
