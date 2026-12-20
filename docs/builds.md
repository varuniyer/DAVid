# Builds and Releases

david's binary is built from Go's standard library alone, and the GitHub workflow fails when the binary holds a package of another module. The tests alone import other modules. Each run of the workflow takes the newest version of every module before it tests or builds, and the workflow runs on each push to `main`. A request to GitHub's API also starts a run, and the [confined](https://github.com/varuniyer/confined) repository holds a template that sends one once a day. Go's checksum database checks each module it downloads. go.mod's `toolchain` line pins the Go release, which the workflow sets as `GOTOOLCHAIN`. The same build on your machine takes three commands:

```
go get -u -t ./...
go mod tidy
CGO_ENABLED=0 go build -trimpath -buildvcs=false
```

A release holds a static binary for Linux on arm64 and on amd64, the go.mod and go.sum that its build resolved, and a build provenance attestation for all four files. A checkout of the release's tag with those two files in place of its own builds the same binaries under the build command above, with `GOOS=linux`, `GOARCH` set to the architecture, and `GOTOOLCHAIN` set to go.mod's toolchain.
