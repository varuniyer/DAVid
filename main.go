//go:build linux && (arm64 || amd64)

// The david command serves one user's calendars and address books over CalDAV and CardDAV, and a tree of
// files over WebDAV, from files under a data directory. "david hash" prints the hash of a password that it reads from a terminal
// whose echo it turns off.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// A server's requestMutex admits one request at a time under /calendars/ and /addressbooks/, so each of those requests reads and writes the files alone.
type server struct {
	dataDirectory string
	user          string
	passwordCheck *passwordCheck
	requestMutex  sync.Mutex
}

func hashCommand() {
	// A signal waits in its channel until the terminal has its settings again.
	signals, stops := make(chan os.Signal, 1), make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	signal.Notify(stops, syscall.SIGTSTP)
	var lines chan string
	var password string
	var received os.Signal
	var errno syscall.Errno
	for stopped := true; stopped; {
		// The settings are read after each stop, because a shell can change them while the command is stopped.
		var settings syscall.Termios
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&settings))); errno != 0 {
			log.Fatal("Standard input must be a terminal, because \"david hash\" reads the password there with the echo off.")
		}
		withoutEcho := settings
		withoutEcho.Lflag &^= syscall.ECHO
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&withoutEcho))); errno != 0 {
			log.Fatal(errno)
		}
		fmt.Fprint(os.Stderr, "Password: ")
		if lines == nil {
			lines = make(chan string, 1)
			go func() {
				line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				lines <- line
			}()
		}
		stopped = false
		select {
		case password = <-lines:
		case received = <-signals:
		case <-stops:
			stopped = true
		}
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&settings)))
		if stopped {
			// os/signal keeps its handler for SIGTSTP once Notify names it, so the kernel gets the default action
			// for this stop alone. It delivers a signal that a thread sends to itself before the call returns.
			// The four words are the kernel's sigaction on every target that this file's build constraint admits.
			// check/ compiles this file for each architecture of its list, so an entry outside the constraint stops the check.
			var defaultAction, notifyingAction [4]uintptr
			runtime.LockOSThread()
			syscall.Syscall6(syscall.SYS_RT_SIGACTION, uintptr(syscall.SIGTSTP), uintptr(unsafe.Pointer(&defaultAction)), uintptr(unsafe.Pointer(&notifyingAction)), 8, 0, 0)
			syscall.Tgkill(syscall.Getpid(), syscall.Gettid(), syscall.SIGTSTP)
			syscall.Syscall6(syscall.SYS_RT_SIGACTION, uintptr(syscall.SIGTSTP), uintptr(unsafe.Pointer(&notifyingAction)), 0, 8, 0, 0)
			runtime.UnlockOSThread()
		}
	}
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
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "hash" {
		hashCommand()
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
	check, err := readPasswordHash(strings.TrimSpace(string(passwordHash)))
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
