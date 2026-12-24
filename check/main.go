// Command check runs every check of this repository, from its root, as root on a throwaway Fedora instance with the
// newest stable Go on PATH. The checks run as nobody on a copy of the checkout.
package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

func unprivilegedChecks(work string) error {
	repository := filepath.Join(work, "repository")
	for _, arguments := range [][]string{
		{"get", "-u", "-t", "./..."},
		{"mod", "tidy"},
		{"build", "-o", work + "/david", "."},
		{"build", "-o", work + "/client-tests", "./client-tests"},
	} {
		if err := run(os.Stdout, repository, nil, "go", arguments...); err != nil {
			return err
		}
	}
	clientTest := func(log io.Writer, name string) error {
		return run(log, repository, nil, work+"/client-tests", name, work+"/david")
	}
	return inParallel([]check{
		{"static_checks", func(log io.Writer) error {
			if err := gofmt(log, repository); err != nil {
				return err
			}
			if err := run(log, repository, nil, "go", "vet", "./..."); err != nil {
				return err
			}
			outside, err := capturedOutput(log, repository, nil, "go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{$.ImportPath}}{{end}}{{end}}", ".")
			if err != nil {
				return err
			}
			if outside != "" {
				return errors.New("These packages come from outside the standard library: " + outside)
			}
			return run(log, repository, nil, "go", "run", "golang.org/x/vuln/cmd/govulncheck@latest", "./...")
		}},
		{"go test ./...", func(log io.Writer) error { return run(log, repository, nil, "go", "test", "./...") }},
		{"client-tests vdirsyncer", func(log io.Writer) error { return clientTest(log, "vdirsyncer") }},
		// Both client tests listen on port 5234, so they run one after the other.
		{"caldav_and_rclone_tests", func(log io.Writer) error {
			if err := clientTest(log, "python-caldav"); err != nil {
				return err
			}
			return clientTest(log, "rclone")
		}},
		{"cross_builds", func(log io.Writer) error {
			for _, architecture := range architectures {
				if err := run(log, repository, []string{"GOARCH=" + architecture}, "go", "build", "-o", work+"/david-linux-"+architecture, "."); err != nil {
					return err
				}
			}
			return nil
		}},
	})
}

func main() {
	exitOnFailure(func() error {
		if len(os.Args) == 3 && os.Args[1] == "-unprivileged" {
			return unprivilegedChecks(os.Args[2])
		}
		// The check ignores its arguments, among them the checkout of confined that each repository's check receives.
		if err := dnfInstall("git", "diffutils", "findutils", "util-linux", "python3", "vdirsyncer", "rclone"); err != nil {
			return err
		}
		work, err := workDirectory(map[string]string{"repository": "."})
		if work != "" {
			defer os.RemoveAll(work)
		}
		if err != nil {
			return err
		}
		return runUnprivileged(work, "-unprivileged", work)
	})
}
