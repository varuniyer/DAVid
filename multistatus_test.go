package main

import (
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

// A collection's PROPFIND with calendar-data passes 64 KiB long before its last member.
func TestALongMultistatusIsSentAsItIsBuilt(t *testing.T) {
	dataDirectory := t.TempDir()
	url, _ := startAt(t, dataDirectory)
	store(t, url, [][2]string{{"/calendars/tasks/", ""}})
	for index := range 100 {
		uid := "task" + strconv.Itoa(1000+index)
		store(t, url, [][2]string{{"/calendars/tasks/" + uid + ".ics", todo(uid, "DESCRIPTION:"+strings.Repeat("v", 4<<10)+"\r\n")}})
	}
	propfind := func() (*http.Response, []byte, error) {
		request, err := http.NewRequest("PROPFIND", url+"/calendars/tasks/",
			strings.NewReader(`<D:propfind xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><C:calendar-data/></D:prop></D:propfind>`))
		if err != nil {
			t.Fatal(err)
		}
		request.SetBasicAuth("tester", testPassword)
		request.Header.Set("Depth", "1")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return nil, nil, err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return response, body, err
	}
	response, body, err := propfind()
	if err != nil || response.StatusCode != http.StatusMultiStatus || response.ContentLength != -1 {
		t.Fatalf("PROPFIND answered %v, %v", response, err)
	}
	answer, err := parseXML(strings.NewReader(string(body)))
	if err != nil || len(answer.Children) != 101 {
		t.Fatalf("the multistatus holds another count than 101 responses, %v", err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of any mode")
	}
	unreadable := func(name string) {
		if err := os.Chmod(dataDirectory+"/calendars/tasks/"+name, 0); err != nil {
			t.Fatal(err)
		}
	}
	unreadable("task1099.ics")
	if _, _, err := propfind(); err == nil {
		t.Fatal("a reply that lost its last member reads as whole")
	}
	unreadable("task1000.ics")
	if response, _, err := propfind(); err != nil || response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("a failure ahead of the first bytes answered %v, %v", response, err)
	}
}
