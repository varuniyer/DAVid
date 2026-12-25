# Protocol

- DAVid serves calendars under `/calendars/<name>/` and address books under `/addressbooks/<name>/`, and a client finds both through `/.well-known/caldav`, `/.well-known/carddav`, or `/principal/`. It serves plain files under `/files/` (see [Files](files.md)).
- It answers OPTIONS, PROPFIND, PROPPATCH, MKCOL, MKCALENDAR, GET, HEAD, PUT, DELETE, COPY, MOVE, and REPORT, one request at a time under `/calendars/` and `/addressbooks/`.
- A calendar takes events, tasks, and journals, or only the component types that its MKCALENDAR names.
- COPY and MOVE take one object, and the destination is an object path in a collection of the same home.
- Its reports are the calendar and address book queries, the two multigets, and `sync-collection` (RFC 6578), so a client fetches only what changed since its last sync. A sync with a limit takes that many of the earliest changes, and its token starts the next part. A request that names `calendar-data` or `address-data` gets each object's whole data.
- A multistatus reply to a report or a PROPFIND is sent as it is built, one member at a time. A failure after the first 64 KiB left ends the connection before the body's end, so a client sees an incomplete reply and asks again.
- A calendar query's time range follows RFC 4791 section 9.9 for events, tasks, and journals, and expands recurrences.
