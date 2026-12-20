# david

david is a CalDAV and CardDAV server for one user, written in Go. The name stands for "dav individual daemon".

## Running it

`david hash` reads a password from standard input and prints its PBKDF2-HMAC-SHA-256 hash with a new salt and 600,000 iterations, so the password stays out of every command line.

```
david hash > password-hash
david -data /var/lib/david -user me -password-hash password-hash
```

david serves plain HTTP on `127.0.0.1:5232`, which `-listen` changes, and checks HTTP basic authentication on every request. Put a TLS server or a tunnel in front of it.

## Documentation

- [Protocol](docs/protocol.md) lists the paths, methods, and reports that david serves.
- [Storage](docs/storage.md) describes the files that david keeps under the data directory.
- [System Call Lists](docs/system-calls.md) covers the lists of the system calls that david reaches and the commands that write them.
- [Builds and Releases](docs/builds.md) covers the workflow, the modules it takes, and what a release holds.
- [Tests](docs/tests.md) covers the Go tests, the implementations they compare david with, and the two client tests.
