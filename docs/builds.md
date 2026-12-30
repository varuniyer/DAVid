# Builds

The image build of [sealed-Go-Linux](https://github.com/varuniyer/sealed-Go-Linux) runs `go run ./check` as root on a throwaway Fedora instance, with the newest stable Go, and publishes the image only when it passes. The command runs the unit tests and other checks, the `python-caldav` and `every-request` [client tests](tests.md), and builds for arm64 and amd64.

DAVid's binary is built from Go's standard library and my PBKDF2-passwords package, which holds the password hashes and the `hash` command on the standard library alone. The other modules of go.mod serve the tests and the check command. go.mod's `go` line, the one Go version that go.mod holds, is the oldest release whose go command builds DAVid. [main.go](../main.go)'s build constraint names the targets that the binary builds for. The [README's quickstart](../README.md) holds the command that builds the binary.

[`check/`](../check/main.go) holds the commands of each check and of the module update that precedes them. The check command imports my Go-CI-checks package. go.mod replaces PBKDF2-passwords and Go-CI-checks with the directories `../PBKDF2-passwords` and `../Go-CI-checks`. A build therefore needs the first repository's checkout beside this one, and a run of the check needs both.
