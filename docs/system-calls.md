# System Call Lists

`system-calls/arm64` and `system-calls/amd64` list the system calls that david's code reaches on each architecture under any arguments, as the `go-system-calls` command of [confined](https://github.com/varuniyer/confined) prints them.

`system-calls/server-arm64` and `system-calls/server-amd64` list the system calls of the runs that serve. Those runs skip `hashCommand`, which `david hash` alone calls, so `go-system-calls` skips that function's calls under `-never-called` (see confined's [generator](https://github.com/varuniyer/confined/blob/main/docs/generator.md)). A server list covers such a run from its first instruction, so it is the list from which a deployment under confined derives the server's `allowed_system_calls` entry, which the init applies before it starts david. A line that starts with `ioctl` holds the number of a request that the code passes to that system call. The server lists leave out `ioctl`, whose two requests in the other lists are the terminal requests of `hashCommand`.

A module update or a new Go release can make david reach a new system call, so write all four lists again after either, and `git diff` shows which calls arrived. With a checkout of confined beside david's and the newest stable Go release, these commands write the lists:

```
(cd ../confined/generator && go install ./go-system-calls)
for architecture in arm64 amd64; do
    CGO_ENABLED=0 GOARCH=$architecture "$(go env GOPATH)/bin/go-system-calls" . > system-calls/$architecture
    CGO_ENABLED=0 GOARCH=$architecture "$(go env GOPATH)/bin/go-system-calls" -never-called hashCommand . > system-calls/server-$architecture
done
```
