package main

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// setProperties stores the properties under a prop element that a client can write, and it returns
// the names it stored and the names it refused.
func setProperties(state *collectionState, propertyElement *element, isRemoval bool) (taken, refused *element) {
	taken, refused = dav("prop"), dav("prop")
	if propertyElement == nil {
		return taken, refused
	}
	for _, written := range propertyElement.Children {
		if known := knownProperty(written.Name); known != nil && known.set != nil {
			var value *string
			if !isRemoval {
				text := strings.TrimSpace(written.Text)
				value = &text
			}
			known.set(state, value)
			taken.Children = append(taken.Children, named(written.Name))
		} else {
			refused.Children = append(refused.Children, named(written.Name))
		}
	}
	return taken, refused
}

func (davServer *server) proppatch(responseWriter http.ResponseWriter, request *http.Request, target resource) {
	body, err := parseXML(request.Body)
	if err != nil || body == nil || target.level != collectionLevel {
		http.Error(responseWriter, "PROPPATCH takes a property update for a collection.", http.StatusForbidden)
		return
	}
	state, err := davServer.loadState(target)
	if err != nil {
		fail(responseWriter, err)
		return
	}
	answer := dav("response", href(target.path))
	for _, update := range body.Children {
		taken, refused := setProperties(&state, update.child("prop"), update.Name.Local == "remove")
		if len(taken.Children) > 0 {
			answer.Children = append(answer.Children, dav("propstat", taken, status(http.StatusOK)))
		}
		if len(refused.Children) > 0 {
			answer.Children = append(answer.Children, dav("propstat", refused, status(http.StatusForbidden)))
		}
	}
	if err := davServer.saveState(target, state); err != nil {
		fail(responseWriter, err)
		return
	}
	writeXML(responseWriter, http.StatusMultiStatus, dav("multistatus", answer))
}

func (davServer *server) makeCollection(responseWriter http.ResponseWriter, request *http.Request, target resource) {
	body, err := parseXML(request.Body)
	if err != nil {
		http.Error(responseWriter, err.Error(), http.StatusBadRequest)
		return
	}
	if target.level != collectionLevel || (request.Method == "MKCALENDAR" && target.home != calendarsHome) {
		http.Error(responseWriter, "A collection goes directly under a home.", http.StatusForbidden)
		return
	}
	state := collectionState{Changes: map[string]int{}}
	propertyElement := body.child("set").child("prop")
	if set := propertyElement.child("supported-calendar-component-set"); set != nil && target.home == calendarsHome {
		components := []string{}
		for _, listed := range set.Children {
			if slices.Contains(calendarComponents, listed.Attributes["name"]) {
				components = append(components, listed.Attributes["name"])
			}
		}
		if len(components) < max(len(set.Children), 1) {
			http.Error(responseWriter, "A calendar takes one or more of VEVENT, VTODO, and VJOURNAL.", http.StatusForbidden)
			return
		}
		state.Components = &components
	}
	if err := os.MkdirAll(filepath.Dir(davServer.location(target)), 0o700); err != nil {
		fail(responseWriter, err)
		return
	}
	if err := os.Mkdir(davServer.location(target), 0o700); err != nil {
		http.Error(responseWriter, "The collection exists.", http.StatusMethodNotAllowed)
		return
	}
	setProperties(&state, propertyElement, false)
	if err := davServer.saveState(target, state); err != nil {
		fail(responseWriter, err)
		return
	}
	responseWriter.WriteHeader(http.StatusCreated)
}

func (davServer *server) delete(responseWriter http.ResponseWriter, request *http.Request, target resource) {
	switch {
	case target.level < collectionLevel:
		http.Error(responseWriter, "DELETE takes a collection or an object.", http.StatusForbidden)
		return
	case target.level == collectionLevel:
		if _, err := davServer.loadState(target); err != nil {
			fail(responseWriter, err)
			return
		}
		if err := os.RemoveAll(davServer.location(target)); err != nil {
			fail(responseWriter, err)
			return
		}
	default:
		stored, err := os.ReadFile(davServer.location(target))
		if err != nil {
			fail(responseWriter, err)
			return
		}
		storedTag := entityTag(stored)
		if !meetsConditions(responseWriter, request, &storedTag) {
			return
		}
		if err := os.Remove(davServer.location(target)); err != nil {
			fail(responseWriter, err)
			return
		}
		if err := davServer.recordChange(target); err != nil {
			fail(responseWriter, err)
			return
		}
	}
	responseWriter.WriteHeader(http.StatusNoContent)
}
