# System Call Lists

`system-calls/arm64` and `system-calls/amd64` list the system calls that david's code reaches on each architecture under any arguments, as the `go-system-calls` command of [confined](https://github.com/varuniyer/confined) prints them.

`system-calls/server-arm64` and `system-calls/server-amd64` list the system calls of the runs that serve. Those runs skip `hashCommand`, which `david hash` alone calls, so `go-system-calls` skips that function's calls under `-never-called` (see confined's [generator](https://github.com/varuniyer/confined/blob/main/docs/generator.md)). A server list covers such a run from its first instruction, so it is the list from which a deployment under confined derives the server's `allowed_system_calls` entry, which the init applies before it starts david. A line that starts with `ioctl` holds the number of a request that the code passes to that system call. The server lists leave out `ioctl`, whose two requests in the other lists are the terminal requests of `hashCommand`.

The workflow prints all four lists again after it updates the modules (see [Builds and Releases](builds.md)) and fails with the difference when one has changed. A module update or a new Go release that makes david reach a new system call therefore waits for a commit that changes the list, and its diff shows which calls arrived. The run's error names the Go release that it ran. With a checkout of confined beside david's and the newest stable Go release, these commands write the lists:

```
(cd ../confined/generator && go install ./go-system-calls)
for architecture in arm64 amd64; do
    CGO_ENABLED=0 GOARCH=$architecture "$(go env GOPATH)/bin/go-system-calls" . > system-calls/$architecture
    CGO_ENABLED=0 GOARCH=$architecture "$(go env GOPATH)/bin/go-system-calls" -never-called hashCommand . > system-calls/server-$architecture
done
```
