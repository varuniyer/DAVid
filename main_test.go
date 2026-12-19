package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"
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
func send(t *testing.T, method, url, body string, headers ...string) int {
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.SetBasicAuth("tester", testPassword)
	for index := 0; index+1 < len(headers); index += 2 {
		request.Header.Set(headers[index], headers[index+1])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

func event(uid string, start time.Time, rule string) *ical.Calendar {
	calendar := ical.NewCalendar()
	calendar.Props.SetText(ical.PropVersion, "2.0")
	calendar.Props.SetText(ical.PropProductID, "-//david//test//EN")
	made := ical.NewEvent()
	made.Props.SetText(ical.PropUID, uid)
	made.Props.SetText(ical.PropSummary, uid)
	made.Props.SetDateTime(ical.PropDateTimeStamp, start)
	made.Props.SetDateTime(ical.PropDateTimeStart, start)
	made.Props.SetDateTime(ical.PropDateTimeEnd, start.Add(time.Hour))
	if rule != "" {
		recurrence := ical.NewProp(ical.PropRecurrenceRule)
		recurrence.Value = rule
		made.Props.Set(recurrence)
	}
	calendar.Children = append(calendar.Children, made.Component)
	return calendar
}

// todo returns a calendar object that holds one VTODO with the lines given after its UID.
func todo(uid, lines string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//david//test//EN\r\nBEGIN:VTODO\r\nUID:" + uid +
		"\r\nDTSTAMP:20260101T000000Z\r\n" + lines + "END:VTODO\r\nEND:VCALENDAR\r\n"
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

	// The weekly event starts on Monday 2026-01-05, and the single event is on 2026-02-10.
	if _, err := client.PutCalendarObject(ctx, "/calendars/work/weekly.ics", event("weekly", time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC), "FREQ=WEEKLY"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.PutCalendarObject(ctx, "/calendars/work/single.ics", event("single", time.Date(2026, 2, 10, 9, 0, 0, 0, time.UTC), ""), nil); err != nil {
		t.Fatal(err)
	}
	weekly, err := client.GetCalendarObject(ctx, "/calendars/work/weekly.ics")
	if err != nil || weekly.Data.Events()[0].Props.Get(ical.PropRecurrenceRule).Value != "FREQ=WEEKLY" {
		t.Fatalf("GET of the weekly event %+v, %v", weekly, err)
	}
	fetched, err := client.MultiGetCalendar(ctx, "/calendars/work/", &caldav.CalendarMultiGet{
		Paths:       []string{"/calendars/work/single.ics"},
		CompRequest: caldav.CalendarCompRequest{Name: "VCALENDAR", AllProps: true, AllComps: true},
	})
	if err != nil || len(fetched) != 1 || fetched[0].Data.Events()[0].Props.Get(ical.PropUID).Value != "single" {
		t.Fatalf("multiget %+v, %v", fetched, err)
	}
	if code := send(t, "PUT", url+"/calendars/work/single.ics", todo("single", ""), "If-Match", `"stale"`); code != http.StatusPreconditionFailed {
		t.Errorf("PUT with a stale If-Match answered %d", code)
	}
	if code := send(t, "PUT", url+"/calendars/work/single.ics", todo("single", ""), "If-Match", weekly.ETag); code != http.StatusPreconditionFailed {
		t.Errorf("PUT with another object's entity tag answered %d", code)
	}
	if code := send(t, "DELETE", url+"/calendars/work/single.ics", ""); code != http.StatusNoContent {
		t.Fatalf("DELETE answered %d", code)
	}
	if code := send(t, "GET", url+"/calendars/work/single.ics", ""); code != http.StatusNotFound {
		t.Errorf("GET of the deleted event answered %d", code)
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
	for _, name := range []string{"Ada Lovelace", "Alan Turing"} {
		card := vcard.Card{}
		card.SetValue(vcard.FieldVersion, "4.0")
		card.SetValue(vcard.FieldUID, name)
		card.SetValue(vcard.FieldFormattedName, name)
		if _, err := client.PutAddressObject(ctx, "/addressbooks/people/"+strings.Fields(name)[0]+".vcf", card, nil); err != nil {
			t.Fatal(err)
		}
	}
	fetched, err := client.MultiGetAddressBook(ctx, "/addressbooks/people/", &carddav.AddressBookMultiGet{
		Paths:       []string{"/addressbooks/people/Alan.vcf", "/addressbooks/people/Ada.vcf"},
		DataRequest: carddav.AddressDataRequest{AllProp: true},
	})
	if err != nil || len(fetched) != 2 || fetched[0].Card.Value(vcard.FieldFormattedName) != "Alan Turing" {
		t.Fatalf("multiget %+v, %v", fetched, err)
	}
	ada, err := client.GetAddressObject(ctx, "/addressbooks/people/Ada.vcf")
	if err != nil || ada.Card.Value(vcard.FieldFormattedName) != "Ada Lovelace" {
		t.Fatalf("GET of a contact %+v, %v", ada, err)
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
		method, path, body string
		want               int
	}{
		{"PUT", "/calendars/.david.json", todo("hidden", ""), http.StatusNotFound},
		{"PUT", "/calendars/work/../../x.ics", todo("above", ""), http.StatusNotFound},
		{"PUT", "/elsewhere/a/b", todo("elsewhere", ""), http.StatusNotFound},
		{"PUT", "/calendars/absent/a.ics", todo("absent", ""), http.StatusConflict},
		{"MKCOL", "/calendars/", "", http.StatusForbidden},
		{"MKCALENDAR", "/addressbooks/people/", "", http.StatusForbidden},
		{"MKCOL", "/addressbooks/people/", "", http.StatusCreated},
		{"MKCOL", "/addressbooks/people/", "", http.StatusMethodNotAllowed},
		{"PUT", "/addressbooks/people/a.vcf", todo("misplaced", ""), http.StatusBadRequest},
		{"PUT", "/addressbooks/people/", "", http.StatusMethodNotAllowed},
		{"GET", "/addressbooks/people/absent.vcf", "", http.StatusNotFound},
		{"REPORT", "/addressbooks/people/", "", http.StatusBadRequest},
		{"REPORT", "/addressbooks/people/", `<D:expand-property xmlns:D="DAV:"/>`, http.StatusForbidden},
		{"PROPPATCH", "/addressbooks/absent/", "", http.StatusForbidden},
		{"DELETE", "/addressbooks/absent/", "", http.StatusNotFound},
		{"DELETE", "/addressbooks/", "", http.StatusForbidden},
	} {
		if got := send(t, refused.method, url+refused.path, refused.body); got != refused.want {
			t.Errorf("%s %s answered %d, not %d", refused.method, refused.path, got, refused.want)
		}
	}
}
