package main

import (
	"crypto/subtle"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"sort"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var handlers = map[string]func(*server, http.ResponseWriter, *http.Request, resource){
	"PROPFIND":        (*server).propfind,
	"PROPPATCH":       (*server).proppatch,
	"REPORT":          (*server).report,
	"MKCOL":           (*server).makeCollection,
	"MKCALENDAR":      (*server).makeCollection,
	http.MethodGet:    (*server).get,
	http.MethodHead:   (*server).get,
	http.MethodPut:    (*server).put,
	http.MethodDelete: (*server).delete,
	"COPY":            (*server).copyOrMove,
	"MOVE":            (*server).copyOrMove,
}

// fail answers 404 for a missing collection or object and 500 for any other error.
func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		http.Error(w, "The path names a resource that is absent.", http.StatusNotFound)
		return
	}
	log.Print(err)
	http.Error(w, "The server failed to handle the request.", http.StatusInternalServerError)
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, password, hasCredentials := r.BasicAuth()
	if !hasCredentials || subtle.ConstantTimeCompare([]byte(user), []byte(s.user)) != 1 ||
		bcrypt.CompareHashAndPassword(s.passwordHash, []byte(password)) != nil {
		w.Header().Set("WWW-Authenticate", `Basic realm="david", charset="UTF-8"`)
		http.Error(w, "The request needs the user's name and password.", http.StatusUnauthorized)
		return
	}
	if r.URL.Path == "/.well-known/caldav" || r.URL.Path == "/.well-known/carddav" {
		http.Redirect(w, r, principalPath, http.StatusMovedPermanently)
		return
	}
	target, isResource := resolve(r.URL.Path)
	if !isResource {
		fail(w, fs.ErrNotExist)
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if handle, isHandled := handlers[r.Method]; isHandled {
		handle(s, w, r, target)
	} else if r.Method == http.MethodOptions {
		allowed := []string{http.MethodOptions}
		for method := range handlers {
			allowed = append(allowed, method)
		}
		sort.Strings(allowed)
		w.Header().Set("DAV", "1, 3, calendar-access, addressbook, extended-mkcol")
		w.Header().Set("Allow", strings.Join(allowed, ", "))
	} else {
		http.Error(w, "The answer to OPTIONS lists the methods that the server supports.", http.StatusMethodNotAllowed)
	}
}
