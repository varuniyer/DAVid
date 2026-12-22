package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-webdav"
)

// filesClient serves a new data directory and returns a WebDAV client for the server with the data directory and the server's URL.
func filesClient(t *testing.T) (*webdav.Client, string, string) {
	dataDirectory := t.TempDir()
	url, authenticated := startAt(t, dataDirectory)
	client, err := webdav.NewClient(authenticated, url)
	if err != nil {
		t.Fatal(err)
	}
	return client, dataDirectory, url
}

func write(t *testing.T, client *webdav.Client, name, content string) {
	writer, err := client.Create(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(writer, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, client *webdav.Client, name string) string {
	reader, err := client.Open(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func listed(t *testing.T, client *webdav.Client, name string) []string {
	entries, err := client.ReadDir(context.Background(), name, false)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

func TestFilesRoundTrip(t *testing.T) {
	client, dataDirectory, _ := filesClient(t)
	ctx := context.Background()
	if err := client.Mkdir(ctx, "/files/docs"); err != nil {
		t.Fatal(err)
	}
	write(t, client, "/files/docs/a.txt", "first")
	write(t, client, "/files/docs/a.txt", "second, longer")
	if got := read(t, client, "/files/docs/a.txt"); got != "second, longer" {
		t.Fatalf("a.txt reads %q", got)
	}
	information, err := client.Stat(ctx, "/files/docs/a.txt")
	if err != nil || information.Size != int64(len("second, longer")) || information.IsDir || information.ETag == "" {
		t.Fatalf("Stat of a.txt gave %+v, %v", information, err)
	}
	if got, want := listed(t, client, "/files/docs"), []string{"/files/docs/", "/files/docs/a.txt"}; !slices.Equal(got, want) {
		t.Fatalf("the listing of /docs is %v, want %v", got, want)
	}
	if entries, _ := os.ReadDir(filepath.Join(dataDirectory, filesHome, "docs")); len(entries) != 1 {
		t.Fatalf("the directory holds %d entries after two uploads, want the file alone", len(entries))
	}
	if err := client.RemoveAll(ctx, "/files/docs", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Stat(ctx, "/files/docs"); err == nil {
		t.Fatal("/files/docs exists after its deletion")
	}
}

func TestFilesCopyAndMove(t *testing.T) {
	client, _, url := filesClient(t)
	ctx := context.Background()
	for _, directory := range []string{"/files/src", "/files/src/inner"} {
		if err := client.Mkdir(ctx, directory); err != nil {
			t.Fatal(err)
		}
	}
	write(t, client, "/files/src/inner/b.txt", "bee")
	if err := client.Copy(ctx, "/files/src", "/files/copy", nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, client, "/files/copy/inner/b.txt"); got != "bee" {
		t.Fatalf("the copy's b.txt reads %q", got)
	}
	if err := client.Move(ctx, "/files/copy", "/files/moved", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Stat(ctx, "/files/copy"); err == nil {
		t.Fatal("/files/copy exists after its move")
	}
	if got := read(t, client, "/files/moved/inner/b.txt"); got != "bee" {
		t.Fatalf("the moved b.txt reads %q", got)
	}
	if code := send(t, "COPY", url+"/files/src/inner/b.txt", "", "Destination", url+"/files/moved/inner/b.txt", "Overwrite", "F"); code != http.StatusPreconditionFailed {
		t.Fatalf("a COPY onto an existing file with Overwrite F answered %d", code)
	}
	if code := send(t, "COPY", url+"/files/src/inner/b.txt", "", "Destination", url+"/files/moved/inner/b.txt"); code != http.StatusNoContent {
		t.Fatalf("a COPY onto an existing file answered %d", code)
	}
	if code := send(t, "MOVE", url+"/files/src", "", "Destination", url+"/files/src/inner/in-itself"); code != http.StatusForbidden {
		t.Fatalf("a MOVE of a directory into itself answered %d", code)
	}
}

func TestFilesRefusals(t *testing.T) {
	_, dataDirectory, url := filesClient(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDirectory, filesHome), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dataDirectory, filesHome, "escape")); err != nil {
		t.Fatal(err)
	}
	for _, refused := range []struct {
		method, path, body string
		headers            []string
	}{
		{"GET", "/files/escape/secret", "", nil},
		{"PUT", "/files/escape/planted", "planted", nil},
		{"MKCOL", "/files/escape/made", "", nil},
		{"DELETE", "/files/escape/secret", "", nil},
		{"GET", "/files/%2e%2e/files/escape", "", nil},
		{"PUT", "/files/a/../../planted", "planted", nil},
		{"PUT", "/files/.david-upload-1", "planted", nil},
		{"PUT", "/files/missing/file", "planted", nil},
		{"PUT", "/files/", "planted", nil},
		{"DELETE", "/files/", "", nil},
		{"MOVE", "/files/escape", "", []string{"Destination", url + "/files/moved"}},
		{"PROPFIND", "/files/", "", []string{"Depth", "infinity"}},
		{"LOCK", "/files/", "", nil},
	} {
		if code := send(t, refused.method, url+refused.path, refused.body, refused.headers...); code < 400 {
			t.Errorf("%s %s answered %d", refused.method, refused.path, code)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "planted")); err == nil {
		t.Error("a request wrote a file outside the files tree")
	}
	if _, err := os.Stat(filepath.Join(outside, "made")); err == nil {
		t.Error("a request made a directory outside the files tree")
	}
	if content, err := os.ReadFile(filepath.Join(outside, "secret")); err != nil || string(content) != "secret" {
		t.Errorf("the file outside the files tree reads %q, %v", content, err)
	}
	if entries, _ := os.ReadDir(dataDirectory); len(entries) != 1 || entries[0].Name() != filesHome {
		t.Errorf("the data directory holds %v, want the files tree alone", entries)
	}
}

func TestFilesConditionsAndRanges(t *testing.T) {
	client, _, url := filesClient(t)
	write(t, client, "/files/r.txt", "0123456789")
	request, _ := http.NewRequest("GET", url+"/files/r.txt", nil)
	request.SetBasicAuth("tester", testPassword)
	request.Header.Set("Range", "bytes=2-4")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusPartialContent || string(body) != "234" {
		t.Fatalf("a range request answered %d with %q", response.StatusCode, body)
	}
	tag := response.Header.Get("ETag")
	if code := send(t, "PUT", url+"/files/r.txt", "x", "If-Match", `"other"`); code != http.StatusPreconditionFailed {
		t.Fatalf("a PUT under a wrong If-Match answered %d", code)
	}
	if code := send(t, "PUT", url+"/files/r.txt", "x", "If-None-Match", "*"); code != http.StatusPreconditionFailed {
		t.Fatalf("a PUT of an existing file under If-None-Match answered %d", code)
	}
	if code := send(t, "PUT", url+"/files/r.txt", "replaced", "If-Match", tag); code != http.StatusNoContent {
		t.Fatalf("a PUT under the file's tag answered %d", code)
	}
	if got := read(t, client, "/files/r.txt"); !strings.HasPrefix(got, "replaced") {
		t.Fatalf("r.txt reads %q", got)
	}
}
