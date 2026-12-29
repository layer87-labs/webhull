package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Text is a user-visible string that is either language independent (a plain
// scalar) or given per language code ({de: "...", en: "..."}).
type Text map[string]string

// UnmarshalYAML accepts a scalar or a language map.
func (t *Text) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Value == "" {
			return nil
		}
		*t = Text{"": n.Value}
		return nil
	case yaml.MappingNode:
		m := map[string]string{}
		if err := n.Decode(&m); err != nil {
			return err
		}
		*t = m
		return nil
	default:
		return fmt.Errorf("line %d: expected a string or a language map", n.Line)
	}
}

// For returns the text for lang, falling back to the language independent
// value and then to the fallback language.
func (t Text) For(lang, fallback string) string {
	for _, k := range []string{lang, "", fallback} {
		if v := t[k]; v != "" {
			return v
		}
	}
	return ""
}

// EventsConfig enables the native events feature.
type EventsConfig struct {
	// File is the YAML or JSON data file with venues and events, relative to
	// the file that declares it. Empty disables the feature.
	File string `yaml:"file"`
	// Page is the id of the page that lists the events. Event URLs are that
	// page plus "#<anchor>".
	Page string `yaml:"page"`
}

// OpeningHoursConfig enables the native opening hours feature.
type OpeningHoursConfig struct {
	// File is a document in the opening-hours format, version 1 (see
	// connectors/opening-hours/README.md). Empty disables the feature.
	File string `yaml:"file"`
	// URL serves the same document over http(s). It is fetched in the
	// background and excludes File. Empty disables it.
	URL string `yaml:"url"`
	// Refresh is the fetch interval of URL. Default: 15m.
	Refresh time.Duration `yaml:"refresh"`
	// Timeout bounds one fetch of URL. Default: 8s.
	Timeout time.Duration `yaml:"timeout"`
	// StaleWhileError is how long the last good document of URL is used while
	// fetching fails. Default: 168h.
	StaleWhileError time.Duration `yaml:"staleWhileError"`
	// Notice announces closing periods on every page.
	Notice HoursNoticeConfig `yaml:"notice"`
	// Footer renders the status and the weekly table in the site footer.
	Footer bool `yaml:"footer"`
	// Schema configures the schema.org entity that carries the hours.
	Schema HoursSchemaConfig `yaml:"schema"`
}

// Positions of the closure notice relative to the header.
const (
	NoticeBelow = "below"
	NoticeAbove = "above"
)

// HoursNoticeConfig configures the site-wide closure notice.
type HoursNoticeConfig struct {
	Enabled bool `yaml:"enabled"`
	// LeadDays is how many days ahead a closing period is announced; 0 shows
	// it only while it is active. Default: 14.
	LeadDays *int `yaml:"leadDays"`
	// Text is shown while the period is active, UpcomingText before. "{from}",
	// "{to}" and "{reason}" are replaced.
	Text         Text `yaml:"text"`
	UpcomingText Text `yaml:"upcomingText"`
	// Position is "below" (default) or "above" the header.
	Position string `yaml:"position"`
	// Dismissible adds a close button that hides the notice for the browser
	// session.
	Dismissible bool `yaml:"dismissible"`
}

// DefaultLeadDays applies when notice.leadDays is not set.
const DefaultLeadDays = 14

// Lead returns the effective lead time in days.
func (n HoursNoticeConfig) Lead() int {
	if n.LeadDays == nil {
		return DefaultLeadDays
	}
	return *n.LeadDays
}

// validateOpeningHours checks the source and notice settings.
func validateOpeningHours(o OpeningHoursConfig) error {
	if o.File != "" && o.URL != "" {
		return fmt.Errorf("openingHours: set either file or url, not both")
	}
	if o.URL != "" {
		u, err := url.Parse(o.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("openingHours.url must be an absolute http(s) URL")
		}
	}
	if o.Refresh < 0 || o.Timeout < 0 || o.StaleWhileError < 0 {
		return fmt.Errorf("openingHours: refresh, timeout and staleWhileError must not be negative")
	}
	if o.Notice.Lead() < 0 {
		return fmt.Errorf("openingHours.notice.leadDays must not be negative")
	}
	switch o.Notice.Position {
	case "", NoticeBelow, NoticeAbove:
	default:
		return fmt.Errorf("openingHours.notice.position %q must be \"below\" or \"above\"", o.Notice.Position)
	}
	return nil
}

// HoursSchemaConfig describes the schema.org entity for the opening hours.
type HoursSchemaConfig struct {
	Disabled bool `yaml:"disabled"`
	// Type is the schema.org type. Default: LocalBusiness.
	Type string `yaml:"type"`
	// ID is an optional "@id" to merge with an entity declared elsewhere.
	ID string `yaml:"id"`
}

// Booking embed types.
const (
	BookingLink      = "link"
	BookingIframe    = "iframe"
	BookingComponent = "component"
)

// BookingConfig declares external booking or registration offers.
type BookingConfig struct {
	// FrameOrigins are added to CSP frame-src. Every iframe URL must use one.
	FrameOrigins []string `yaml:"frameOrigins"`
	// ScriptOrigins are added to CSP script-src. Every component script must use one.
	ScriptOrigins []string `yaml:"scriptOrigins"`
	// ConnectOrigins are added to CSP connect-src, for web components that call an API.
	ConnectOrigins []string `yaml:"connectOrigins"`
	// Offers are referenced by name from "<!-- booking: name -->" markers and events.
	Offers map[string]BookingOffer `yaml:"offers"`
}

// BookingOffer is one external booking page.
type BookingOffer struct {
	// Type is link (default), iframe or component.
	Type string `yaml:"type"`
	// URL is the booking page; it is also the fallback link of embeds.
	URL string `yaml:"url"`
	// Label is the link text.
	Label Text `yaml:"label"`
	// Title is the iframe title attribute.
	Title Text `yaml:"title"`
	// Height is the iframe height in pixels. Default: 700.
	Height int `yaml:"height"`
	// Script, Module, Element and Attributes describe a web component.
	Script     string            `yaml:"script"`
	Module     bool              `yaml:"module"`
	Element    string            `yaml:"element"`
	Attributes map[string]string `yaml:"attributes"`
}

// EventsUI overrides the built-in event strings.
type EventsUI struct {
	Upcoming     string `yaml:"upcoming,omitempty"`
	Past         string `yaml:"past,omitempty"`
	None         string `yaml:"none,omitempty"`
	Next         string `yaml:"next,omitempty"`
	Free         string `yaml:"free,omitempty"`
	Organiser    string `yaml:"organiser,omitempty"`
	Speaker      string `yaml:"speaker,omitempty"`
	Seats        string `yaml:"seats,omitempty"` // "{n}" is the number
	Register     string `yaml:"register,omitempty"`
	Phone        string `yaml:"phone,omitempty"`
	Email        string `yaml:"email,omitempty"`
	Flyer        string `yaml:"flyer,omitempty"`
	Website      string `yaml:"website,omitempty"`
	AddCalendar  string `yaml:"addToCalendar,omitempty"`
	Subscribe    string `yaml:"subscribe,omitempty"`
	Details      string `yaml:"details,omitempty"`
	TimeSuffix   string `yaml:"timeSuffix,omitempty"`
	OpensNewPage string `yaml:"opensNewPage,omitempty"`
}

// HoursUI overrides the built-in opening hours strings. "{time}" and "{day}"
// are replaced.
type HoursUI struct {
	Caption       string `yaml:"caption,omitempty"`
	OpenNow       string `yaml:"openNow,omitempty"`
	OpenUntil     string `yaml:"openUntil,omitempty"`
	Closed        string `yaml:"closed,omitempty"`
	ClosedUntil   string `yaml:"closedUntil,omitempty"`
	Today         string `yaml:"today,omitempty"`
	Tomorrow      string `yaml:"tomorrow,omitempty"`
	TodayMarker   string `yaml:"todayMarker,omitempty"`
	ClosedDay     string `yaml:"closedDay,omitempty"`
	Closures      string `yaml:"closures,omitempty"`
	Holidays      string `yaml:"holidays,omitempty"`
	TimeSuffix    string `yaml:"timeSuffix,omitempty"`
	OnDay         string `yaml:"onDay,omitempty"` // "on {day}"
	HeadingFooter string `yaml:"footerHeading,omitempty"`
	NoticeLabel   string `yaml:"noticeLabel,omitempty"`
	NoticeDismiss string `yaml:"noticeDismiss,omitempty"`
}

// BookingUI overrides the built-in booking strings.
type BookingUI struct {
	Label      string `yaml:"label,omitempty"`
	OpenInPage string `yaml:"openInPage,omitempty"`
}

var (
	elementPattern   = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)
	attributePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// CheckURL accepts absolute http(s), mailto and tel URLs and site-local paths
// ("/static/flyer.pdf"). Everything else, such as javascript: or
// protocol-relative URLs, is rejected.
func CheckURL(raw string) error {
	if strings.ContainsAny(raw, " \t\r\n\\\"'<>") {
		return fmt.Errorf("URL %q contains characters that are not allowed", raw)
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("URL %q: %w", raw, err)
	}
	switch u.Scheme {
	case "http", "https":
		if u.Host != "" {
			return nil
		}
	case "mailto", "tel":
		if u.Opaque != "" {
			return nil
		}
	}
	return fmt.Errorf("URL %q must be http(s), mailto, tel or a path starting with \"/\"", raw)
}

// originOf returns scheme://host of an absolute URL.
func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

var originPattern = regexp.MustCompile(`^(https://[a-z0-9.-]+|http://(localhost|127\.0\.0\.1))(:[0-9]+)?$`)

func checkOrigins(key string, origins []string) (map[string]bool, error) {
	set := map[string]bool{}
	for _, o := range origins {
		if !originPattern.MatchString(o) {
			return nil, fmt.Errorf("booking.%s: %q must be a lower-case https origin without path (http only for localhost)", key, o)
		}
		set[o] = true
	}
	return set, nil
}

// validateBooking checks offers against the origin allow lists.
func validateBooking(b BookingConfig) error {
	frames, err := checkOrigins("frameOrigins", b.FrameOrigins)
	if err != nil {
		return err
	}
	scripts, err := checkOrigins("scriptOrigins", b.ScriptOrigins)
	if err != nil {
		return err
	}
	if _, err := checkOrigins("connectOrigins", b.ConnectOrigins); err != nil {
		return err
	}
	for name, o := range b.Offers {
		fail := func(format string, args ...any) error {
			return fmt.Errorf("booking.offers.%s: "+format, append([]any{name}, args...)...)
		}
		if o.URL == "" {
			return fail("url is required")
		}
		if err := CheckURL(o.URL); err != nil {
			return fail("%w", err)
		}
		switch o.Type {
		case "", BookingLink:
		case BookingIframe:
			if !frames[originOf(o.URL)] {
				return fail("the origin of url must be listed in booking.frameOrigins")
			}
			if len(o.Title) == 0 {
				return fail("title is required for an iframe")
			}
			if o.Height < 0 {
				return fail("height must not be negative")
			}
		case BookingComponent:
			if !scripts[originOf(o.Script)] {
				return fail("script must be an absolute URL whose origin is listed in booking.scriptOrigins")
			}
			if err := CheckURL(o.Script); err != nil {
				return fail("%w", err)
			}
			if !elementPattern.MatchString(o.Element) {
				return fail("element %q must be a custom element name such as \"booking-widget\"", o.Element)
			}
			for attr := range o.Attributes {
				if !attributePattern.MatchString(attr) || strings.HasPrefix(attr, "on") || attr == "style" {
					return fail("attribute %q is not allowed", attr)
				}
			}
		default:
			return fail("unknown type %q (link, iframe or component)", o.Type)
		}
	}
	return nil
}
