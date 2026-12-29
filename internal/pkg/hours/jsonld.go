package hours

import (
	"encoding/json"
	"strings"
	"time"
)

var schemaDays = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

type spec struct {
	Type         string   `json:"@type"`
	DayOfWeek    []string `json:"dayOfWeek,omitempty"`
	Opens        string   `json:"opens"`
	Closes       string   `json:"closes"`
	ValidFrom    string   `json:"validFrom,omitempty"`
	ValidThrough string   `json:"validThrough,omitempty"`
}

// Entity is the schema.org entity that carries the hours.
type Entity struct {
	Type string
	ID   string
	Name string
	URL  string
}

// schemaTime writes 24:00 as 23:59, the usual notation for schema.org.
func schemaTime(v string) string {
	if v == "24:00" {
		return "23:59"
	}
	return v
}

// JSONLD returns openingHoursSpecification and, for closings and holidays that
// are not over at now, specialOpeningHoursSpecification.
func (s *Schedule) JSONLD(e Entity, now time.Time) string {
	today := now.In(s.Location).Format(dateLayout)

	var weekly []spec
	index := map[string]int{}
	for i, d := range s.Weekly {
		if !d.Open {
			continue
		}
		for _, iv := range d.Intervals {
			key := iv.From + "-" + iv.To
			n, ok := index[key]
			if !ok {
				n = len(weekly)
				index[key] = n
				weekly = append(weekly, spec{
					Type:  "OpeningHoursSpecification",
					Opens: schemaTime(iv.From), Closes: schemaTime(iv.To),
				})
			}
			weekly[n].DayOfWeek = append(weekly[n].DayOfWeek, "https://schema.org/"+schemaDays[i])
		}
	}

	var special []spec
	closed := func(from, to string) spec {
		return spec{Type: "OpeningHoursSpecification", Opens: "00:00", Closes: "00:00", ValidFrom: from, ValidThrough: to}
	}
	for _, c := range s.Closings {
		if c.To >= today {
			special = append(special, closed(c.From, c.To))
		}
	}
	for _, h := range s.Holidays {
		if h.Date < today {
			continue
		}
		if _, ok := s.ClosingOn(h.Date); ok {
			continue
		}
		if !h.Open {
			special = append(special, closed(h.Date, h.Date))
			continue
		}
		for _, iv := range h.Intervals {
			special = append(special, spec{
				Type:  "OpeningHoursSpecification",
				Opens: schemaTime(iv.From), Closes: schemaTime(iv.To), ValidFrom: h.Date, ValidThrough: h.Date,
			})
		}
	}

	if e.Type = strings.TrimSpace(e.Type); e.Type == "" {
		e.Type = "LocalBusiness"
	}
	out, err := json.Marshal(struct {
		Context string `json:"@context"`
		Type    string `json:"@type"`
		ID      string `json:"@id,omitempty"`
		Name    string `json:"name"`
		URL     string `json:"url"`
		Weekly  []spec `json:"openingHoursSpecification,omitempty"`
		Special []spec `json:"specialOpeningHoursSpecification,omitempty"`
	}{"https://schema.org", e.Type, e.ID, e.Name, e.URL, weekly, special})
	if err != nil {
		return ""
	}
	return string(out)
}
