package main

import (
	"net/http"
	"net/url"
	"os"
)

// The destination is the object path of the Destination header, in a collection of the source's home.
func (davServer *server) copyOrMove(responseWriter http.ResponseWriter, request *http.Request, target resource) {
	destination, isResource := resource{}, false
	if destinationURL, err := url.Parse(request.Header.Get("Destination")); err == nil {
		destination, isResource = resolve(destinationURL.Path)
	}
	if target.level != objectLevel || !isResource || destination.level != objectLevel || destination.home != target.home || destination.path == target.path {
		http.Error(responseWriter, request.Method+" takes an object and another object path of the same home.", http.StatusForbidden)
		return
	}
	state, err := davServer.loadState(destination.collectionOf())
	if err != nil {
		http.Error(responseWriter, "The destination's collection is missing.", http.StatusConflict)
		return
	}
	content, err := os.ReadFile(davServer.location(target))
	if err != nil {
		fail(responseWriter, err)
		return
	}
	if target.home == calendarsHome {
		root, err := readComponent(content)
		if err != nil {
			fail(responseWriter, err)
			return
		}
		if !state.takes(responseWriter, root) {
			return
		}
	}
	_, err = os.Stat(davServer.location(destination))
	isReplacement := err == nil
	storedTag := entityTag(content)
	if !meetsConditions(responseWriter, request, &storedTag) {
		return
	}
	if isReplacement && request.Header.Get("Overwrite") == "F" {
		http.Error(responseWriter, "The destination exists and the request's Overwrite is F.", http.StatusPreconditionFailed)
		return
	}
	if err := writeFile(davServer.location(destination), content); err != nil {
		fail(responseWriter, err)
		return
	}
	if err := davServer.recordChange(destination); err != nil {
		fail(responseWriter, err)
		return
	}
	if request.Method == "MOVE" {
		if err := os.Remove(davServer.location(target)); err != nil {
			fail(responseWriter, err)
			return
		}
		if err := davServer.recordChange(target); err != nil {
			fail(responseWriter, err)
			return
		}
	}
	if isReplacement {
		responseWriter.WriteHeader(http.StatusNoContent)
	} else {
		responseWriter.WriteHeader(http.StatusCreated)
	}
}
