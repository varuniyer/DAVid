package main

import (
	"encoding/xml"
	"net/http"
	"net/url"
	"slices"
	"strconv"
)

func href(path string) *element {
	return dav("href").withText((&url.URL{Path: path}).EscapedPath())
}

func status(code int) *element {
	return dav("status").withText("HTTP/1.1 " + strconv.Itoa(code) + " " + http.StatusText(code))
}

func principalLink(*server, resource) *element {
	return &element{Children: []*element{href(principalPath)}}
}

// at limits a property to the resources of one level.
func at(only level, value func(*server, resource) *element) func(*server, resource) *element {
	return func(s *server, target resource) *element {
		if target.level != only {
			return nil
		}
		return value(s, target)
	}
}

// Each property's value returns the content of its element, or nil for a resource without the property.
var properties = []struct {
	name  xml.Name
	value func(*server, resource) *element
}{
	{davName("resourcetype"), func(_ *server, target resource) *element {
		if target.level == principalLevel {
			return &element{Children: []*element{dav("collection"), dav("principal")}}
		}
		return &element{Children: []*element{dav("collection")}}
	}},
	{davName("current-user-principal"), principalLink},
	{davName("owner"), principalLink},
	{davName("current-user-privilege-set"), func(*server, resource) *element {
		set := &element{}
		for _, privilege := range []string{"all", "read", "write", "write-properties", "write-content", "bind", "unbind"} {
			set.Children = append(set.Children, dav("privilege", dav(privilege)))
		}
		return set
	}},
	{davName("displayname"), at(principalLevel, func(s *server, _ resource) *element { return &element{Text: s.user} })},
	{davName("principal-URL"), at(principalLevel, principalLink)},
	{xml.Name{Space: caldavNamespace, Local: "calendar-home-set"}, at(principalLevel, func(*server, resource) *element {
		return &element{Children: []*element{href(homePath(calendarsHome))}}
	})},
	{xml.Name{Space: carddavNamespace, Local: "addressbook-home-set"}, at(principalLevel, func(*server, resource) *element {
		return &element{Children: []*element{href(homePath(addressBooksHome))}}
	})},
}

func (s *server) propfind(w http.ResponseWriter, r *http.Request, target resource) {
	body, err := parseXML(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resources := []resource{target}
	if r.Header.Get("Depth") != "0" && target.level == rootLevel {
		for _, path := range []string{principalPath, homePath(calendarsHome), homePath(addressBooksHome)} {
			member, _ := resolve(path)
			resources = append(resources, member)
		}
	}
	var names []xml.Name
	isNamed := false
	if body != nil {
		for _, child := range body.Children {
			if child.Name.Local == "prop" {
				isNamed = true
				for _, requested := range child.Children {
					names = append(names, requested.Name)
				}
			}
		}
	}
	var responses []*element
	for _, member := range resources {
		// A resource answers with the named properties it has under 200 and the rest under 404, and
		// a PROPFIND without a prop element takes every property that the resource has.
		found, missing := dav("prop"), dav("prop")
		for _, known := range properties {
			if isNamed && !slices.Contains(names, known.name) {
				continue
			}
			if content := known.value(s, member); content != nil {
				content.Name = known.name
				found.Children = append(found.Children, content)
			}
		}
		for _, name := range names {
			if !slices.ContainsFunc(found.Children, func(property *element) bool { return property.Name == name }) {
				missing.Children = append(missing.Children, &element{Name: name})
			}
		}
		answer := dav("response", href(member.path))
		if len(found.Children) > 0 || len(missing.Children) == 0 {
			answer.Children = append(answer.Children, dav("propstat", found, status(http.StatusOK)))
		}
		if len(missing.Children) > 0 {
			answer.Children = append(answer.Children, dav("propstat", missing, status(http.StatusNotFound)))
		}
		responses = append(responses, answer)
	}
	writeXML(w, http.StatusMultiStatus, dav("multistatus", responses...))
}
