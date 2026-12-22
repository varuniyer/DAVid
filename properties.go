package main

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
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

// limitedToLevel limits a property to the resources of one level.
func limitedToLevel(requiredLevel level, value func(*server, loadedResource) *element) func(*server, loadedResource) *element {
	return func(davServer *server, loaded loadedResource) *element {
		if loaded.level != requiredLevel {
			return nil
		}
		return value(davServer, loaded)
	}
}

// limitedToHome limits a property to the collections of one home.
func limitedToHome(home string, value func(*server, loadedResource) *element) func(*server, loadedResource) *element {
	return limitedToLevel(collectionLevel, func(davServer *server, loaded loadedResource) *element {
		if loaded.home != home {
			return nil
		}
		return value(davServer, loaded)
	})
}

// optional holds the text of a property that a client has set.
func optional(text *string) *element {
	if text == nil {
		return nil
	}
	return &element{Text: *text}
}

// objectData holds the content of an object of one home.
func objectData(home string) func(*server, loadedResource) *element {
	return limitedToLevel(objectLevel, func(_ *server, loaded loadedResource) *element {
		if loaded.home != home {
			return nil
		}
		return &element{Text: string(loaded.content)}
	})
}

func description(_ *server, loaded loadedResource) *element {
	return optional(loaded.state.Description)
}

func setDescription(state *collectionState, text *string) { state.Description = text }

// A property's value returns the content of its element, or nil for a resource without the
// property. A property that a client can write has a set, which takes nil for a removal, and a GET
// sends an object's property that has a header. A client gets a property that isOnRequest by naming it.
type property struct {
	name        xml.Name
	value       func(*server, loadedResource) *element
	set         func(*collectionState, *string)
	header      string
	isOnRequest bool
}

var properties = []property{
	{name: davName("resourcetype"), value: func(_ *server, loaded loadedResource) *element {
		switch {
		case loaded.level == objectLevel:
			return &element{}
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
	{name: davName("displayname"), value: func(davServer *server, loaded loadedResource) *element {
		switch {
		case loaded.level == principalLevel:
			return &element{Text: davServer.user}
		case loaded.level == collectionLevel && loaded.state.DisplayName == nil:
			return &element{Text: loaded.collection}
		}
		return optional(loaded.state.DisplayName)
	}, set: func(state *collectionState, text *string) { state.DisplayName = text }},
	{name: davName("principal-URL"), value: limitedToLevel(principalLevel, principalLink)},
	{name: caldavName("calendar-home-set"), value: limitedToLevel(principalLevel, func(*server, loadedResource) *element {
		return &element{Children: []*element{href(directoryPath(calendarsHome))}}
	})},
	{name: carddavName("addressbook-home-set"), value: limitedToLevel(principalLevel, func(*server, loadedResource) *element {
		return &element{Children: []*element{href(directoryPath(addressBooksHome))}}
	})},
	{name: caldavName("calendar-description"), value: limitedToHome(calendarsHome, description), set: setDescription},
	{name: carddavName("addressbook-description"), value: limitedToHome(addressBooksHome, description), set: setDescription},
	{name: xml.Name{Space: appleNamespace, Local: "calendar-color"}, value: limitedToHome(calendarsHome, func(_ *server, loaded loadedResource) *element {
		return optional(loaded.state.Color)
	}), set: func(state *collectionState, text *string) { state.Color = text }},
	{name: caldavName("supported-calendar-component-set"), value: limitedToHome(calendarsHome, func(_ *server, loaded loadedResource) *element {
		components := &element{}
		for _, component := range loaded.state.components() {
			components.Children = append(components.Children, named(caldavName("comp")).withAttribute("name", component))
		}
		return components
	})},
	{name: carddavName("supported-address-data"), value: limitedToHome(addressBooksHome, func(*server, loadedResource) *element {
		versions := &element{}
		for _, version := range []string{"3.0", "4.0"} {
			versions.Children = append(versions.Children, named(carddavName("address-data-type")).withAttribute("content-type", "text/vcard").withAttribute("version", version))
		}
		return versions
	})},
	{name: davName("supported-report-set"), value: limitedToLevel(collectionLevel, func(_ *server, loaded loadedResource) *element {
		reports := []xml.Name{carddavName(addressBookQueryReport), carddavName(addressBookMultigetReport)}
		if loaded.home == calendarsHome {
			reports = []xml.Name{caldavName(calendarQueryReport), caldavName(calendarMultigetReport)}
		}
		reports = append(reports, davName(syncCollectionReport))
		supported := &element{}
		for _, report := range reports {
			supported.Children = append(supported.Children, dav("supported-report", dav("report", named(report))))
		}
		return supported
	})},
	{name: davName(syncToken), value: limitedToLevel(collectionLevel, func(_ *server, loaded loadedResource) *element {
		return &element{Text: syncTokenPrefix + strconv.Itoa(loaded.state.ChangeCount)}
	})},
	{name: xml.Name{Space: serverNamespace, Local: "getctag"}, value: limitedToLevel(collectionLevel, func(_ *server, loaded loadedResource) *element {
		return &element{Text: strconv.Itoa(loaded.state.ChangeCount)}
	})},
	{name: davName("getetag"), header: "ETag", value: limitedToLevel(objectLevel, func(_ *server, loaded loadedResource) *element {
		return &element{Text: entityTag(loaded.content)}
	})},
	{name: davName("getcontenttype"), header: "Content-Type", value: limitedToLevel(objectLevel, func(_ *server, loaded loadedResource) *element {
		if loaded.home == calendarsHome {
			return &element{Text: "text/calendar; charset=utf-8"}
		}
		return &element{Text: "text/vcard; charset=utf-8"}
	})},
	{name: davName("getcontentlength"), value: limitedToLevel(objectLevel, func(_ *server, loaded loadedResource) *element {
		return &element{Text: strconv.Itoa(len(loaded.content))}
	})},
	{name: davName("getlastmodified"), header: "Last-Modified", value: limitedToLevel(objectLevel, func(_ *server, loaded loadedResource) *element {
		return &element{Text: loaded.modified.UTC().Format(http.TimeFormat)}
	})},
	{name: caldavName("calendar-data"), value: objectData(calendarsHome), isOnRequest: true},
	{name: carddavName("address-data"), value: objectData(addressBooksHome), isOnRequest: true},
}

func knownProperty(name xml.Name) *property {
	for index := range properties {
		if properties[index].name == name {
			return &properties[index]
		}
	}
	return nil
}

// propertyResponse answers for the path with the properties found under 200 and, where any are missing, those under 404.
func propertyResponse(path string, found, missing *element) *element {
	answer := dav("response", href(path))
	if len(found.Children) > 0 || len(missing.Children) == 0 {
		answer.Children = append(answer.Children, dav("propstat", found, status(http.StatusOK)))
	}
	if len(missing.Children) > 0 {
		answer.Children = append(answer.Children, dav("propstat", missing, status(http.StatusNotFound)))
	}
	return answer
}

// response answers for one resource: the properties it has under 200 and, of those that the prop
// element names, the rest under 404. A request without a prop element takes every property that
// the resource has, apart from those on request.
func (davServer *server) response(loaded loadedResource, propertyElement *element) *element {
	var names []xml.Name
	if propertyElement == nil {
		for _, known := range properties {
			if !known.isOnRequest {
				names = append(names, known.name)
			}
		}
	} else {
		for _, requested := range propertyElement.Children {
			names = append(names, requested.Name)
		}
	}
	found, missing := dav("prop"), dav("prop")
	for _, name := range names {
		if known := knownProperty(name); known != nil {
			if content := known.value(davServer, loaded); content != nil {
				content.Name = name
				found.Children = append(found.Children, content)
				continue
			}
		}
		if propertyElement != nil {
			missing.Children = append(missing.Children, named(name))
		}
	}
	return propertyResponse(loaded.path, found, missing)
}

func (davServer *server) propfind(responseWriter http.ResponseWriter, request *http.Request, target resource) {
	body, err := parseXML(request.Body)
	if err != nil {
		http.Error(responseWriter, err.Error(), http.StatusBadRequest)
		return
	}
	// With a Depth other than 0, the root lists the principal and the homes, a home lists its
	// collections, and a collection lists its objects.
	paths := []string{target.path}
	if request.Header.Get("Depth") != "0" && target.level == rootLevel {
		paths = append(paths, principalPath, directoryPath(calendarsHome), directoryPath(addressBooksHome))
	} else if request.Header.Get("Depth") != "0" && (target.level == homeLevel || target.level == collectionLevel) {
		members, err := davServer.memberPaths(target)
		if err != nil {
			fail(responseWriter, err)
			return
		}
		paths = append(paths, members...)
	}
	var responses []*element
	for index, path := range paths {
		member, _ := resolve(path)
		loaded, err := davServer.load(member)
		// A directory is a collection once it holds a state file.
		if errors.Is(err, fs.ErrNotExist) && index > 0 {
			continue
		}
		if err != nil {
			fail(responseWriter, err)
			return
		}
		responses = append(responses, davServer.response(loaded, body.child("prop")))
	}
	writeXML(responseWriter, http.StatusMultiStatus, dav("multistatus", responses...))
}
