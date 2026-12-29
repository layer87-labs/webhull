package hours

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Defaults of RemoteOptions.
const (
	DefaultRefresh         = 15 * time.Minute
	DefaultTimeout         = 8 * time.Second
	DefaultStaleWhileError = 168 * time.Hour

	// maxStartupWait bounds the first fetch, which delays the server start.
	maxStartupWait = 5 * time.Second
	maxDocument    = 1 << 20
)

// RemoteOptions configures a Remote. Zero values mean the defaults.
type RemoteOptions struct {
	Refresh         time.Duration
	Timeout         time.Duration
	StaleWhileError time.Duration
}

// Remote keeps the document behind a URL up to date in the background. Reading
// it never triggers a request.
type Remote struct {
	url, zone string
	opts      RemoteOptions
	client    *http.Client
	logger    *zap.Logger
	now       func() time.Time

	mu       sync.RWMutex
	schedule *Schedule
	fetched  time.Time // last successful fetch
	failing  bool

	unknown string // keys already reported; only used by the fetching goroutine

	cancel context.CancelFunc
	done   chan struct{}
}

// NewRemote prepares a source for rawURL; Start begins fetching. defaultZone
// applies when the document names no time zone.
func NewRemote(rawURL, defaultZone string, opts RemoteOptions, logger *zap.Logger) *Remote {
	if opts.Refresh <= 0 {
		opts.Refresh = DefaultRefresh
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.StaleWhileError <= 0 {
		opts.StaleWhileError = DefaultStaleWhileError
	}
	return &Remote{
		url: rawURL, zone: defaultZone, opts: opts,
		client: &http.Client{}, logger: logger, now: time.Now,
	}
}

// Start fetches the document once, waiting a bounded time, and then refreshes
// it until Stop is called. A failing source is not an error.
func (r *Remote) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel, r.done = cancel, make(chan struct{})
	r.refresh(ctx, min(r.opts.Timeout, maxStartupWait))
	go func() {
		defer close(r.done)
		ticker := time.NewTicker(r.opts.Refresh)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.refresh(ctx, r.opts.Timeout)
			}
		}
	}()
}

// Stop ends the background refresh and waits for it. It may be called twice.
func (r *Remote) Stop() {
	if r.cancel == nil {
		return
	}
	r.cancel()
	<-r.done
}

// Current returns the last good document, or nil when there is none or the
// source has been failing for longer than StaleWhileError. The result must not
// be modified.
func (r *Remote) Current() *Schedule {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.failing && r.now().Sub(r.fetched) > r.opts.StaleWhileError {
		return nil
	}
	return r.schedule
}

func (r *Remote) refresh(ctx context.Context, timeout time.Duration) {
	s, err := r.fetch(ctx, timeout)
	if ctx.Err() != nil {
		return
	}

	r.mu.Lock()
	wasFailing := r.failing
	r.failing = err != nil
	if err == nil {
		r.schedule, r.fetched = s, r.now()
	}
	r.mu.Unlock()

	source := zap.String("url", redact(r.url))
	switch {
	case err != nil && !wasFailing:
		r.logger.Warn("opening hours source failed, keeping the last good document while it is not too old",
			source, zap.Error(err))
	case err != nil:
		r.logger.Debug("opening hours source still failing", source, zap.Error(err))
	case wasFailing:
		r.logger.Info("opening hours source recovered", source)
	}
	if err == nil {
		if keys := strings.Join(s.Unknown, ","); keys != r.unknown {
			r.unknown = keys
			if keys != "" {
				r.logger.Warn("opening hours document has unknown keys, they are ignored",
					source, zap.Strings("keys", s.Unknown))
			}
		}
	}
}

func (r *Remote) fetch(ctx context.Context, timeout time.Duration) (*Schedule, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, errors.New("invalid url")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		// *url.Error repeats the URL, which may carry credentials.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDocument+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDocument {
		return nil, fmt.Errorf("document is larger than %d bytes", maxDocument)
	}
	return parse(data, r.zone)
}

// redact keeps scheme and host of a URL for logging; credentials can be in
// any other part, the path included.
func redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
