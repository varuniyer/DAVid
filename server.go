package main

import (
	"crypto/subtle"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"sort"
	"strings"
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
func fail(responseWriter http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		http.Error(responseWriter, "The path names a resource that is absent.", http.StatusNotFound)
		return
	}
	log.Print(err)
	http.Error(responseWriter, "The server failed to handle the request.", http.StatusInternalServerError)
}

func (davServer *server) ServeHTTP(responseWriter http.ResponseWriter, request *http.Request) {
	user, password, hasCredentials := request.BasicAuth()
	if !hasCredentials || subtle.ConstantTimeCompare([]byte(user), []byte(davServer.user)) != 1 ||
		!davServer.passwordCheck.AcceptsCached(password) {
		responseWriter.Header().Set("WWW-Authenticate", `Basic realm="david", charset="UTF-8"`)
		http.Error(responseWriter, "The request needs the user's name and password.", http.StatusUnauthorized)
		return
	}
	if request.URL.Path == "/.well-known/caldav" || request.URL.Path == "/.well-known/carddav" {
		http.Redirect(responseWriter, request, principalPath, http.StatusMovedPermanently)
		return
	}
	if isFilesPath(request.URL.Path) {
		davServer.serveFiles(responseWriter, request)
		return
	}
	target, isResource := resolve(request.URL.Path)
	if !isResource {
		fail(responseWriter, fs.ErrNotExist)
		return
	}
	davServer.requestMutex.Lock()
	defer davServer.requestMutex.Unlock()
	request.Body = http.MaxBytesReader(responseWriter, request.Body, 10<<20)
	if handle, isHandled := handlers[request.Method]; isHandled {
		handle(davServer, responseWriter, request, target)
	} else if request.Method == http.MethodOptions {
		allowed := []string{http.MethodOptions}
		for method := range handlers {
			allowed = append(allowed, method)
		}
		sort.Strings(allowed)
		responseWriter.Header().Set("DAV", "1, 3, calendar-access, addressbook, extended-mkcol")
		responseWriter.Header().Set("Allow", strings.Join(allowed, ", "))
	} else {
		http.Error(responseWriter, "The answer to OPTIONS lists the methods that the server supports.", http.StatusMethodNotAllowed)
	}
}
