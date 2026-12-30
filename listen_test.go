package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pbkdf2passwords "PBKDF2-passwords"
)

// writePasswordHash writes testPassword's hash to a new file and returns the file's path.
func writePasswordHash(t *testing.T) string {
	t.Helper()
	hash, err := pbkdf2passwords.NameFirst.Hash(testPassword, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	hashFile := filepath.Join(t.TempDir(), "hash")
	if err := os.WriteFile(hashFile, []byte(hash+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return hashFile
}

func TestServesAnInheritedSocket(t *testing.T) {
	built, hashFile := buildBinary(t), writePasswordHash(t)
	for network, address := range map[string]string{"unix": filepath.Join(t.TempDir(), "socket"), "tcp": "127.0.0.1:0"} {
		t.Run(network, func(t *testing.T) {
			listener, err := net.Listen(network, address)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			passed, err := listener.(interface{ File() (*os.File, error) }).File()
			if err != nil {
				t.Fatal(err)
			}
			defer passed.Close()
			var printed bytes.Buffer
			serving := exec.Command(built, "-listen", "fd/3", "-data-directory", t.TempDir(), "-user", "tester", "-password-hash", hashFile)
			serving.ExtraFiles = []*os.File{passed}
			serving.Stderr = &printed
			if err := serving.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				serving.Process.Kill()
				serving.Wait()
				if t.Failed() {
					t.Logf("david printed %q", printed.String())
				}
			})
			// Closing the parent's descriptors leaves the child as the socket's one holder, so a child that ends refuses connections.
			if unix, isUnix := listener.(*net.UnixListener); isUnix {
				unix.SetUnlinkOnClose(false)
			}
			listener.Close()
			passed.Close()
			client := &http.Client{
				Timeout:       10 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
				Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, network, listener.Addr().String())
				}},
			}
			defer client.CloseIdleConnections()
			// forwarded makes a request as a TLS proxy forwards it, with the public host name and forwarded headers.
			forwarded := func(method, path, password, body, destination string) (*http.Response, string) {
				request, err := http.NewRequest(method, "http://david.example.ts.net"+path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				request.SetBasicAuth("tester", password)
				request.Header.Set("X-Forwarded-For", "100.64.0.1")
				request.Header.Set("X-Forwarded-Host", "david.example.ts.net")
				request.Header.Set("X-Forwarded-Proto", "https")
				if destination != "" {
					request.Header.Set("Destination", "https://david.example.ts.net"+destination)
				}
				response, err := client.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				answer, err := io.ReadAll(response.Body)
				if err != nil {
					t.Fatal(err)
				}
				return response, string(answer)
			}
			if response, _ := forwarded("PROPFIND", "/principal/", "wrong", "", ""); response.StatusCode != http.StatusUnauthorized {
				t.Errorf("a wrong password got %d", response.StatusCode)
			}
			if response, _ := forwarded("GET", "/.well-known/caldav", testPassword, "", ""); response.Header.Get("Location") != principalPath {
				t.Errorf("the well-known path redirects to %q", response.Header.Get("Location"))
			}
			for _, request := range []struct {
				method, path, body, destination string
				want                            int
			}{
				{"MKCOL", "/calendars/a/", "", "", http.StatusCreated},
				{"PUT", "/calendars/a/one.ics", todo("one", ""), "", http.StatusCreated},
				{"COPY", "/calendars/a/one.ics", "", "/calendars/a/two.ics", http.StatusCreated},
				{"PUT", "/files/one.txt", "content", "", http.StatusCreated},
				{"MOVE", "/files/one.txt", "", "/files/two.txt", http.StatusCreated},
			} {
				if response, _ := forwarded(request.method, request.path, testPassword, request.body, request.destination); response.StatusCode != request.want {
					t.Errorf("%s %s answered %d, not %d", request.method, request.path, response.StatusCode, request.want)
				}
			}
			response, answer := forwarded("REPORT", "/calendars/a/", testPassword, `<C:calendar-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><C:calendar-data/></D:prop><D:href>https://david.example.ts.net/calendars/a/two.ics</D:href></C:calendar-multiget>`, "")
			if response.StatusCode != http.StatusMultiStatus || !strings.Contains(answer, "UID:one") {
				t.Errorf("a multiget of an https href answered %d with %q", response.StatusCode, answer)
			}
		})
	}
}

func TestRefusesAListenDescriptorWithoutASocket(t *testing.T) {
	built, hashFile := buildBinary(t), writePasswordHash(t)
	// Descriptor 3 holds the password hash file, which is a regular file.
	regular, err := os.Open(hashFile)
	if err != nil {
		t.Fatal(err)
	}
	defer regular.Close()
	for _, listen := range []string{"fd/3", "fd/-1", "fd/three", "fd/"} {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		serving := exec.CommandContext(ctx, built, "-listen", listen, "-data-directory", t.TempDir(), "-user", "tester", "-password-hash", hashFile)
		serving.ExtraFiles = []*os.File{regular}
		if printed, err := serving.CombinedOutput(); serving.ProcessState.ExitCode() != 1 {
			t.Errorf("-listen %s ended with %v and printed %q", listen, err, printed)
		}
	}
}
