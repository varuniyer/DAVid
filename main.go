// The david command is a CalDAV and CardDAV server for one user. "david hash" reads a password from
// standard input and prints its bcrypt hash.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type server struct {
	user         string
	passwordHash []byte
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "hash" {
		password, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		hash, err := bcrypt.GenerateFromPassword([]byte(strings.TrimRight(password, "\r\n")), bcrypt.DefaultCost)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(hash))
		return
	}
	listen := flag.String("listen", "127.0.0.1:5232", "address to serve HTTP on")
	user := flag.String("user", "", "name of the one user")
	passwordHashFile := flag.String("password-hash", "", "file that holds the bcrypt hash of the user's password")
	flag.Parse()
	if *user == "" || *passwordHashFile == "" {
		flag.Usage()
		os.Exit(2)
	}
	passwordHash, err := os.ReadFile(*passwordHashFile)
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal((&http.Server{
		Addr:              *listen,
		Handler:           &server{user: *user, passwordHash: bytes.TrimSpace(passwordHash)},
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
	}).ListenAndServe())
}
