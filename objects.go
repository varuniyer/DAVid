package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"
)

// recordChange is what a later sync learns of the object's write or deletion.
func (s *server) recordChange(target resource) error {
	collection := target.collectionOf()
	state, err := s.loadState(collection)
	if err != nil {
		return err
	}
	state.ChangeCount++
	state.Changes[target.object] = state.ChangeCount
	return s.saveState(collection, state)
}

func (s *server) get(w http.ResponseWriter, _ *http.Request, target resource) {
	if target.level != objectLevel {
		http.Error(w, "GET takes an object.", http.StatusMethodNotAllowed)
		return
	}
	loaded, err := s.load(target)
	if err != nil {
		fail(w, err)
		return
	}
	for _, known := range properties {
		if known.header != "" {
			w.Header().Set(known.header, known.value(s, loaded).Text)
		}
	}
	w.Write(loaded.content)
}

// meetsConditions checks If-Match and If-None-Match against the stored object's entity tag, which is
// nil when the collection lacks that name, and answers 412 for a condition that fails.
func meetsConditions(w http.ResponseWriter, r *http.Request, storedTag *string) bool {
	wanted := r.Header.Get("If-Match")
	if (r.Header.Get("If-None-Match") == "*" && storedTag != nil) ||
		(wanted != "" && (storedTag == nil || (wanted != "*" && wanted != *storedTag))) {
		http.Error(w, "The stored object differs from the one the request's condition names.", http.StatusPreconditionFailed)
		return false
	}
	return true
}

func (s *server) put(w http.ResponseWriter, r *http.Request, target resource) {
	if target.level != objectLevel {
		http.Error(w, "PUT takes an object.", http.StatusMethodNotAllowed)
		return
	}
	if _, err := s.loadState(target.collectionOf()); err != nil {
		http.Error(w, "The collection is missing.", http.StatusConflict)
		return
	}
	content, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	if target.home == calendarsHome {
		// RFC 4791 section 4.1 defines a calendar object: components of one type that share one UID,
		// beside any time zones, in a calendar without the METHOD of a scheduling message.
		var calendar *ical.Calendar
		if calendar, err = ical.NewDecoder(bytes.NewReader(content)).Decode(); err == nil {
			var name, uid string
			for _, component := range calendar.Children {
				if component.Name == ical.CompTimezone {
					continue
				}
				componentUID, _ := component.Props.Text(ical.PropUID)
				if name == "" {
					name, uid = component.Name, componentUID
				}
				if componentUID == "" || component.Name != name || componentUID != uid {
					err = errors.New("The components of a calendar object share one type and one UID.")
				}
			}
			if name == "" || calendar.Props.Get(ical.PropMethod) != nil {
				err = errors.New("A calendar object holds a component and leaves METHOD to scheduling messages.")
			}
		}
	} else {
		_, err = vcard.NewDecoder(bytes.NewReader(content)).Decode()
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	stored, err := os.ReadFile(s.location(target))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fail(w, err)
		return
	}
	var storedTag *string
	if err == nil {
		tag := entityTag(stored)
		storedTag = &tag
	}
	if !meetsConditions(w, r, storedTag) {
		return
	}
	if err := writeFile(s.location(target), content); err != nil {
		fail(w, err)
		return
	}
	if err := s.recordChange(target); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("ETag", entityTag(content))
	if storedTag == nil {
		w.WriteHeader(http.StatusCreated)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
}
