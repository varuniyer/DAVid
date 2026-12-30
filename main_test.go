package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	pbkdf2passwords "PBKDF2-passwords"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"
)

const testPassword = "correct horse"

// start serves an empty data directory and returns the server's URL with an authenticated HTTP client.
func start(t *testing.T) (string, webdav.HTTPClient) {
	return startAt(t, t.TempDir())
}

// startAt serves the data directory with the user "tester" and testPassword, and returns a client that logs in as that user.
func startAt(t *testing.T, dataDirectory string) (string, webdav.HTTPClient) {
	hash, err := pbkdf2passwords.NameFirst.Hash(testPassword, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	check, err := pbkdf2passwords.NameFirst.Read(hash, nil)
	if err != nil {
		t.Fatal(err)
	}
	listening := httptest.NewServer(&server{dataDirectory: dataDirectory, user: "tester", passwordCheck: check})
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

// An empty body stands for a collection to make at the path.
func store(t *testing.T, url string, pathsAndBodies [][2]string) {
	for _, stored := range pathsAndBodies {
		path, body, method := stored[0], stored[1], "PUT"
		if body == "" {
			method = "MKCOL"
		}
		if code := send(t, method, url+path, body); code != http.StatusCreated {
			t.Fatalf("%s %s answered %d", method, path, code)
		}
	}
}

// report sends a REPORT and returns the paths its multistatus names, in order, and its sync token.
func report(t *testing.T, url, body string) (paths []string, token string) {
	request, err := http.NewRequest("REPORT", url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.SetBasicAuth("tester", testPassword)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	answer, err := parseXML(response.Body)
	if err != nil || response.StatusCode != http.StatusMultiStatus {
		t.Fatalf("REPORT answered %d, %v", response.StatusCode, err)
	}
	for _, child := range answer.Children {
		if child.Name.Local == "response" {
			paths = append(paths, child.child("href").Text)
		}
	}
	if child := answer.child(syncToken); child != nil {
		token = child.Text
	}
	return paths, token
}

func TestQueries(t *testing.T) {
	url, _ := start(t)
	store(t, url, [][2]string{
		{"/calendars/tasks/", ""},
		{"/calendars/tasks/due.ics", todo("due", "SUMMARY:Pay Rent\r\nDUE:20260310T170000Z\r\n")},
		{"/calendars/tasks/open.ics", todo("open", "SUMMARY:someday\r\nDESCRIPTION:paint\\, sand\\nvarnish\r\nURL:http://example.org/a\\,b\r\n")},
		{"/calendars/tasks/zoned.ics", todo("zoned", "SUMMARY:call\r\nDTSTART;TZID=America/Chicago:20260601T230000\r\n")},
		{"/addressbooks/people/", ""},
		{"/addressbooks/people/ada.vcf", "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:ada\r\nFN:Ada Lovelace\r\nEMAIL;TYPE=work:ada@example.org\r\nEMAIL;TYPE=home:countess@example.net\r\nEND:VCARD\r\n"},
		{"/addressbooks/people/alan.vcf", "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:alan\r\nFN:Alan Turing\r\nNOTE:codes\\, machines\r\nEND:VCARD\r\n"},
	})
	tasks := func(filter string) string {
		paths, _ := report(t, url+"/calendars/tasks/", `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/></D:prop>
			<C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VTODO">`+filter+`</C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`)
		return strings.Join(paths, " ")
	}
	people := func(filter string) string {
		paths, _ := report(t, url+"/addressbooks/people/", `<C:addressbook-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:carddav"><D:prop><D:getetag/></D:prop>`+filter+`</C:addressbook-query>`)
		return strings.Join(paths, " ")
	}
	const due, open, zoned = "/calendars/tasks/due.ics", "/calendars/tasks/open.ics", "/calendars/tasks/zoned.ics"
	const ada, alan = "/addressbooks/people/ada.vcf", "/addressbooks/people/alan.vcf"
	// 23:00 on June 1 in Chicago is 04:00 UTC on June 2. A task without a date matches every range.
	for _, query := range []struct{ name, got, want string }{
		{"no task test", tasks(``), due + " " + open + " " + zoned},
		{"a range around the due time", tasks(`<C:time-range start="20260310T000000Z" end="20260311T000000Z"/>`), due + " " + open},
		{"a range that ends at the due time", tasks(`<C:time-range start="20260301T000000Z" end="20260310T170000Z"/>`), due + " " + open},
		{"a range that starts at the due time", tasks(`<C:time-range start="20260310T170000Z" end="20260311T000000Z"/>`), open},
		{"June 2 in UTC", tasks(`<C:time-range start="20260602T000000Z" end="20260603T000000Z"/>`), open + " " + zoned},
		{"June 1 in UTC", tasks(`<C:time-range start="20260601T000000Z" end="20260602T000000Z"/>`), open},
		{"a range without an end", tasks(`<C:time-range start="20260501T000000Z"/>`), open + " " + zoned},
		{"a property in a range", tasks(`<C:prop-filter name="DUE"><C:time-range start="20260310T000000Z" end="20260311T000000Z"/></C:prop-filter>`), due},
		{"text in another case", tasks(`<C:prop-filter name="SUMMARY"><C:text-match>pay rent</C:text-match></C:prop-filter>`), due},
		{"text under i;octet", tasks(`<C:prop-filter name="SUMMARY"><C:text-match collation="i;octet">pay rent</C:text-match></C:prop-filter>`), ""},
		{"text with an escaped comma", tasks(`<C:prop-filter name="DESCRIPTION"><C:text-match>paint, sand</C:text-match></C:prop-filter>`), open},
		{"text with an escaped line break", tasks("<C:prop-filter name=\"DESCRIPTION\"><C:text-match>sand\nvarnish</C:text-match></C:prop-filter>"), open},
		{"a URI with a backslash", tasks(`<C:prop-filter name="URL"><C:text-match>a\,b</C:text-match></C:prop-filter>`), open},
		{"a property that is absent", tasks(`<C:prop-filter name="DUE"><C:is-not-defined/></C:prop-filter>`), open + " " + zoned},
		{"a component that is absent", tasks(`<C:comp-filter name="VALARM"><C:is-not-defined/></C:comp-filter>`), due + " " + open + " " + zoned},
		{"no contact filter", people(``), ada + " " + alan},
		{"an empty contact filter", people(`<C:filter/>`), ada + " " + alan},
		{"the second EMAIL field", people(`<C:filter><C:prop-filter name="EMAIL"><C:text-match match-type="ends-with">EXAMPLE.NET</C:text-match></C:prop-filter></C:filter>`), ada},
		{"a parameter of a field", people(`<C:filter><C:prop-filter name="EMAIL"><C:param-filter name="TYPE"><C:text-match>home</C:text-match></C:param-filter></C:prop-filter></C:filter>`), ada},
		{"both filters under allof", people(`<C:filter test="allof"><C:prop-filter name="FN"><C:text-match>a</C:text-match></C:prop-filter><C:prop-filter name="EMAIL"><C:is-not-defined/></C:prop-filter></C:filter>`), alan},
		{"a field with an escaped comma", people(`<C:filter><C:prop-filter name="NOTE"><C:text-match match-type="equals">codes, machines</C:text-match></C:prop-filter></C:filter>`), alan},
		{"a negated match", people(`<C:filter><C:prop-filter name="FN"><C:text-match negate-condition="yes">turing</C:text-match></C:prop-filter></C:filter>`), ada},
	} {
		if query.got != query.want {
			t.Errorf("%s found %q, not %q", query.name, query.got, query.want)
		}
	}
}

// The events share a UID, so they are one recurring event and its replaced occurrences.
func recurring(events ...string) string {
	object := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//david//test//EN\r\n"
	for _, lines := range events {
		object += "BEGIN:VEVENT\r\nUID:recurring\r\nDTSTAMP:20260101T000000Z\r\n" + lines + "END:VEVENT\r\n"
	}
	return object + "END:VCALENDAR\r\n"
}

func TestRecurringEvents(t *testing.T) {
	url, _ := start(t)
	// Each object recurs daily at 09:00 in Berlin from Monday 2026-01-05 and lasts an hour.
	const dailyEvent = "DTSTART;TZID=Europe/Berlin:20260105T090000\r\nDURATION:PT1H\r\nRRULE:FREQ=DAILY;COUNT=5\r\n"
	store(t, url, [][2]string{
		{"/calendars/work/", ""},
		{"/calendars/work/plain.ics", recurring(dailyEvent)},
		{"/calendars/work/excepted.ics", recurring(dailyEvent + "EXDATE;TZID=Europe/Berlin:20260106T090000,20260107T090000\r\n")},
		{"/calendars/work/added.ics", recurring(dailyEvent + "RDATE;TZID=Europe/Berlin:20260120T090000\r\n")},
		{"/calendars/work/moved.ics", recurring(dailyEvent, "RECURRENCE-ID;TZID=Europe/Berlin:20260106T090000\r\nDTSTART;TZID=Europe/Berlin:20260113T150000\r\nDURATION:PT1H\r\n")},
		{"/calendars/work/allday.ics", recurring("DTSTART;VALUE=DATE:20260105\r\nRRULE:FREQ=WEEKLY;UNTIL=20260119\r\n")},
		{"/calendars/work/endless.ics", recurring("DTSTART:20260105T080000Z\r\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30\r\n")},
		{"/calendars/work/second.ics", recurring(dailyEvent + "RRULE:FREQ=DAILY;COUNT=30\r\n")},
		{"/calendars/work/future.ics", recurring(dailyEvent, "RECURRENCE-ID;RANGE=THISANDFUTURE;TZID=Europe/Berlin:20260106T090000\r\nDTSTART;TZID=Europe/Berlin:20260106T150000\r\nDURATION:PT1H\r\n")},
		{"/calendars/work/period.ics", recurring("DTSTART:20260105T080000Z\r\nDURATION:PT1H\r\nRDATE;VALUE=PERIOD:20260120T080000Z/20260120T200000Z\r\n")},
		{"/calendars/work/tuesdays.ics", recurring("DTSTART:20260105T080000Z\r\nDURATION:PT1H\r\nRRULE:FREQ=WEEKLY;BYDAY=TU;COUNT=2\r\n")},
		{"/calendars/work/refused.ics", recurring("DTSTART:20260105T080000Z\r\nRRULE:FREQ=DAILY;COUNT=0\r\n")},
		{"/calendars/work/bare.ics", recurring("DTSTART:20260105\r\nDTEND:20260106\r\n")},
		{"/calendars/work/hours.ics", recurring("DTSTART;VALUE=DATE:20260105\r\nRRULE:FREQ=WEEKLY;BYHOUR=9;COUNT=2\r\n")},
		{"/calendars/work/local.ics", recurring("DTSTART:20260105T080000\r\nDURATION:PT1H\r\nRRULE:FREQ=DAILY;UNTIL=20260106T080000\r\n")},
		{"/calendars/work/untildated.ics", recurring("DTSTART;VALUE=DATE:20260105\r\nRRULE:FREQ=WEEKLY;UNTIL=20260119T000000Z\r\n")},
		{"/calendars/work/untillocal.ics", recurring("DTSTART:20260105T080000Z\r\nDURATION:PT1H\r\nRRULE:FREQ=DAILY;UNTIL=20260106T080000\r\n")},
		{"/calendars/work/zone.ics", recurring("DTSTART;TZID=Nowhere/City:20260105T090000\r\n")},
	})
	// 09:00 in Berlin is 08:00 UTC in January. Past their starts, a query leaves out the object whose rule
	// reaches its limit, the one whose rule has COUNT=0, and the two whose UNTIL has another form than
	// their start. It always leaves out the object of an unknown TZID and the one whose dates lack VALUE=DATE.
	for _, query := range []struct{ name, timeRange, want string }{
		{"the hour of the starts", `start="20260105T080000Z" end="20260105T090000Z"`, "added allday endless excepted future hours local moved period plain refused second tuesdays untildated untillocal"},
		{"Tuesday's occurrence", `start="20260106T080000Z" end="20260106T090000Z"`, "added local plain second tuesdays"},
		{"the hour before Tuesday's occurrence", `start="20260106T070000Z" end="20260106T080000Z"`, ""},
		{"the last minute of Friday's occurrence", `start="20260109T085900Z" end="20260109T120000Z"`, "added excepted future moved plain second"},
		{"the day after the last occurrence", `start="20260110T000000Z" end="20260111T000000Z"`, ""},
		{"the time that the replacement has", `start="20260113T140000Z" end="20260113T150000Z"`, "moved"},
		{"the added date", `start="20260120T000000Z" end="20260121T000000Z"`, "added period"},
		{"the third hour of the added period", `start="20260120T100000Z" end="20260120T110000Z"`, ""},
		{"the third Monday", `start="20260119T120000Z" end="20260119T130000Z"`, "allday"},
		{"the fourth Monday", `start="20260126T000000Z" end="20260127T000000Z"`, ""},
		{"every time from Friday on", `start="20260109T090000Z"`, "added allday hours moved period tuesdays"},
		{"the first hour of the second Monday", `start="20260112T000000Z" end="20260112T010000Z"`, "allday hours"},
	} {
		got, _ := report(t, url+"/calendars/work/", `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/></D:prop>
			<C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT"><C:time-range `+query.timeRange+`/></C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`)
		for index, path := range got {
			got[index] = strings.TrimSuffix(strings.TrimPrefix(path, "/calendars/work/"), ".ics")
		}
		if strings.Join(got, " ") != query.want {
			t.Errorf("%s found %v, not %s", query.name, got, query.want)
		}
	}
}

func TestSyncWithLimit(t *testing.T) {
	url, _ := start(t)
	store(t, url, [][2]string{
		{"/calendars/tasks/", ""},
		{"/calendars/tasks/c.ics", todo("c", "")},
		{"/calendars/tasks/a.ics", todo("a", "")},
		{"/calendars/tasks/b.ics", todo("b", "")},
	})
	// Each report takes the 2 earliest changes after its token, and a truncated one also names the collection.
	const collection, firstPath, secondPath, thirdPath, fourthPath = "/calendars/tasks/", "/calendars/tasks/a.ics", "/calendars/tasks/b.ics", "/calendars/tasks/c.ics", "/calendars/tasks/d.ics"
	token := ""
	for index, want := range []string{collection + " " + thirdPath + " " + firstPath, collection + " " + secondPath + " " + fourthPath, firstPath, ""} {
		var paths []string
		paths, token = report(t, url+collection, `<D:sync-collection xmlns:D="DAV:"><D:sync-token>`+token+`</D:sync-token><D:sync-level>1</D:sync-level>
			<D:limit><D:nresults>2</D:nresults></D:limit><D:prop><D:getetag/></D:prop></D:sync-collection>`)
		if strings.Join(paths, " ") != want {
			t.Errorf("sync %d of at most 2 changes names %v, not %s", index, paths, want)
		}
		// After the first report, fourthPath arrives and firstPath leaves.
		if index == 0 {
			store(t, url, [][2]string{{fourthPath, todo("d", "")}})
			if code := send(t, "DELETE", url+firstPath, ""); code != http.StatusNoContent {
				t.Fatalf("DELETE answered %d", code)
			}
		}
	}
}

func TestCalendarOfOneComponentType(t *testing.T) {
	url, httpClient := start(t)
	makeCalendar := func(path, component string) int {
		return send(t, "MKCALENDAR", url+path, `<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:set><D:prop>
			<C:supported-calendar-component-set><C:comp name="`+component+`"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`)
	}
	if code := makeCalendar("/calendars/busy/", "VFREEBUSY"); code != http.StatusForbidden {
		t.Errorf("MKCALENDAR for VFREEBUSY answered %d", code)
	}
	if code := makeCalendar("/calendars/tasks/", "VTODO"); code != http.StatusCreated {
		t.Fatalf("MKCALENDAR for VTODO answered %d", code)
	}
	store(t, url, [][2]string{{"/calendars/all/", ""}, {"/calendars/all/event.ics", recurring("DTSTART:20260105T080000Z\r\n")}, {"/calendars/all/task.ics", todo("task", "")}})
	client, err := caldav.NewClient(httpClient, url)
	if err != nil {
		t.Fatal(err)
	}
	calendars, err := client.FindCalendars(context.Background(), "/calendars/")
	if err != nil || len(calendars) != 2 || len(calendars[0].SupportedComponentSet) != 3 || !slices.Equal(calendars[1].SupportedComponentSet, []string{"VTODO"}) {
		t.Fatalf("calendars %+v, %v", calendars, err)
	}
	for _, request := range []struct {
		method, path, body string
		code               int
	}{
		{"PUT", "/calendars/tasks/event.ics", recurring("DTSTART:20260105T080000Z\r\n"), http.StatusForbidden},
		{"PUT", "/calendars/tasks/own.ics", todo("own", ""), http.StatusCreated},
		{"COPY", "/calendars/all/event.ics", "", http.StatusForbidden},
		{"MOVE", "/calendars/all/event.ics", "", http.StatusForbidden},
		{"COPY", "/calendars/all/task.ics", "", http.StatusCreated},
	} {
		if code := send(t, request.method, url+request.path, request.body, "Destination", url+"/calendars/tasks/copy.ics"); code != request.code {
			t.Errorf("%s %s answered %d, not %d", request.method, request.path, code, request.code)
		}
	}
}

func TestCopyAndMove(t *testing.T) {
	url, httpClient := start(t)
	client, err := caldav.NewClient(httpClient, url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, path := range []string{"/calendars/a/", "/calendars/b/", "/addressbooks/c/"} {
		send(t, "MKCOL", url+path, "")
	}
	send(t, "PUT", url+"/calendars/a/one.ics", todo("one", ""))
	send(t, "PUT", url+"/calendars/a/two.ics", todo("two", ""))
	before, err := client.SyncCollection(ctx, "/calendars/a/", &caldav.SyncQuery{})
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct {
		method, from, to, overwrite string
		want                        int
	}{
		{"MOVE", "/calendars/a/one.ics", "/calendars/b/one.ics", "", http.StatusCreated},
		{"COPY", "/calendars/a/two.ics", "/calendars/b/two.ics", "", http.StatusCreated},
		{"COPY", "/calendars/a/two.ics", "/calendars/b/one.ics", "F", http.StatusPreconditionFailed},
		{"COPY", "/calendars/a/two.ics", "/calendars/b/one.ics", "T", http.StatusNoContent},
		{"MOVE", "/calendars/a/two.ics", "/addressbooks/c/two.ics", "", http.StatusForbidden},
		{"MOVE", "/calendars/a/two.ics", "/calendars/absent/two.ics", "", http.StatusConflict},
		{"MOVE", "/calendars/a/one.ics", "/calendars/b/three.ics", "", http.StatusNotFound},
	} {
		if got := send(t, request.method, url+request.from, "", "Destination", url+request.to, "Overwrite", request.overwrite); got != request.want {
			t.Errorf("%s %s to %s answered %d, not %d", request.method, request.from, request.to, got, request.want)
		}
	}
	after, err := client.SyncCollection(ctx, "/calendars/a/", &caldav.SyncQuery{SyncToken: before.SyncToken})
	if err != nil || len(after.Updated) != 0 || len(after.Deleted) != 1 || after.Deleted[0] != "/calendars/a/one.ics" {
		t.Fatalf("the source's sync after the move %+v, %v", after, err)
	}
	target, err := client.SyncCollection(ctx, "/calendars/b/", &caldav.SyncQuery{})
	if err != nil || len(target.Updated) != 2 {
		t.Fatalf("the destination's sync %+v, %v", target, err)
	}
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
	inRange := func(start, end time.Time) []string {
		found, err := client.QueryCalendar(ctx, "/calendars/work/", &caldav.CalendarQuery{
			CompRequest: caldav.CalendarCompRequest{Name: "VCALENDAR", AllProps: true, AllComps: true},
			CompFilter: caldav.CompFilter{Name: "VCALENDAR", Comps: []caldav.CompFilter{
				{Name: "VEVENT", Start: start, End: end}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, object := range found {
			paths = append(paths, object.Path)
		}
		return paths
	}
	// March 2026 holds occurrences of the weekly event alone, February 9 to 11 holds both, and 2025 holds neither.
	if got := inRange(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)); len(got) != 1 || got[0] != "/calendars/work/weekly.ics" {
		t.Errorf("March query found %v", got)
	}
	if got := inRange(time.Date(2026, 2, 9, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 11, 0, 0, 0, 0, time.UTC)); len(got) != 2 {
		t.Errorf("February query found %v", got)
	}
	if got := inRange(time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 3, 8, 0, 0, 0, 0, time.UTC)); len(got) != 0 {
		t.Errorf("2025 query found %v", got)
	}

	fetched, err := client.MultiGetCalendar(ctx, "/calendars/work/", &caldav.CalendarMultiGet{
		Paths:       []string{"/calendars/work/single.ics"},
		CompRequest: caldav.CalendarCompRequest{Name: "VCALENDAR", AllProps: true, AllComps: true},
	})
	if err != nil || len(fetched) != 1 || fetched[0].Data.Events()[0].Props.Get(ical.PropUID).Value != "single" {
		t.Fatalf("multiget %+v, %v", fetched, err)
	}
	first, err := client.SyncCollection(ctx, "/calendars/work/", &caldav.SyncQuery{})
	if err != nil || len(first.Updated) != 2 || len(first.Deleted) != 0 {
		t.Fatalf("first sync %+v, %v", first, err)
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
	second, err := client.SyncCollection(ctx, "/calendars/work/", &caldav.SyncQuery{SyncToken: first.SyncToken})
	if err != nil || len(second.Updated) != 0 || len(second.Deleted) != 1 || second.Deleted[0] != "/calendars/work/single.ics" {
		t.Fatalf("second sync %+v, %v", second, err)
	}
	third, err := client.SyncCollection(ctx, "/calendars/work/", &caldav.SyncQuery{SyncToken: second.SyncToken})
	if err != nil || len(third.Updated)+len(third.Deleted) != 0 {
		t.Fatalf("third sync %+v, %v", third, err)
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
	found, err := client.QueryAddressBook(ctx, "/addressbooks/people/", &carddav.AddressBookQuery{
		DataRequest: carddav.AddressDataRequest{AllProp: true},
		PropFilters: []carddav.PropFilter{{Name: vcard.FieldFormattedName, TextMatches: []carddav.TextMatch{{Text: "Turing"}}}},
	})
	if err != nil || len(found) != 1 || found[0].Path != "/addressbooks/people/Alan.vcf" {
		t.Fatalf("query %+v, %v", found, err)
	}
	synced, err := client.SyncCollection(ctx, "/addressbooks/people/", &carddav.SyncQuery{})
	if err != nil || len(synced.Updated) != 2 {
		t.Fatalf("sync %+v, %v", synced, err)
	}
	ada, err := client.GetAddressObject(ctx, "/addressbooks/people/Ada.vcf")
	if err != nil || ada.Card.Value(vcard.FieldFormattedName) != "Ada Lovelace" {
		t.Fatalf("GET of a contact %+v, %v", ada, err)
	}
}

func TestRefusals(t *testing.T) {
	url, _ := start(t)
	calendarOf := func(lines string) string { return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + lines + "END:VCALENDAR\r\n" }
	request, _ := http.NewRequest("PROPFIND", url+"/", nil)
	request.SetBasicAuth("tester", "wrong")
	response, err := http.DefaultClient.Do(request)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a wrong password answered %v, %v", response.StatusCode, err)
	}
	request, _ = http.NewRequest(http.MethodOptions, url+"/", nil)
	request.SetBasicAuth("tester", testPassword)
	response, err = http.DefaultClient.Do(request)
	if err != nil || !strings.Contains(response.Header.Get("DAV"), "calendar-access") || !strings.Contains(response.Header.Get("Allow"), "REPORT") {
		t.Fatalf("OPTIONS answered %+v, %v", response.Header, err)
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
		{"MKCOL", "/calendars/work/", "", http.StatusCreated},
		{"PUT", "/calendars/work/card.ics", "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:card\r\nFN:Ada\r\nEND:VCARD\r\n", http.StatusBadRequest},
		{"PUT", "/calendars/work/types.ics", calendarOf("BEGIN:VEVENT\r\nUID:a\r\nEND:VEVENT\r\nBEGIN:VTODO\r\nUID:a\r\nEND:VTODO\r\n"), http.StatusBadRequest},
		{"PUT", "/calendars/work/uids.ics", calendarOf("BEGIN:VEVENT\r\nUID:a\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:b\r\nEND:VEVENT\r\n"), http.StatusBadRequest},
		{"PUT", "/calendars/work/nameless.ics", calendarOf("BEGIN:VEVENT\r\nSUMMARY:a\r\nEND:VEVENT\r\n"), http.StatusBadRequest},
		{"PUT", "/calendars/work/message.ics", calendarOf("METHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:a\r\nEND:VEVENT\r\n"), http.StatusBadRequest},
		{"PUT", "/calendars/work/zone.ics", calendarOf("BEGIN:VTIMEZONE\r\nTZID:Europe/Berlin\r\nEND:VTIMEZONE\r\n"), http.StatusBadRequest},
		{"PUT", "/calendars/work/after.ics", calendarOf("BEGIN:VEVENT\r\nUID:a\r\nEND:VEVENT\r\n") + "SUMMARY:after\r\n", http.StatusBadRequest},
		{"PUT", "/calendars/work/taken.ics", calendarOf("BEGIN:VTIMEZONE\r\nTZID:Europe/Berlin\r\nEND:VTIMEZONE\r\nBEGIN:VEVENT\r\nUID:a\\,b\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:a,b\r\nEND:VEVENT\r\n"), http.StatusCreated},
		{"GET", "/addressbooks/people/absent.vcf", "", http.StatusNotFound},
		{"REPORT", "/addressbooks/people/", "", http.StatusBadRequest},
		{"REPORT", "/addressbooks/people/", `<D:expand-property xmlns:D="DAV:"/>`, http.StatusForbidden},
		{"REPORT", "/addressbooks/people/", `<C:calendar-query xmlns:C="urn:ietf:params:xml:ns:caldav"><C:filter><C:comp-filter name="VCALENDAR"><C:time-range start="tomorrow"/></C:comp-filter></C:filter></C:calendar-query>`, http.StatusBadRequest},
		{"REPORT", "/addressbooks/", `<D:sync-collection xmlns:D="DAV:"><D:sync-token>urn:david:sync:5</D:sync-token></D:sync-collection>`, http.StatusForbidden},
		{"REPORT", "/addressbooks/people/", `<D:sync-collection xmlns:D="DAV:"><D:sync-token>urn:david:sync:5</D:sync-token></D:sync-collection>`, http.StatusForbidden},
		{"REPORT", "/addressbooks/people/", `<D:sync-collection xmlns:D="DAV:"><D:sync-token>another server's token</D:sync-token></D:sync-collection>`, http.StatusForbidden},
		{"REPORT", "/addressbooks/", `<C:addressbook-query xmlns:C="urn:ietf:params:xml:ns:carddav"/>`, http.StatusForbidden},
		{"PROPPATCH", "/addressbooks/absent/", "", http.StatusForbidden},
		{"DELETE", "/addressbooks/absent/", "", http.StatusNotFound},
		{"DELETE", "/addressbooks/", "", http.StatusForbidden},
	} {
		if got := send(t, refused.method, url+refused.path, refused.body); got != refused.want {
			t.Errorf("%s %s answered %d, not %d", refused.method, refused.path, got, refused.want)
		}
	}
}
