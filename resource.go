package main

import "strings"

// The two homes are the URL's first segment and the data directory's two subdirectories.
const (
	calendarsHome    = "calendars"
	addressBooksHome = "addressbooks"
)

type level int

const (
	rootLevel level = iota
	principalLevel
	homeLevel
	collectionLevel
)

// A resource is what a URL path names. It holds the names down to its level, and its path ends
// with a slash.
type resource struct {
	path             string
	level            level
	home, collection string
}

const principalPath = "/principal/"

// directoryPath is the URL path of the root, a home, or a collection, from the names down to it.
func directoryPath(names ...string) string {
	return "/" + strings.Join(append(names, ""), "/")
}

func isHidden(name string) bool {
	return strings.HasPrefix(name, ".")
}

func resolve(urlPath string) (resource, bool) {
	segments := strings.FieldsFunc(urlPath, func(r rune) bool { return r == '/' })
	for _, segment := range segments {
		if isHidden(segment) || strings.ContainsRune(segment, 0) {
			return resource{}, false
		}
	}
	found := resource{path: directoryPath(segments...), level: homeLevel}
	switch {
	case len(segments) == 0:
		found.level = rootLevel
		return found, true
	case found.path == principalPath:
		found.level = principalLevel
		return found, true
	case len(segments) > 2 || (segments[0] != calendarsHome && segments[0] != addressBooksHome):
		return resource{}, false
	}
	found.home = segments[0]
	if len(segments) > 1 {
		found.level, found.collection = collectionLevel, segments[1]
	}
	return found, true
}
