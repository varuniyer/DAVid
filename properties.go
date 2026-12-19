package main

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strconv"
)

func caldavName(local string) xml.Name { return xml.Name{Space: caldavNamespace, Local: local} }

func carddavName(local string) xml.Name { return xml.Name{Space: carddavNamespace, Local: local} }

func href(path string) *element {
	return dav("href").withText((&url.URL{Path: path}).EscapedPath())
}

func status(code int) *element {
	return dav("status").withText("HTTP/1.1 " + strconv.Itoa(code) + " " + http.StatusText(code))
}

func principalLink(*server, loadedResource) *element {
	return &element{Children: []*element{href(principalPath)}}
}

// at limits a property to the resources of one level.
func at(only level, value func(*server, loadedResource) *element) func(*server, loadedResource) *element {
	return func(s *server, loaded loadedResource) *element {
		if loaded.level != only {
			return nil
		}
		return value(s, loaded)
	}
}

// under limits a property to the collections of one home.
func under(home string, value func(*server, loadedResource) *element) func(*server, loadedResource) *element {
	return at(collectionLevel, func(s *server, loaded loadedResource) *element {
		if loaded.home != home {
			return nil
		}
		return value(s, loaded)
	})
}

// optional holds the text of a property that a client has set.
func optional(text *string) *element {
	if text == nil {
		return nil
	}
	return &element{Text: *text}
}

func description(_ *server, loaded loadedResource) *element {
	return optional(loaded.state.Description)
}

func setDescription(state *collectionState, text *string) { state.Description = text }

// A property's value returns the content of its element, or nil for a resource without the
// property. A property that a client can write has a set, which takes nil for a removal.
type property struct {
	name  xml.Name
	value func(*server, loadedResource) *element
	set   func(*collectionState, *string)
}

var properties = []property{
	{name: davName("resourcetype"), value: func(_ *server, loaded loadedResource) *element {
		switch {
		case loaded.level == principalLevel:
			return &element{Children: []*element{dav("collection"), dav("principal")}}
		case loaded.level == collectionLevel && loaded.home == calendarsHome:
			return &element{Children: []*element{dav("collection"), named(caldavName("calendar"))}}
		case loaded.level == collectionLevel:
			return &element{Children: []*element{dav("collection"), named(carddavName("addressbook"))}}
		}
		return &element{Children: []*element{dav("collection")}}
	}},
	{name: davName("current-user-principal"), value: principalLink},
	{name: davName("owner"), value: principalLink},
	{name: davName("current-user-privilege-set"), value: func(*server, loadedResource) *element {
		set := &element{}
		for _, privilege := range []string{"all", "read", "write", "write-properties", "write-content", "bind", "unbind"} {
			set.Children = append(set.Children, dav("privilege", dav(privilege)))
		}
		return set
	}},
	{name: davName("displayname"), value: func(s *server, loaded loadedResource) *element {
		switch {
		case loaded.level == principalLevel:
			return &element{Text: s.user}
		case loaded.level == collectionLevel && loaded.state.DisplayName == nil:
			return &element{Text: loaded.collection}
		}
		return optional(loaded.state.DisplayName)
	}, set: func(state *collectionState, text *string) { state.DisplayName = text }},
	{name: davName("principal-URL"), value: at(principalLevel, principalLink)},
	{name: caldavName("calendar-home-set"), value: at(principalLevel, func(*server, loadedResource) *element {
		return &element{Children: []*element{href(directoryPath(calendarsHome))}}
	})},
	{name: carddavName("addressbook-home-set"), value: at(principalLevel, func(*server, loadedResource) *element {
		return &element{Children: []*element{href(directoryPath(addressBooksHome))}}
	})},
	{name: caldavName("calendar-description"), value: under(calendarsHome, description), set: setDescription},
	{name: carddavName("addressbook-description"), value: under(addressBooksHome, description), set: setDescription},
	{name: xml.Name{Space: appleNamespace, Local: "calendar-color"}, value: under(calendarsHome, func(_ *server, loaded loadedResource) *element {
		return optional(loaded.state.Color)
	}), set: func(state *collectionState, text *string) { state.Color = text }},
	{name: caldavName("supported-calendar-component-set"), value: under(calendarsHome, func(*server, loadedResource) *element {
		components := &element{}
		for _, component := range []string{"VEVENT", "VTODO", "VJOURNAL"} {
			components.Children = append(components.Children, named(caldavName("comp")).withAttribute("name", component))
		}
		return components
	})},
	{name: carddavName("supported-address-data"), value: under(addressBooksHome, func(*server, loadedResource) *element {
		versions := &element{}
		for _, version := range []string{"3.0", "4.0"} {
			versions.Children = append(versions.Children, named(carddavName("address-data-type")).withAttribute("content-type", "text/vcard").withAttribute("version", version))
		}
		return versions
	})},
}

func knownProperty(name xml.Name) *property {
	for index := range properties {
		if properties[index].name == name {
			return &properties[index]
		}
	}
	return nil
}

func (s *server) propfind(w http.ResponseWriter, r *http.Request, target resource) {
	body, err := parseXML(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// With a Depth other than 0, the root lists the principal and the homes, and a home lists its collections.
	paths := []string{target.path}
	if r.Header.Get("Depth") != "0" && target.level == rootLevel {
		paths = append(paths, principalPath, directoryPath(calendarsHome), directoryPath(addressBooksHome))
	} else if r.Header.Get("Depth") != "0" && target.level == homeLevel {
		entries, err := os.ReadDir(s.location(target))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			fail(w, err)
			return
		}
		for _, entry := range entries {
			if !isHidden(entry.Name()) && entry.IsDir() {
				paths = append(paths, directoryPath(target.home, entry.Name()))
			}
		}
	}
	// A PROPFIND without a prop element takes every property that the resource has.
	var names []xml.Name
	prop := body.child("prop")
	if prop == nil {
		for _, known := range properties {
			names = append(names, known.name)
		}
	} else {
		for _, requested := range prop.Children {
			names = append(names, requested.Name)
		}
	}
	var responses []*element
	for index, path := range paths {
		member, _ := resolve(path)
		loaded := loadedResource{resource: member}
		if member.level == collectionLevel {
			state, err := s.loadState(member)
			// A directory is a collection once it holds a state file.
			if errors.Is(err, fs.ErrNotExist) && index > 0 {
				continue
			}
			if err != nil {
				fail(w, err)
				return
			}
			loaded.state = state
		}
		// A resource answers with the properties it has under 200 and, of the named ones, the rest under 404.
		found, missing := dav("prop"), dav("prop")
		for _, name := range names {
			if known := knownProperty(name); known != nil {
				if content := known.value(s, loaded); content != nil {
					content.Name = name
					found.Children = append(found.Children, content)
					continue
				}
			}
			if prop != nil {
				missing.Children = append(missing.Children, named(name))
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
