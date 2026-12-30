// Command check runs every check of this repository, from its root, as root on a throwaway Fedora instance with the
// newest stable Go on PATH. The checks run as nobody on a copy of the checkout.
package main

import (
	"io"
	"os"
	"path/filepath"

	gocichecks "Go-CI-checks"
)

func unprivilegedChecks(work string) error {
	repository := filepath.Join(work, "repository")
	for _, arguments := range [][]string{
		{"get", "-u", "-t", "./..."},
		{"mod", "tidy"},
		{"build", "-o", work + "/david", "."},
		{"build", "-o", work + "/client-tests", "./client-tests"},
	} {
		if err := gocichecks.Run(os.Stdout, repository, nil, "go", arguments...); err != nil {
			return err
		}
	}
	return gocichecks.InParallel([]gocichecks.Check{
		{Name: "static_checks", Body: func(log io.Writer) error {
			if err := gocichecks.Gofmt(log, repository); err != nil {
				return err
			}
			if err := gocichecks.Run(log, repository, nil, "go", "vet", "./..."); err != nil {
				return err
			}
			if err := gocichecks.OutsideImports(log, repository, nil, []string{"PBKDF2-passwords"}, "."); err != nil {
				return err
			}
			return gocichecks.Run(log, repository, nil, "go", "run", "golang.org/x/vuln/cmd/govulncheck@latest", "./...")
		}},
		{Name: "go test ./...", Body: func(log io.Writer) error { return gocichecks.Run(log, repository, nil, "go", "test", "./...") }},
		{Name: "client-tests python-caldav", Body: func(log io.Writer) error {
			return gocichecks.Run(log, repository, nil, work+"/client-tests", "python-caldav", work+"/david")
		}},
		{Name: "client-tests every-request", Body: func(log io.Writer) error {
			return gocichecks.Run(log, repository, nil, work+"/client-tests", "every-request", work+"/david")
		}},
		{Name: "cross_builds", Body: func(log io.Writer) error {
			for _, architecture := range gocichecks.Architectures {
				if err := gocichecks.Run(log, repository, []string{"GOARCH=" + architecture}, "go", "build", "-o", work+"/david-linux-"+architecture, "."); err != nil {
					return err
				}
			}
			return nil
		}},
	})
}

func main() {
	gocichecks.ExitOnFailure(func() error {
		if len(os.Args) == 3 && os.Args[1] == "-unprivileged" {
			return unprivilegedChecks(os.Args[2])
		}
		work, err := gocichecks.WorkDirectory(map[string]string{"repository": ".", "PBKDF2-passwords": "../PBKDF2-passwords"})
		if work != "" {
			defer os.RemoveAll(work)
		}
		if err != nil {
			return err
		}
		return gocichecks.RunUnprivileged(work, "-unprivileged", work)
	})
}
