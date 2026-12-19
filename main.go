// The david command serves one user's calendars and address books over CalDAV and CardDAV, from files
// under a data directory. "david hash" reads a password from standard input and prints its hash.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// A server's mutex admits one request at a time, so each request reads and writes the files alone.
type server struct {
	data          string
	user          string
	passwordCheck *passwordCheck
	mutex         sync.Mutex
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "hash" {
		password, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		// The count is OWASP's for PBKDF2-HMAC-SHA-256.
		hash, err := hashPassword(strings.TrimRight(password, "\r\n"), 600000, randomBytes(16))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(hash)
		return
	}
	listen := flag.String("listen", "127.0.0.1:5232", "address to serve HTTP on")
	data := flag.String("data", "", "directory that holds the calendars and address books")
	user := flag.String("user", "", "name of the one user")
	passwordHashFile := flag.String("password-hash", "", "file that holds the line that \"david hash\" printed for the user's password")
	flag.Parse()
	if *data == "" || *user == "" || *passwordHashFile == "" {
		flag.Usage()
		os.Exit(2)
	}
	passwordHash, err := os.ReadFile(*passwordHashFile)
	if err != nil {
		log.Fatal(err)
	}
	check, err := readPasswordHash(strings.TrimSpace(string(passwordHash)))
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal((&http.Server{
		Addr:              *listen,
		Handler:           &server{data: *data, user: *user, passwordCheck: check},
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
	}).ListenAndServe())
}
