---
sidebar_position: 9
title: Opening hours
---

# Opening hours and closures

Weekly hours, closing periods and holidays from a local file or a URL, with a status computed on the
server for every request: "Open now · closes at 17:00" or "Closed · opens tomorrow at
09:00". No JavaScript is needed, and the answer cannot go stale: pages are sent with
`Cache-Control: no-cache` and an ETag of the rendered content.

## Configuration

```yaml
openingHours:
  file: "hours.json"        # relative to pages.yaml; or url, not both
  footer: true              # status and weekly table in the footer
  schema:
    type: "LocalBusiness"   # schema.org type (default)
    id: "https://example.com/#business"  # optional, merges with your own JSON-LD entity
    disabled: false
```

The file uses the opening-hours document format, version 1, described in
[`connectors/opening-hours/README.md`](https://github.com/layer87-labs/webhull/blob/main/connectors/opening-hours/README.md):
`version`, `timeZone` (default `site.timeZone`), `weekly` (all seven days), `closings`,
`holidays`. Intervals end at `24:00` at the latest; hours that pass midnight are split into
`…-24:00` and `00:00-…`. A closing period wins over a holiday, a holiday over the weekly
hours. Invalid data in a local file stops the start; unknown top-level keys are logged.

## Loading from a URL

```yaml
openingHours:
  url: "${HOURS_URL:}"      # empty disables the feature
  refresh: 15m              # fetch interval (default)
  timeout: 8s               # per fetch (default)
  staleWhileError: 168h     # keep the last good document this long (default)
```

The server fetches the document, never the visitor's browser, and never during a request:
once at startup (waiting at most 5 seconds) and then every `refresh`. The answer must be
status 200, a valid version 1 document of at most 1 MiB. While fetching fails, the last
good document stays in use for up to `staleWhileError` since the last success. Without
data, the hours blocks, the footer block, the JSON-LD and the notice render nothing; the
server starts and serves its pages as usual and logs one warning per outage.

Setting both `file` and `url` is a startup error.

With a split configuration the keys of `openingHours` are merged: for example `url` in the
operational config and `notice` in `pages.yaml`. Where both files set a key, `pages.yaml`
wins; `notice` and `schema` are taken as a whole.

## Closure notice

A notice on every page that uses the site layout (including the 404, legal and contact
pages, not the access gate) while a closing period of `closings` is active or about to
start. Holidays are not announced. It works with `file` and `url`.

```yaml
openingHours:
  url: "${HOURS_URL:}"
  notice:
    enabled: true
    leadDays: 14            # default; 0 shows it only while active
    position: below         # "below" (default) or "above" the header
    dismissible: false      # default; a close button, remembered for the browser session
    text:                   # while active
      de: "Betriebsferien vom {from} bis {to} ({reason})."
      en: "Closed for holidays from {from} to {to} ({reason})."
    upcomingText:           # before it starts
      de: "Betriebsferien ab {from} bis {to} ({reason})."
      en: "Closed for holidays from {from} to {to} ({reason})."
```

- Days are counted in the time zone of the document. The notice appears `leadDays` before
  the first day and disappears after the last day.
- Overlapping and adjacent periods are one notice from the first to the last day, with
  their distinct reasons joined by ", ". Of several separate periods only the next one is
  shown.
- `text` and `upcomingText` are a string or a language map. Built-in texts and date formats
  exist in German and English; other languages use the English ones unless configured.
- `{from}`, `{to}` and `{reason}` are replaced. For a one-day period `{from}` and `{to}`
  are the same date (the built-in texts have their own wording). An empty reason also
  removes the brackets or the separator around `{reason}`.
- A dismissal covers one period in one state: the notice shows again when the announced
  closure starts, and for the next closing period. Without
  JavaScript the notice has no close button.
- With `position: above` the notice scrolls away and the header then sticks to the top;
  this overrides a `position` set on `.nav`. Style it with `.wh-notice`.

Pages are revalidated on every visit (`Cache-Control: no-cache` with an ETag of the rendered
page), so a changed or expired notice is never served from a cache.

## Blocks

| Marker | Renders |
|---|---|
| `<!-- hours: status -->` | Open now / closed until |
| `<!-- hours: table -->` | Weekly table, today marked |
| `<!-- hours: block -->` | Status, table, upcoming closures and the holidays of the next 60 days |

Every page carries `openingHoursSpecification` and, for closures and holidays that are not
over, `specialOpeningHoursSpecification` as JSON-LD. If `seo.globalJSONLD` already declares
your business, set `schema.id` to its `@id`.

## Local file or connector

Both read the same document.

- The **native feature** (this page) computes the status on the server, from a local file
  read at startup (changing hours means rebuilding or restarting) or from a URL.
- The **[connectors](plugins.md)** fetch the document from a remote system in the background
  and render HTML fragments; "today" is marked by an optional script in the browser.

Use one of the two on a page. Their markers differ (`<!-- plugin: hours -->` and
`<!-- hours: table -->`), so they do not interfere.

## Text overrides

```yaml
ui:
  de:
    hours:
      openUntil: "Geöffnet, schließt {day}um {time}"
      closedUntil: "Geschlossen, öffnet {day}um {time}"
```

Keys: `caption`, `openNow`, `openUntil`, `closed`, `closedUntil`, `today`, `tomorrow`,
`onDay`, `todayMarker`, `closedDay`, `closures`, `holidays`, `timeSuffix`, `footerHeading`, `noticeLabel`, `noticeDismiss`.
`{day}` and `{time}` are replaced. German and English are built in.
