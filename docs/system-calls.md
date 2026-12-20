# System Call Lists

`system-calls/arm64` and `system-calls/amd64` list the system calls that david's code reaches on each architecture, as the `go-operations` command of [confined](https://github.com/varuniyer/confined) prints them. The workflow prints both lists again after it updates the modules (see [Builds and Releases](builds.md)) and fails with the difference when one has changed. A line that starts with `ioctl` holds the number of a request that the code passes to that system call, and the two in the lists are the terminal requests of the `hash` command, which is part of the same binary. A module update or a new Go release that makes david reach a new system call therefore waits for a commit that changes the list, and its diff shows which calls arrived. The run's error names the Go release that it ran. With a checkout of confined beside david's and the newest stable Go release, these commands write the lists:

```
(cd ../confined/generator && go install ./go-operations)
for architecture in arm64 amd64; do
    CGO_ENABLED=0 GOARCH=$architecture "$(go env GOPATH)/bin/go-operations" . > system-calls/$architecture
done
```
