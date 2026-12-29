---
sidebar_position: 8
title: Events
---

# Events

Talks, workshops and courses from one data file, rendered on the server: list, past and
upcoming split, next-event teaser, schema.org `Event` data and iCalendar files. No
JavaScript is needed.

## Configuration

```yaml
site:
  timeZone: "Europe/Berlin"   # required: decides what is upcoming
events:
  file: "events.yaml"         # YAML or JSON, relative to pages.yaml
  page: "events"              # id of the page that lists the events
```

The file is read at startup. Unknown fields, unknown venues, duplicate anchors and invalid
dates, URLs, phone numbers or e-mail addresses stop the start with a message naming the
event.

## Blocks

Write a marker anywhere in a page body, including typed sections:

| Marker | Renders |
|---|---|
| `<!-- events: next -->` | Teaser of the next upcoming event, linking to it |
| `<!-- events: upcoming -->` | Upcoming events, soonest first |
| `<!-- events: past -->` | Past events, latest first |
| `<!-- events: list -->` | Both, with headings and the link to the calendar feed |

Put the full list on the page named in `events.page`: event URLs are that page plus
`#<anchor>`. A page with `list` or `upcoming` also carries one JSON-LD `Event` per
upcoming event, containing only the fields that are set.

An event is **past** once its `end` time has passed; without `end`, once its day is over in
`site.timeZone`. This is evaluated on every request.

## Data file

```yaml
venues:
  library:
    name: "City Library"
    street: "1 Market Square"
    postalCode: "12345"
    city: "Exampletown"
    country: "DE"
    website: "https://example.com/library"
    organiser: "Adult Education Centre"
    registration:                 # defaults for every event here
      text: "Registration is handled by the library."
      phones: ["+49 123 456789"]
      email: "registration@example.com"

events:
  - date: 2027-03-04
    start: "18:00"
    end: "19:30"
    short: api-design
    title: { en: "Designing APIs that last", de: "APIs, die lange halten" }
    description: "First paragraph.\n\nSecond paragraph."
    format: "Talk"
    free: true
    seats: 40
    venue: library
    performer: "Alex Example"
    flyer: "/static/flyer/api-design.pdf"
```

`title`, `description`, `format` and the registration texts are either a plain string or a
map per language.

| Event field | Meaning |
|---|---|
| `date`, `title` | Required (`YYYY-MM-DD`) |
| `start`, `end` | `HH:MM`, optional; `end` needs `start`. An `end` earlier than `start` is on the following day |
| `description`, `format`, `free`, `seats`, `flyer` | Optional |
| `venue` | Id of a venue |
| `location` | `name`, `street`, `postalCode`, `city`, `country`; wins over the venue |
| `website`, `organiser` | Default from the venue |
| `performer` | Name, or `{name, type, url}`; `type` is `Organization` or `Person` |
| `registration` | `url`, `label`, `text`, `contact`, `phones`, `email`, `booking`; each field defaults to the venue's |
| `short` | Replaces the title part of the anchor |
| `anchor` | Replaces the whole anchor |

`registration.booking` names an offer from [booking](booking.md) shown with the event.

URLs must be `http`, `https`, `mailto`, `tel` or a path starting with `/`.

## Anchors

The anchor is `<date>-<short>`, or `<date>-<title>` in the default language, lower-cased,
with `ä ö ü ß` written as `ae oe ue ss` and every other run of characters replaced by `-`.
Changing a title changes the anchor; set `short` or `anchor` to keep links stable.

## Calendar files

- `/events.ics` holds all events.
- `/calendar/<anchor>.ics` is the "add to calendar" link of one event.

`?lang=<code>` selects the language. Times are written in UTC; an event without `start` is
an all-day entry.

## Text overrides

```yaml
ui:
  de:
    events:
      upcoming: "Nächste Vorträge"
      register: "Platz sichern"
      seats: "{n} Plätze"
```

Keys: `upcoming`, `past`, `none`, `next`, `free`, `organiser`, `speaker`, `seats`,
`register`, `phone`, `email`, `flyer`, `website`, `addToCalendar`, `subscribe`,
`timeSuffix`. German and English are built in.
