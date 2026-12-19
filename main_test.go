package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"
	"golang.org/x/crypto/bcrypt"
)

const testPassword = "correct horse"

func start(t *testing.T) (string, webdav.HTTPClient) {
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	listening := httptest.NewServer(&server{user: "tester", passwordHash: hash})
	t.Cleanup(listening.Close)
	return listening.URL, webdav.HTTPClientWithBasicAuth(http.DefaultClient, "tester", testPassword)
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
}

func TestAddressBook(t *testing.T) {
	url, httpClient := start(t)
	client, err := carddav.NewClient(httpClient, url)
	if err != nil {
		t.Fatal(err)
	}
	home, err := client.FindAddressBookHomeSet(context.Background(), "/principal/")
	if err != nil || home != "/addressbooks/" {
		t.Fatalf("home %q, %v", home, err)
	}
}

func TestRefusals(t *testing.T) {
	url, _ := start(t)
	for _, refused := range []struct {
		path, password string
		want           int
	}{
		{"/", "wrong", http.StatusUnauthorized},
		{"/elsewhere/a/b", testPassword, http.StatusNotFound},
	} {
		request, err := http.NewRequest("PROPFIND", url+refused.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.SetBasicAuth("tester", refused.password)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != refused.want {
			t.Errorf("PROPFIND %s answered %d, not %d", refused.path, response.StatusCode, refused.want)
		}
	}
}
