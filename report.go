package main

import (
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
)

// The supported-report-set property lists the reports of these names.
const (
	calendarMultigetReport    = "calendar-multiget"
	addressBookMultigetReport = "addressbook-multiget"
)

func (s *server) report(w http.ResponseWriter, r *http.Request, _ resource) {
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
			loaded, err := s.load(object)
			if errors.Is(err, fs.ErrNotExist) {
				responses = append(responses, absent)
				continue
			}
			if err != nil {
				fail(w, err)
				return
			}
			responses = append(responses, s.response(loaded, body.child("prop")))
		}
	default:
		http.Error(w, "The server answers the multiget reports.", http.StatusForbidden)
		return
	}
	writeXML(w, http.StatusMultiStatus, dav("multistatus", responses...))
}
