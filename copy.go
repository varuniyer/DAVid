package main

import (
	"net/http"
	"net/url"
	"os"
)

// The destination is the object path of the Destination header, in a collection of the source's home.
func (s *server) copyOrMove(w http.ResponseWriter, r *http.Request, target resource) {
	destination, isResource := resource{}, false
	if destinationURL, err := url.Parse(r.Header.Get("Destination")); err == nil {
		destination, isResource = resolve(destinationURL.Path)
	}
	if target.level != objectLevel || !isResource || destination.level != objectLevel || destination.home != target.home || destination.path == target.path {
		http.Error(w, r.Method+" takes an object and another object path of the same home.", http.StatusForbidden)
		return
	}
	state, err := s.loadState(destination.collectionOf())
	if err != nil {
		http.Error(w, "The destination's collection is missing.", http.StatusConflict)
		return
	}
	content, err := os.ReadFile(s.location(target))
	if err != nil {
		fail(w, err)
		return
	}
	if target.home == calendarsHome {
		root, err := readComponent(content)
		if err != nil {
			fail(w, err)
			return
		}
		if !state.takes(w, root) {
			return
		}
	}
	_, err = os.Stat(s.location(destination))
	isReplacement := err == nil
	storedTag := entityTag(content)
	if !meetsConditions(w, r, &storedTag) {
		return
	}
	if isReplacement && r.Header.Get("Overwrite") == "F" {
		http.Error(w, "The destination exists and the request's Overwrite is F.", http.StatusPreconditionFailed)
		return
	}
	if err := writeFile(s.location(destination), content); err != nil {
		fail(w, err)
		return
	}
	if err := s.recordChange(destination); err != nil {
		fail(w, err)
		return
	}
	if r.Method == "MOVE" {
		if err := os.Remove(s.location(target)); err != nil {
			fail(w, err)
			return
		}
		if err := s.recordChange(target); err != nil {
			fail(w, err)
			return
		}
	}
	if isReplacement {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
}
