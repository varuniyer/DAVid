# david

david is a CalDAV and CardDAV server for one user, written in Go. The name stands for "dav individual daemon".

## What it serves

- david serves calendars under `/calendars/<name>/` and address books under `/addressbooks/<name>/`, and a client finds both through `/.well-known/caldav`, `/.well-known/carddav`, or `/principal/`.
- It answers OPTIONS, PROPFIND, PROPPATCH, MKCOL, MKCALENDAR, GET, HEAD, PUT, DELETE, COPY, MOVE, and REPORT, one request at a time.
- COPY and MOVE take one object, and the destination is an object path in a collection of the same home.
- Its reports are the calendar and address book queries, the two multigets, and `sync-collection` (RFC 6578), so a client fetches only what changed since its last sync. A request that names `calendar-data` or `address-data` gets each object's whole data.
- A calendar query's time range follows RFC 4791 section 9.9 for events, tasks, and journals, and expands recurrences.

## Running it

`david hash` reads a password from standard input and prints its bcrypt hash, so the password stays out of every command line.

```
david hash > password-hash
david -data /var/lib/david -user me -password-hash password-hash
```

david serves plain HTTP on `127.0.0.1:5232`, which `-listen` changes, and checks HTTP basic authentication on every request. Put a TLS server or a tunnel in front of it.

## Storage

Each event, task, or contact is one file in its collection's directory under the data directory, named by the last segment of the path that the client's PUT names. Each collection also holds `.david.json`, which records its name, description, color, and the change history that `sync-collection` reads. david replaces a file through a rename.

## Tests

`go test` drives the server with the CalDAV and CardDAV clients of [go-webdav](https://github.com/emersion/go-webdav). `client-tests/vdirsyncer.sh` syncs a directory with the server in both directions through [vdirsyncer](https://github.com/pimutils/vdirsyncer).
