// The david command serves one user's calendars and address books over CalDAV and CardDAV, from files
// under a data directory. "david hash" prints the hash of a password that it reads from a terminal
// whose echo it turns off.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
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
		var settings syscall.Termios
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&settings))); errno != 0 {
			log.Fatal("Standard input must be a terminal, because \"david hash\" reads the password there with the echo off.")
		}
		// A signal waits in the channel until the terminal has its settings again.
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		withoutEcho := settings
		withoutEcho.Lflag &^= syscall.ECHO
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&withoutEcho))); errno != 0 {
			log.Fatal(errno)
		}
		fmt.Fprint(os.Stderr, "Password: ")
		lines := make(chan string, 1)
		go func() {
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			lines <- line
		}()
		var password string
		var received os.Signal
		select {
		case password = <-lines:
		case received = <-signals:
		}
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&settings)))
		// The typed line end stays hidden while the echo is off, so standard error gets one here.
		fmt.Fprintln(os.Stderr)
		if received != nil {
			log.Fatalf("The signal %q ended \"david hash\" before it read a password.", received)
		}
		if errno != 0 {
			log.Fatal(errno)
		}
		signal.Stop(signals)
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
