# david

david is a CalDAV and CardDAV server for one user, written in Go. The name stands for "dav individual daemon".

## Running it

`david hash` reads a password from standard input and prints its PBKDF2-HMAC-SHA-256 hash with a new salt and 600,000 iterations, so the password stays out of every command line.

```
david hash > password-hash
david -data /var/lib/david -user me -password-hash password-hash
```

david serves plain HTTP on `127.0.0.1:5232`, which `-listen` changes, and checks HTTP basic authentication on every request. Put a TLS server or a tunnel in front of it.

## Tests

`go test` drives the server with the CalDAV and CardDAV clients of [go-webdav](https://github.com/emersion/go-webdav). It also checks david's code against other implementations on generated input. [go-ical](https://github.com/emersion/go-ical) reads the same calendar objects, times, and durations, [go-vcard](https://github.com/emersion/go-vcard) reads the same contacts, and [rrule-go](https://github.com/teambition/rrule-go) expands the same recurrence rules, which include the examples of RFC 5545. `client-tests/vdirsyncer.sh` syncs a directory with the server in both directions through [vdirsyncer](https://github.com/pimutils/vdirsyncer). `client-tests/python-caldav.sh` downloads the latest release of [python-caldav](https://github.com/python-caldav/caldav) and runs its server tests and its server checker against david. `client-tests/python-caldav.yaml` names the features that david leaves out, and the checker fails when david's answers differ from that list. The workflow runs both scripts.

## Documentation

- [Protocol](docs/protocol.md) lists the paths, methods, and reports that david serves.
- [Storage](docs/storage.md) describes the files that david keeps under the data directory.
- [System Call Lists](docs/system-calls.md) covers the lists of the system calls that david reaches and the commands that write them.
- [Builds and Releases](docs/builds.md) covers the workflow, the modules it takes, and what a release holds.
