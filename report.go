package main

import (
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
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
func (davServer *server) objectResponse(object resource, propertyElement *element) (*element, error) {
	loaded, err := davServer.load(object)
	if errors.Is(err, fs.ErrNotExist) {
		return dav("response", href(object.path), status(http.StatusNotFound)), nil
	}
	return davServer.response(loaded, propertyElement), err
}

func (davServer *server) report(responseWriter http.ResponseWriter, request *http.Request, target resource) {
	body, err := parseXML(request.Body)
	if err != nil || body == nil {
		http.Error(responseWriter, "REPORT takes an XML body.", http.StatusBadRequest)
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
			response, err := davServer.objectResponse(object, body.child("prop"))
			if err != nil {
				fail(responseWriter, err)
				return
			}
			responses = append(responses, response)
		}
	case calendarQueryReport, addressBookQueryReport:
		if target.level != collectionLevel {
			http.Error(responseWriter, "A query takes a collection.", http.StatusForbidden)
			return
		}
		paths, err := davServer.memberPaths(target)
		if err != nil {
			fail(responseWriter, err)
			return
		}
		// A query without a filter, or with a filter that holds no test, takes every object.
		filter := body.child("filter")
		ranges := map[*element]timeRange{}
		if err := readTimeRanges(filter, ranges); err != nil {
			http.Error(responseWriter, "A time-range takes a start and an end of the form 20260310T170000Z.", http.StatusBadRequest)
			return
		}
		for _, path := range paths {
			object, _ := resolve(path)
			loaded, err := davServer.load(object)
			if err != nil {
				fail(responseWriter, err)
				return
			}
			matched := true
			if target.home == addressBooksHome && filter != nil {
				card, err := readComponent(loaded.content)
				if err != nil {
					log.Printf("%s: %v", path, err)
					continue
				}
				passed, total := 0, 0
				for _, propertyFilter := range filter.Children {
					if propertyFilter.Name.Local != "prop-filter" {
						continue
					}
					var candidates []candidate
					for _, line := range card.all(strings.ToUpper(propertyFilter.Attributes["name"])) {
						candidates = append(candidates, candidate{value: unescapeText(line.value), parameters: line.parameters})
					}
					total++
					if propertyMatches(propertyFilter, candidates, propertyFilter.Attributes["test"] == "allof", ranges) {
						passed++
					}
				}
				matched = passes(filter.Attributes["test"] == "allof", passed, total)
			} else if root := filter.child("comp-filter"); target.home == calendarsHome && root != nil {
				calendar, err := readComponent(loaded.content)
				if err != nil {
					log.Printf("%s: %v", path, err)
					continue
				}
				if matched, err = componentMatches(root, calendar, nil, ranges); err != nil {
					log.Printf("%s: %v", path, err)
					continue
				}
			}
			if matched {
				responses = append(responses, davServer.response(loaded, body.child("prop")))
			}
		}
	case syncCollectionReport:
		collection, err := davServer.load(target)
		if err != nil || target.level != collectionLevel {
			http.Error(responseWriter, "A sync takes a collection.", http.StatusForbidden)
			return
		}
		// A client's first sync sends an empty token or none, and takes every object the collection holds.
		changed, err := davServer.memberPaths(target)
		if err != nil {
			fail(responseWriter, err)
			return
		}
		var sent string
		if tokenElement := body.child(syncToken); tokenElement != nil {
			sent = strings.TrimSpace(tokenElement.Text)
		}
		if sent != "" {
			since, err := strconv.Atoi(strings.TrimPrefix(sent, syncTokenPrefix))
			if err != nil || !strings.HasPrefix(sent, syncTokenPrefix) || since > collection.state.ChangeCount {
				writeXML(responseWriter, http.StatusForbidden, dav("error", dav("valid-sync-token")))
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
		// RFC 6578 section 3.6: a truncated report takes the earliest changes, answers 507 for the
		// collection, and gives the token of the last change it takes.
		if resultLimit := body.child("limit").child("nresults"); resultLimit != nil {
			limit, err := strconv.Atoi(strings.TrimSpace(resultLimit.Text))
			if err != nil || limit < 1 {
				http.Error(responseWriter, "A limit is a positive number of results.", http.StatusBadRequest)
				return
			}
			if limit < len(changed) {
				changeOf := func(memberPath string) int {
					return collection.state.Changes[strings.TrimPrefix(memberPath, target.path)]
				}
				sort.SliceStable(changed, func(i, j int) bool { return changeOf(changed[i]) < changeOf(changed[j]) })
				changed = changed[:limit]
				collection.state.ChangeCount = changeOf(changed[limit-1])
				responses = append(responses, dav("response", href(target.path), status(http.StatusInsufficientStorage), dav("error", dav("number-of-matches-within-limits"))))
			}
		}
		for _, path := range changed {
			object, _ := resolve(path)
			response, err := davServer.objectResponse(object, body.child("prop"))
			if err != nil {
				fail(responseWriter, err)
				return
			}
			responses = append(responses, response)
		}
		token := knownProperty(davName(syncToken)).value(davServer, collection)
		token.Name = davName(syncToken)
		responses = append(responses, token)
	default:
		http.Error(responseWriter, "The server answers the query, multiget, and sync-collection reports.", http.StatusForbidden)
		return
	}
	writeXML(responseWriter, http.StatusMultiStatus, dav("multistatus", responses...))
}
