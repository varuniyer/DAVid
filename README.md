# david

david is a CalDAV, CardDAV, and WebDAV server for one user, written in Go. The name stands for "dav individual daemon".

## Quickstart

You need Go and a checkout of this repository.

1. Build the binary with Go's defaults (see [Builds and Releases](docs/builds.md) for the workflow's build):
   ```
   go build -o david .
   ```
2. Run `david hash`, type a password at its prompt, which hides the typed characters, and press Enter:
   ```
   ./david hash > password-hash
   ```
3. Start the server with a data directory and a user name (see [Running](docs/running.md)):
   ```
   ./david -data-directory data -user me -password-hash password-hash
   ```
4. In another terminal, ask for the principal, and type the password when curl asks. The answer is a multistatus that names `/principal/`. A CalDAV or CardDAV client takes the same address, user name, and password (see [Protocol](docs/protocol.md)):
   ```
   curl --user me --request PROPFIND --header 'Depth: 0' http://127.0.0.1:5232/principal/
   ```

## Documentation

- [Running](docs/running.md) covers the password hash, the flags, and the address that david serves.
- [Protocol](docs/protocol.md) lists the paths, methods, and reports that david serves.
- [Files](docs/files.md) covers the WebDAV tree of ordinary files under `/files/`.
- [Readers](docs/readers.md) states the iCalendar and vCard forms, times, and durations that david reads and refuses.
- [Recurrence](docs/recurrence.md) states the occurrences that david gives a recurring component and the limit of a rule's expansion.
- [Storage](docs/storage.md) describes the files that david keeps under the data directory.
- [Builds and Releases](docs/builds.md) covers the workflow, the modules it takes, and what a release holds.
- [System Call Lists](docs/system-calls.md) covers the lists of the system calls that david reaches and the commands that write them.
- [Tests](docs/tests.md) covers the Go tests, the implementations they compare david with, and the three client tests.
