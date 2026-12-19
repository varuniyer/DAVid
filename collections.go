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
func setProperties(state *collectionState, prop *element, isRemoval bool) (taken, refused *element) {
	taken, refused = dav("prop"), dav("prop")
	if prop == nil {
		return taken, refused
	}
	for _, written := range prop.Children {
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

func (s *server) proppatch(w http.ResponseWriter, r *http.Request, target resource) {
	body, err := parseXML(r.Body)
	if err != nil || body == nil || target.level != collectionLevel {
		http.Error(w, "PROPPATCH takes a property update for a collection.", http.StatusForbidden)
		return
	}
	state, err := s.loadState(target)
	if err != nil {
		fail(w, err)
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
	if err := s.saveState(target, state); err != nil {
		fail(w, err)
		return
	}
	writeXML(w, http.StatusMultiStatus, dav("multistatus", answer))
}

func (s *server) makeCollection(w http.ResponseWriter, r *http.Request, target resource) {
	body, err := parseXML(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if target.level != collectionLevel || (r.Method == "MKCALENDAR" && target.home != calendarsHome) {
		http.Error(w, "A collection goes directly under a home.", http.StatusForbidden)
		return
	}
	state := collectionState{Changes: map[string]int{}}
	prop := body.child("set").child("prop")
	if set := prop.child("supported-calendar-component-set"); set != nil && target.home == calendarsHome {
		components := []string{}
		for _, listed := range set.Children {
			if slices.Contains(calendarComponents, listed.Attributes["name"]) {
				components = append(components, listed.Attributes["name"])
			}
		}
		if len(components) < max(len(set.Children), 1) {
			http.Error(w, "A calendar takes one or more of VEVENT, VTODO, and VJOURNAL.", http.StatusForbidden)
			return
		}
		state.Components = &components
	}
	if err := os.MkdirAll(filepath.Dir(s.location(target)), 0o700); err != nil {
		fail(w, err)
		return
	}
	if err := os.Mkdir(s.location(target), 0o700); err != nil {
		http.Error(w, "The collection exists.", http.StatusMethodNotAllowed)
		return
	}
	setProperties(&state, prop, false)
	if err := s.saveState(target, state); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (s *server) delete(w http.ResponseWriter, r *http.Request, target resource) {
	switch {
	case target.level < collectionLevel:
		http.Error(w, "DELETE takes a collection or an object.", http.StatusForbidden)
		return
	case target.level == collectionLevel:
		if _, err := s.loadState(target); err != nil {
			fail(w, err)
			return
		}
		if err := os.RemoveAll(s.location(target)); err != nil {
			fail(w, err)
			return
		}
	default:
		stored, err := os.ReadFile(s.location(target))
		if err != nil {
			fail(w, err)
			return
		}
		storedTag := entityTag(stored)
		if !meetsConditions(w, r, &storedTag) {
			return
		}
		if err := os.Remove(s.location(target)); err != nil {
			fail(w, err)
			return
		}
		if err := s.recordChange(target); err != nil {
			fail(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
