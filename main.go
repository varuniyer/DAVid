//go:build linux && (arm64 || amd64)

// The david command serves one user's calendars and address books over CalDAV and CardDAV, and a tree of
// files over WebDAV, from files under a data directory. "david hash" prints the hash of a password that it reads from a terminal
// whose echo it turns off.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	pbkdf2passwords "PBKDF2-passwords"
)

// A server's requestMutex admits one request at a time under /calendars/ and /addressbooks/, so each of those requests reads and writes the files alone.
type server struct {
	dataDirectory string
	user          string
	passwordCheck *pbkdf2passwords.Check
	requestMutex  sync.Mutex
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "hash" {
		if err := pbkdf2passwords.HashCommand("david hash", pbkdf2passwords.NameFirst); err != nil {
			log.Fatal(err)
		}
		return
	}
	listen := flag.String("listen", "127.0.0.1:5232", "TCP address to serve HTTP on, or fd/N for the listening stream socket that file descriptor N holds")
	dataDirectory := flag.String("data-directory", "", "directory that holds the calendars, the address books, and the files")
	user := flag.String("user", "", "name of the one user")
	passwordHashFile := flag.String("password-hash", "", "file that holds the line that \"david hash\" printed for the user's password")
	flag.Parse()
	if *dataDirectory == "" || *user == "" || *passwordHashFile == "" {
		flag.Usage()
		os.Exit(2)
	}
	passwordHash, err := os.ReadFile(*passwordHashFile)
	if err != nil {
		log.Fatal(err)
	}
	check, err := pbkdf2passwords.NameFirst.Read(strings.TrimSpace(string(passwordHash)), nil)
	if err == pbkdf2passwords.ErrForm {
		log.Fatal("The password hash file holds a line that \"david hash\" printed.")
	}
	if err != nil {
		log.Fatal(err)
	}
	httpServer := &http.Server{
		Addr:              *listen,
		Handler:           &server{dataDirectory: *dataDirectory, user: *user, passwordCheck: check},
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
	}
	number, isInherited := strings.CutPrefix(*listen, "fd/")
	if !isInherited {
		log.Fatal(httpServer.ListenAndServe())
	}
	descriptor, err := strconv.ParseUint(number, 10, 31)
	if err != nil {
		log.Fatalf("-listen takes fd/N with a file descriptor's number N, and got %q.", *listen)
	}
	inherited := os.NewFile(uintptr(descriptor), *listen)
	listener, err := net.FileListener(inherited)
	if err != nil {
		log.Fatal(err)
	}
	// The listener holds its own duplicate of the descriptor.
	inherited.Close()
	log.Fatal(httpServer.Serve(listener))
}
