package main

import "strings"

// The two homes are the URL's first segment.
const (
	calendarsHome    = "calendars"
	addressBooksHome = "addressbooks"
)

type level int

const (
	rootLevel level = iota
	principalLevel
	homeLevel
)

// A resource is what a URL path names, and its path ends with a slash.
type resource struct {
	path  string
	level level
}

const principalPath = "/principal/"

func homePath(home string) string {
	return "/" + home + "/"
}

func resolve(urlPath string) (resource, bool) {
	segments := strings.FieldsFunc(urlPath, func(r rune) bool { return r == '/' })
	switch {
	case len(segments) == 0:
		return resource{path: "/", level: rootLevel}, true
	case "/"+strings.Join(segments, "/")+"/" == principalPath:
		return resource{path: principalPath, level: principalLevel}, true
	case len(segments) == 1 && (segments[0] == calendarsHome || segments[0] == addressBooksHome):
		return resource{path: homePath(segments[0]), level: homeLevel}, true
	}
	return resource{}, false
}
