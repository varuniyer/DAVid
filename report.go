package main

import (
	"bytes"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"
)

// The supported-report-set property lists the reports of these names.
const (
	calendarMultigetReport    = "calendar-multiget"
	addressBookMultigetReport = "addressbook-multiget"
	calendarQueryReport       = "calendar-query"
	addressBookQueryReport    = "addressbook-query"
	syncCollectionReport      = "sync-collection"
)

// syncToken names the property and the element of a sync-collection that hold a sync token, which
// is syncTokenPrefix before the collection's ChangeCount.
const (
	syncToken       = "sync-token"
	syncTokenPrefix = "urn:david:sync:"
)

// objectResponse answers for one object, with 404 for an object that its collection lacks.
func (s *server) objectResponse(object resource, prop *element) (*element, error) {
	loaded, err := s.load(object)
	if errors.Is(err, fs.ErrNotExist) {
		return dav("response", href(object.path), status(http.StatusNotFound)), nil
	}
	return s.response(loaded, prop), err
}

func (s *server) report(w http.ResponseWriter, r *http.Request, target resource) {
	body, err := parseXML(r.Body)
	if err != nil || body == nil {
		http.Error(w, "REPORT takes an XML body.", http.StatusBadRequest)
		return
	}
	var responses []*element
	switch body.Name.Local {
	case calendarMultigetReport, addressBookMultigetReport:
		// A multiget answers each href that names an object, and 404 for any other href.
		for _, child := range body.Children {
			if child.Name != davName("href") {
				continue
			}
			absent := dav("response", dav("href").withText(child.Text), status(http.StatusNotFound))
			parsed, err := url.Parse(strings.TrimSpace(child.Text))
			if err != nil {
				responses = append(responses, absent)
				continue
			}
			object, isResource := resolve(parsed.Path)
			if !isResource || object.level != objectLevel {
				responses = append(responses, absent)
				continue
			}
			response, err := s.objectResponse(object, body.child("prop"))
			if err != nil {
				fail(w, err)
				return
			}
			responses = append(responses, response)
		}
	case calendarQueryReport, addressBookQueryReport:
		if target.level != collectionLevel {
			http.Error(w, "A query takes a collection.", http.StatusForbidden)
			return
		}
		paths, err := s.memberPaths(target)
		if err != nil {
			fail(w, err)
			return
		}
		// A query without a filter, or with a filter that holds no test, takes every object.
		filter := body.child("filter")
		ranges := map[*element]timeRange{}
		if err := readTimeRanges(filter, ranges); err != nil {
			http.Error(w, "A time-range takes a start and an end of the form 20260310T170000Z.", http.StatusBadRequest)
			return
		}
		for _, path := range paths {
			object, _ := resolve(path)
			loaded, err := s.load(object)
			if err != nil {
				fail(w, err)
				return
			}
			matched := true
			if target.home == addressBooksHome && filter != nil {
				card, err := vcard.NewDecoder(bytes.NewReader(loaded.content)).Decode()
				if err != nil {
					log.Printf("%s: %v", path, err)
					continue
				}
				passed, total := 0, 0
				for _, propFilter := range filter.Children {
					if propFilter.Name.Local != "prop-filter" {
						continue
					}
					var candidates []candidate
					for _, field := range card[strings.ToUpper(propFilter.Attributes["name"])] {
						candidates = append(candidates, candidate{value: field.Value, parameters: field.Params})
					}
					total++
					if propertyMatches(propFilter, candidates, propFilter.Attributes["test"] == "allof", ranges) {
						passed++
					}
				}
				matched = passes(filter.Attributes["test"] == "allof", passed, total)
			} else if root := filter.child("comp-filter"); target.home == calendarsHome && root != nil {
				calendar, err := ical.NewDecoder(bytes.NewReader(loaded.content)).Decode()
				if err != nil {
					log.Printf("%s: %v", path, err)
					continue
				}
				if matched, err = componentMatches(root, calendar.Component, ranges); err != nil {
					log.Printf("%s: %v", path, err)
					continue
				}
			}
			if matched {
				responses = append(responses, s.response(loaded, body.child("prop")))
			}
		}
	case syncCollectionReport:
		collection, err := s.load(target)
		if err != nil || target.level != collectionLevel {
			http.Error(w, "A sync takes a collection.", http.StatusForbidden)
			return
		}
		// A client's first sync sends an empty token or none, and takes every object the collection holds.
		changed, err := s.memberPaths(target)
		if err != nil {
			fail(w, err)
			return
		}
		var sent string
		if tokenElement := body.child(syncToken); tokenElement != nil {
			sent = strings.TrimSpace(tokenElement.Text)
		}
		if sent != "" {
			since, err := strconv.Atoi(strings.TrimPrefix(sent, syncTokenPrefix))
			if err != nil || !strings.HasPrefix(sent, syncTokenPrefix) || since > collection.state.ChangeCount {
				writeXML(w, http.StatusForbidden, dav("error", dav("valid-sync-token")))
				return
			}
			changed = nil
			for name, count := range collection.state.Changes {
				if count > since {
					changed = append(changed, target.memberPath(name))
				}
			}
			sort.Strings(changed)
		}
		for _, path := range changed {
			object, _ := resolve(path)
			response, err := s.objectResponse(object, body.child("prop"))
			if err != nil {
				fail(w, err)
				return
			}
			responses = append(responses, response)
		}
		token := knownProperty(davName(syncToken)).value(s, collection)
		token.Name = davName(syncToken)
		responses = append(responses, token)
	default:
		http.Error(w, "The server answers the query, multiget, and sync-collection reports.", http.StatusForbidden)
		return
	}
	writeXML(w, http.StatusMultiStatus, dav("multistatus", responses...))
}
