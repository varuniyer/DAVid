package main

import (
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"path"
)

//go:embed python-caldav.yaml
var caldavServerEntry string

// pythonCaldav runs the server tests of python-caldav's latest release against david, with python-caldav.yaml as
// the suite's entry for david.
func pythonCaldav(david, work string) error {
	stop, err := serve(david, work, sharedPort)
	if err != nil {
		return err
	}
	defer stop()

	// GitHub redirects the page of the latest release to the page of its tag.
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get("https://github.com/python-caldav/caldav/releases/latest")
	if err != nil {
		return err
	}
	response.Body.Close()
	location, err := response.Location()
	if err != nil {
		return errors.New("GitHub named no latest release of python-caldav: " + response.Status)
	}
	latest := path.Base(location.Path)
	if err := run("", nil, nil, "git", "clone", "--quiet", "--depth", "1", "--branch", latest, "https://github.com/python-caldav/caldav", work+"/caldav"); err != nil {
		return err
	}
	if err := write(work, map[string]string{"caldav/tests/caldav_test_servers.yaml": caldavServerEntry}); err != nil {
		return err
	}
	if err := run("", nil, nil, "python3", "-m", "venv", work+"/venv"); err != nil {
		return err
	}
	// With caldav-server-tester, the suite also probes david and fails when a feature differs from the entry.
	if err := run("", nil, nil, work+"/venv/bin/pip", "install", "--quiet", work+"/caldav[test]", "caldav-server-tester"); err != nil {
		return err
	}
	// The suite looks for docker-compose on PATH. A directory there that the test's user cannot enter, such as one of
	// root's home, fails that search with "permission denied", so PATH holds system directories alone. Its asynchronous
	// tests store an event's times as UTC and search with those clock times in the local time zone, so that zone is UTC.
	err = run(work+"/caldav", []string{"PYTHON_CALDAV_TEST_EMBEDDED=0", "PYTHON_CALDAV_TEST_DOCKER=0", "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin", "TZ=UTC"}, nil, work+"/venv/bin/python", "-I", "-m", "pytest", "-p", "no:cacheprovider", "-rs", "-k", "david",
		"tests/test_caldav.py", "tests/test_async_integration.py")
	if err != nil {
		return err
	}
	fmt.Println("david passed the server tests of python-caldav " + latest)
	return nil
}
