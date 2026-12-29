package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/layer87-labs/webhull/internal/app/templates"
	"github.com/layer87-labs/webhull/internal/pkg/events"
	"github.com/layer87-labs/webhull/internal/pkg/hours"
	"github.com/layer87-labs/webhull/internal/pkg/i18n"
	"github.com/layer87-labs/webhull/internal/pkg/pages"
)

// initFeatures loads the event and opening hours data and checks every feature
// marker and booking reference, so that mistakes fail the start.
func (s *Server) initFeatures() error {
	if f := s.cfg.Events.File; f != "" {
		loc, err := time.LoadLocation(s.cfg.Site.TimeZone)
		if err != nil {
			return fmt.Errorf("site.timeZone: %w", err)
		}
		if s.Events, err = events.Load(f, loc, s.cfg.I18n.DefaultLanguage); err != nil {
			return err
		}
		for _, lang := range s.cfg.I18n.Languages {
			if s.pageByID(s.cfg.Events.Page, lang) == nil {
				return fmt.Errorf("events.page: no page with id %q for language %q", s.cfg.Events.Page, lang)
			}
		}
		for _, e := range s.Events.Events {
			if b := e.Registration.Booking; b != "" {
				if _, ok := s.cfg.Booking.Offers[b]; !ok {
					return fmt.Errorf("events file %s: event %q: unknown booking offer %q", f, e.Anchor, b)
				}
			}
		}
		if err := s.checkCalendarRoutes(); err != nil {
			return err
		}
		if p := s.cfg.PathGate.PathPrefix; p == "/events.ics" || p == "/calendar" || strings.HasPrefix(p, "/calendar/") {
			return fmt.Errorf("pathGate.pathPrefix %q collides with the calendar routes of the events feature", p)
		}
	}

	if f := s.cfg.OpeningHours.File; f != "" {
		var err error
		if s.Hours, err = hours.Load(f, s.cfg.Site.TimeZone); err != nil {
			return err
		}
		if len(s.Hours.Unknown) > 0 {
			s.logger.Warn("opening hours file has unknown keys, they are ignored",
				zap.String("file", f), zap.Strings("keys", s.Hours.Unknown))
		}
	}

	if o := s.cfg.OpeningHours; o.URL != "" {
		s.hoursRemote = hours.NewRemote(o.URL, s.cfg.Site.TimeZone, hours.RemoteOptions{
			Refresh: o.Refresh, Timeout: o.Timeout, StaleWhileError: o.StaleWhileError,
		}, s.logger)
	}

	if err := s.checkMarkers(); err != nil {
		return err
	}
	// Started last: a failed start leaves no goroutine behind.
	if s.hoursRemote != nil {
		s.hoursRemote.Start()
	}
	return nil
}

// hoursConfigured reports whether a source of opening hours is configured,
// even if it has no data at the moment.
func (s *Server) hoursConfigured() bool { return s.Hours != nil || s.hoursRemote != nil }

// schedule returns the current opening hours, or nil.
func (s *Server) schedule() *hours.Schedule {
	if s.hoursRemote != nil {
		return s.hoursRemote.Current()
	}
	return s.Hours
}

// checkCalendarRoutes rejects pages and redirects that claim a calendar
// route, which the router would otherwise answer with a panic. "/calendar"
// itself stays free for a page.
func (s *Server) checkCalendarRoutes() error {
	routes := map[string]bool{"events.ics": true}
	for _, e := range s.Events.Events {
		routes["calendar/"+e.Anchor+".ics"] = true
	}
	for _, slug := range s.Pages.Slugs() {
		if routes[slug] {
			return fmt.Errorf("page slug %q collides with a calendar route of the events feature", slug)
		}
	}
	for _, r := range s.Redirects.Rules() {
		if r.From == "/events.ics" || strings.HasPrefix(r.From, "/events.ics/") || strings.HasPrefix(r.From, "/calendar/") {
			return fmt.Errorf("redirects: from %q is reserved for the calendar files of the events feature", r.From)
		}
	}
	return nil
}

// pageTexts returns every raw HTML string of a page that may carry markers.
func pageTexts(p *pages.Page) []string {
	var out []string
	for _, v := range p.Content {
		out = append(out, v)
	}
	for _, sec := range p.Sections {
		out = append(out, sec.Title, sec.Body)
	}
	return out
}

func (s *Server) checkMarkers() error {
	for _, p := range s.Pages.All() {
		for _, text := range pageTexts(p) {
			for _, m := range templates.FeatureMarker.FindAllStringSubmatch(text, -1) {
				feature, name := m[1], m[2]
				var known bool
				switch feature {
				case "events":
					known = s.Events == nil || slices.Contains(templates.EventBlocks, name)
				case "hours":
					// "hours" without a native file may be an ordinary comment.
					known = !s.hoursConfigured() || slices.Contains(templates.HoursBlocks, name)
				case "booking":
					_, ok := s.cfg.Booking.Offers[name]
					known = ok || len(s.cfg.Booking.Offers) == 0
				}
				if !known {
					return fmt.Errorf("page %q (%s): unknown marker %q", p.ID, p.Language, m[0])
				}
			}
		}
	}
	return nil
}

func (s *Server) pageByID(id, lang string) *pages.Page {
	for _, p := range s.Pages.All() {
		if p.ID == id && p.Language.String() == lang {
			return p
		}
	}
	return nil
}

func (s *Server) eventsPath(lang string) string {
	p := s.pageByID(s.cfg.Events.Page, lang)
	if p == nil {
		return "/"
	}
	return "/" + p.Slug
}

func (s *Server) baseURL() string { return strings.TrimRight(s.cfg.Site.BaseURL, "/") }

func (s *Server) eventExport(lang string) events.Export {
	return events.Export{
		Lang:        lang,
		DefaultLang: s.cfg.I18n.DefaultLanguage,
		PageURL:     s.baseURL() + s.eventsPath(lang),
		BaseURL:     s.baseURL(),
	}
}

func (s *Server) blockRenderer(ctx context.Context, data *templates.PageData) *templates.BlockRenderer {
	lang := data.LangCode()
	r := &templates.BlockRenderer{
		Ctx:         ctx,
		Lang:        lang,
		DefaultLang: s.cfg.I18n.DefaultLanguage,
		Now:         s.now(),
		UI:          data.UI,
		Events:      s.Events,
		Hours:       s.schedule(),
		HasHours:    s.hoursConfigured(),
		Booking:     s.cfg.Booking,
	}
	if s.Events != nil {
		r.EventsURL = s.eventsPath(lang)
	}
	return r
}

// applyFooterHours adds the opening hours to the footer when configured.
func (s *Server) applyFooterHours(r *templates.BlockRenderer, data *templates.PageData) {
	if r.Hours == nil || !s.cfg.OpeningHours.Footer {
		return
	}
	status, _ := r.Block("hours", "status")
	table, _ := r.Block("hours", "table")
	data.FooterHoursTitle = r.FooterHoursTitle()
	data.FooterHours = status + table
}

// applyNotice adds the closure notice when a closing period is due.
func (s *Server) applyNotice(data *templates.PageData) {
	cfg := s.cfg.OpeningHours.Notice
	if !cfg.Enabled {
		return
	}
	schedule := s.schedule()
	if schedule == nil {
		return
	}
	if n, ok := schedule.Notice(s.now(), cfg.Lead()); ok {
		data.Notice = templates.NewNotice(cfg, data.UI.Hours, n, data.LangCode(), s.cfg.I18n.DefaultLanguage)
	}
}

// applyFeatures wires the native blocks and structured data into a page.
func (s *Server) applyFeatures(ctx context.Context, data *templates.PageData) {
	if s.Events == nil && !s.hoursConfigured() && len(s.cfg.Booking.Offers) == 0 {
		return
	}
	r := s.blockRenderer(ctx, data)
	data.Block = r.Block
	data.Scripts = r.Scripts
	s.applyFooterHours(r, data)

	// Meta.JSONLD may share its backing array with configuration.
	ld := slices.Clone(data.Meta.JSONLD)
	if r.Hours != nil && !s.cfg.OpeningHours.Schema.Disabled {
		schema := s.cfg.OpeningHours.Schema
		ld = append(ld, r.Hours.JSONLD(hours.Entity{
			Type: schema.Type, ID: schema.ID, Name: s.cfg.Site.Name, URL: s.baseURL() + "/",
		}, r.Now))
	}
	if s.Events != nil && listsEvents(data.Page) {
		upcoming, _ := s.Events.Split(r.Now)
		x := s.eventExport(r.Lang)
		for i := range upcoming {
			ld = append(ld, upcoming[i].JSONLD(x))
		}
	}
	data.Meta.JSONLD = ld
}

// listsEvents reports whether the page shows the upcoming events.
func listsEvents(p *pages.Page) bool {
	for _, text := range pageTexts(p) {
		for _, m := range templates.FeatureMarker.FindAllStringSubmatch(text, -1) {
			if m[1] == "events" && (m[2] == "list" || m[2] == "upcoming") {
				return true
			}
		}
	}
	return false
}

// setupFeatureRoutes registers the calendar feed and one file per event.
func (s *Server) setupFeatureRoutes(router gin.IRouter) {
	if s.Events == nil {
		return
	}
	feed := s.handleICS(s.Events.Events, "events")
	router.GET("/events.ics", feed)
	router.HEAD("/events.ics", feed)
	for _, e := range s.Events.Events {
		h := s.handleICS([]events.Event{e}, e.Anchor)
		router.GET("/calendar/"+e.Anchor+".ics", h)
		router.HEAD("/calendar/"+e.Anchor+".ics", h)
	}
}

func (s *Server) handleICS(list []events.Event, filename string) gin.HandlerFunc {
	host := "localhost"
	if u, err := url.Parse(s.cfg.Site.BaseURL); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	return func(c *gin.Context) {
		lang := c.Query("lang")
		if !slices.Contains(s.cfg.I18n.Languages, lang) {
			lang = s.cfg.I18n.DefaultLanguage
		}
		body := events.ICS(list, s.eventExport(i18n.Language(lang).String()), host, s.now())
		// DTSTAMP changes per request and must not defeat revalidation.
		var stable strings.Builder
		for _, line := range strings.SplitAfter(body, "\r\n") {
			if !strings.HasPrefix(line, "DTSTAMP:") {
				stable.WriteString(line)
			}
		}
		hash := sha256.Sum256([]byte(stable.String()))
		etag := fmt.Sprintf(`"%x"`, hash[:8])
		c.Header("ETag", etag)
		c.Header("Content-Disposition", `attachment; filename="`+filename+`.ics"`)
		if c.GetHeader("If-None-Match") == etag {
			c.Status(http.StatusNotModified)
			return
		}
		c.Data(http.StatusOK, "text/calendar; charset=utf-8", []byte(body))
	}
}
