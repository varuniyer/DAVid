package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"
	"golang.org/x/crypto/bcrypt"
)

const testPassword = "correct horse"

// start serves an empty data directory and returns the server's URL with an authenticated HTTP client.
func start(t *testing.T) (string, webdav.HTTPClient) {
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	listening := httptest.NewServer(&server{data: t.TempDir(), user: "tester", passwordHash: hash})
	t.Cleanup(listening.Close)
	return listening.URL, webdav.HTTPClientWithBasicAuth(http.DefaultClient, "tester", testPassword)
}

// send makes one request with the test user's password and returns the status code.
func send(t *testing.T, method, url, body string) int {
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.SetBasicAuth("tester", testPassword)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

func TestCalendar(t *testing.T) {
	url, httpClient := start(t)
	client, err := caldav.NewClient(httpClient, url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	principal, err := client.FindCurrentUserPrincipal(ctx)
	if err != nil || principal != "/principal/" {
		t.Fatalf("principal %q, %v", principal, err)
	}
	home, err := client.FindCalendarHomeSet(ctx, principal)
	if err != nil || home != "/calendars/" {
		t.Fatalf("home %q, %v", home, err)
	}
	created := send(t, "MKCALENDAR", url+"/calendars/work/", `<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
		<D:set><D:prop><D:displayname>Work</D:displayname></D:prop></D:set></C:mkcalendar>`)
	if created != http.StatusCreated {
		t.Fatalf("MKCALENDAR answered %d", created)
	}
	calendars, err := client.FindCalendars(ctx, home)
	if err != nil || len(calendars) != 1 || calendars[0].Name != "Work" || calendars[0].Path != "/calendars/work/" {
		t.Fatalf("calendars %+v, %v", calendars, err)
	}

	renamed := send(t, "PROPPATCH", url+"/calendars/work/", `<D:propertyupdate xmlns:D="DAV:" xmlns:A="http://apple.com/ns/ical/">
		<D:set><D:prop><D:displayname>Office</D:displayname><A:calendar-color>#ff0000</A:calendar-color></D:prop></D:set></D:propertyupdate>`)
	calendars, err = client.FindCalendars(ctx, home)
	if renamed != http.StatusMultiStatus || err != nil || calendars[0].Name != "Office" || calendars[0].Color != "#ff0000" {
		t.Fatalf("PROPPATCH answered %d, calendars %+v, %v", renamed, calendars, err)
	}
	if code := send(t, "DELETE", url+"/calendars/work/", ""); code != http.StatusNoContent {
		t.Fatalf("DELETE of the calendar answered %d", code)
	}
	if calendars, err = client.FindCalendars(ctx, home); err != nil || len(calendars) != 0 {
		t.Fatalf("calendars after the delete %+v, %v", calendars, err)
	}
}

func TestAddressBook(t *testing.T) {
	url, httpClient := start(t)
	client, err := carddav.NewClient(httpClient, url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	home, err := client.FindAddressBookHomeSet(ctx, "/principal/")
	if err != nil || home != "/addressbooks/" {
		t.Fatalf("home %q, %v", home, err)
	}
	if code := send(t, "MKCOL", url+"/addressbooks/people/", ""); code != http.StatusCreated {
		t.Fatalf("MKCOL answered %d", code)
	}
	books, err := client.FindAddressBooks(ctx, home)
	if err != nil || len(books) != 1 || books[0].Path != "/addressbooks/people/" {
		t.Fatalf("address books %+v, %v", books, err)
	}
}

func TestRefusals(t *testing.T) {
	url, _ := start(t)
	request, _ := http.NewRequest("PROPFIND", url+"/", nil)
	request.SetBasicAuth("tester", "wrong")
	response, err := http.DefaultClient.Do(request)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a wrong password answered %v, %v", response.StatusCode, err)
	}
	for _, refused := range []struct {
		method, path string
		want         int
	}{
		{"MKCOL", "/calendars/.david.json", http.StatusNotFound},
		{"MKCOL", "/calendars/work/../../x", http.StatusNotFound},
		{"MKCOL", "/elsewhere/a", http.StatusNotFound},
		{"MKCOL", "/calendars/", http.StatusForbidden},
		{"MKCALENDAR", "/addressbooks/people/", http.StatusForbidden},
		{"MKCOL", "/addressbooks/people/", http.StatusCreated},
		{"MKCOL", "/addressbooks/people/", http.StatusMethodNotAllowed},
		{"PROPPATCH", "/addressbooks/absent/", http.StatusForbidden},
		{"DELETE", "/addressbooks/absent/", http.StatusNotFound},
		{"DELETE", "/addressbooks/", http.StatusForbidden},
	} {
		if got := send(t, refused.method, url+refused.path, ""); got != refused.want {
			t.Errorf("%s %s answered %d, not %d", refused.method, refused.path, got, refused.want)
		}
	}
}
