package main

import (
	"crypto/subtle"
	"net/http"
	"sort"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var handlers = map[string]func(*server, http.ResponseWriter, *http.Request, resource){
	"PROPFIND": (*server).propfind,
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
		http.Error(w, "The path names a resource that is absent.", http.StatusNotFound)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if handle, isHandled := handlers[r.Method]; isHandled {
		handle(s, w, r, target)
	} else if r.Method == http.MethodOptions {
		allowed := []string{http.MethodOptions}
		for method := range handlers {
			allowed = append(allowed, method)
		}
		sort.Strings(allowed)
		w.Header().Set("Allow", strings.Join(allowed, ", "))
	} else {
		http.Error(w, "The answer to OPTIONS lists the methods that the server supports.", http.StatusMethodNotAllowed)
	}
}
