---
sidebar_position: 10
title: Booking embed
---

# Booking and registration

Link to or embed any external booking page. webhull does not depend on a provider.

```yaml
booking:
  frameOrigins: ["https://booking.example.com"]    # CSP frame-src
  scriptOrigins: ["https://widgets.example.com"]   # CSP script-src
  connectOrigins: ["https://api.example.com"]      # CSP connect-src
  offers:
    consultation:                                  # a link button (default type)
      url: "https://example.com/book"
      label: { en: "Book a consultation", de: "Beratung buchen" }
    calendar:
      type: iframe
      url: "https://booking.example.com/embed"
      title: { en: "Booking calendar", de: "Buchungskalender" }
      height: 700
    course:
      type: component
      url: "https://example.com/book"              # fallback link
      script: "https://widgets.example.com/booking.js"
      module: true
      element: "booking-widget"
      attributes: { data-offer: "course-1" }
```

Place an offer with `<!-- booking: consultation -->`, or attach it to an event with
`registration.booking: consultation`.

## Types

- **link** (default): a button. Works without JavaScript and without loading anything from
  the provider.
- **iframe**: the frame has a `title`, is lazy-loaded and sandboxed
  (`allow-forms allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox`),
  with a link to open the page directly below it.
- **component**: the script is included once per page; the custom element contains the link
  as fallback. Element names need a hyphen; event handler and `style` attributes are
  rejected.

## Content Security Policy and privacy

Without `frameOrigins` the policy stays `frame-src 'none'`. Origins are lower-case `https`
origins without a path (`http` only for `localhost`); every iframe URL and component script
must use a listed origin, otherwise webhull does not start. The listed origins apply to the
whole site.

An iframe or component loads content from the provider as soon as the page is shown, before
any consent choice. Prefer the link, or cover the provider in your privacy notice.
