# Builds

The image build of [bootc-sealed-vm](https://github.com/varuniyer/bootc-sealed-vm) runs `check.sh` as root on a throwaway Fedora instance, with the newest stable Go, and publishes the image only when it passes. The script runs the unit tests and other checks, the [client tests](tests.md), the comparison of the [system call lists](system-calls.md), and builds for arm64 and amd64. It takes a checkout of [confined](https://github.com/varuniyer/confined) as its argument.

david's binary is built from Go's standard library alone, and the tests alone import other modules. go.mod's `go` line, the one Go version that go.mod holds, is the oldest release whose go command builds david. The [README's quickstart](../README.md) holds the command that builds the binary.

[`check.sh`](../check.sh) holds the commands of each check and of the module update that precedes them.
