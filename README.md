# david

david is a CalDAV and CardDAV server for one user, written in Go. The name stands for "dav individual daemon".

## What it serves

- david serves calendars under `/calendars/<name>/` and address books under `/addressbooks/<name>/`, and a client finds both through `/.well-known/caldav`, `/.well-known/carddav`, or `/principal/`.
- It answers OPTIONS, PROPFIND, PROPPATCH, MKCOL, MKCALENDAR, GET, HEAD, PUT, DELETE, COPY, MOVE, and REPORT, one request at a time.
- A calendar takes events, tasks, and journals, or only the component types that its MKCALENDAR names.
- COPY and MOVE take one object, and the destination is an object path in a collection of the same home.
- Its reports are the calendar and address book queries, the two multigets, and `sync-collection` (RFC 6578), so a client fetches only what changed since its last sync. A sync with a limit takes that many of the earliest changes, and its token starts the next part. A request that names `calendar-data` or `address-data` gets each object's whole data.
- A calendar query's time range follows RFC 4791 section 9.9 for events, tasks, and journals, and expands recurrences.

## Running it

`david hash` reads a password from standard input and prints its PBKDF2-HMAC-SHA-256 hash with a new salt and 600,000 iterations, so the password stays out of every command line.

```
david hash > password-hash
david -data /var/lib/david -user me -password-hash password-hash
```

david serves plain HTTP on `127.0.0.1:5232`, which `-listen` changes, and checks HTTP basic authentication on every request. Put a TLS server or a tunnel in front of it.

## Storage

Each event, task, or contact is one file in its collection's directory under the data directory, named by the last segment of the path that the client's PUT names. Each collection also holds `.david.json`, which records its name, description, color, and the change history that `sync-collection` reads. david replaces a file through a rename.

## Builds and releases

david's binary is built from Go's standard library alone, and the GitHub workflow fails when the binary holds a package of another module. The tests alone import other modules. Each run of the workflow takes the newest version of every module before it tests or builds, and the workflow runs on each push to `main`. A request to GitHub's API also starts a run, and the [confined](https://github.com/varuniyer/confined) repository holds a template that sends one once a day. Go's checksum database checks each module it downloads. go.mod's `toolchain` line pins the Go release, which the workflow sets as `GOTOOLCHAIN`. The same build on your machine takes three commands:

```
go get -u -t ./...
go mod tidy
CGO_ENABLED=0 go build -trimpath -buildvcs=false
```

A release holds a static binary for Linux on arm64 and on amd64, the go.mod and go.sum that its build resolved, and a build provenance attestation for all four files. A checkout of the release's tag with those two files in place of its own builds the same binaries under the build command above, with `GOOS=linux`, `GOARCH` set to the architecture, and `GOTOOLCHAIN` set to go.mod's toolchain.

`system-calls/arm64` and `system-calls/amd64` list the system calls that david's code reaches on each architecture, as the `go-operations` command of [confined](https://github.com/varuniyer/confined) prints them. The workflow prints both lists again after it updates the modules and fails with the difference when one has changed. A module update that makes david reach a new system call therefore waits for a commit that changes the list, and its diff shows which calls arrived. With a checkout of confined beside david's, these commands write the lists:

```
(cd ../confined/generator && go install ./go-operations)
for architecture in arm64 amd64; do
    CGO_ENABLED=0 GOARCH=$architecture "$(go env GOPATH)/bin/go-operations" . > system-calls/$architecture
done
```

## Tests

`go test` drives the server with the CalDAV and CardDAV clients of [go-webdav](https://github.com/emersion/go-webdav). It also checks david's code against other implementations on generated input. [go-ical](https://github.com/emersion/go-ical) reads the same calendar objects, times, and durations, [go-vcard](https://github.com/emersion/go-vcard) reads the same contacts, and [rrule-go](https://github.com/teambition/rrule-go) expands the same recurrence rules, which include the examples of RFC 5545. `client-tests/vdirsyncer.sh` syncs a directory with the server in both directions through [vdirsyncer](https://github.com/pimutils/vdirsyncer). `client-tests/python-caldav.sh` downloads the latest release of [python-caldav](https://github.com/python-caldav/caldav) and runs its server tests and its server checker against david. `client-tests/python-caldav.yaml` names the features that david leaves out, and the checker fails when david's answers differ from that list. The workflow runs both scripts.
