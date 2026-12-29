package hours

import (
	"slices"
	"strings"
	"time"
)

// Notice is the closing period a visitor should be told about.
type Notice struct {
	From, To string // YYYY-MM-DD, inclusive
	Reason   string
	// Active reports whether the period covers today.
	Active bool
}

// Notice returns the first closing period that covers today or starts within
// leadDays, both in the schedule's time zone. Overlapping and adjacent periods
// count as one; their distinct reasons are joined with ", ". Holidays are not
// closing periods and are not considered.
func (s *Schedule) Notice(now time.Time, leadDays int) (Notice, bool) {
	y, m, d := now.In(s.Location).Date()
	noon := time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
	today := noon.Format(dateLayout)
	horizon := noon.AddDate(0, 0, leadDays).Format(dateLayout)

	for _, p := range s.closingPeriods() {
		if p.to < today {
			continue
		}
		if p.from > horizon {
			break
		}
		return Notice{From: p.from, To: p.to, Reason: strings.Join(p.reasons, ", "), Active: p.from <= today}, true
	}
	return Notice{}, false
}

type period struct {
	from, to string
	reasons  []string
}

// closingPeriods merges the closings, which are sorted by their first day.
func (s *Schedule) closingPeriods() []period {
	var out []period
	for _, c := range s.Closings {
		n := len(out)
		if n == 0 || c.From > dayAfter(out[n-1].to) {
			out = append(out, period{from: c.From, to: c.To})
			n++
		}
		p := &out[n-1]
		p.to = max(p.to, c.To)
		if c.Reason != "" && !slices.Contains(p.reasons, c.Reason) {
			p.reasons = append(p.reasons, c.Reason)
		}
	}
	return out
}

// dayAfter expects a validated date.
func dayAfter(date string) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, 1).Format(dateLayout)
}
