---
sidebar_position: 9
title: Opening hours
---

# Opening hours and closures

Weekly hours, closing periods and holidays from a local file, with a status computed on the
server for every request: "Open now · closes at 17:00" or "Closed · opens tomorrow at
09:00". No JavaScript is needed, and the answer cannot go stale: pages are sent with
`Cache-Control: no-cache` and an ETag of the rendered content.

## Configuration

```yaml
openingHours:
  file: "hours.json"        # relative to pages.yaml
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
hours. Invalid data stops the start; unknown top-level keys are logged.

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

- The **native feature** (this page) reads a local file at startup and computes the status on
  the server. Changing hours means rebuilding or restarting.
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
`onDay`, `todayMarker`, `closedDay`, `closures`, `holidays`, `timeSuffix`, `footerHeading`.
`{day}` and `{time}` are replaced. German and English are built in.
