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
	objectLevel
)

// A resource is what a URL path names. It holds the names down to its level, and the path of every
// level above an object ends with a slash.
type resource struct {
	path                     string
	level                    level
	home, collection, object string
}

const principalPath = "/principal/"

// directoryPath is the URL path of the root, a home, or a collection, from the names down to it.
func directoryPath(names ...string) string {
	return "/" + strings.Join(append(names, ""), "/")
}

func (davResource resource) collectionOf() resource {
	return resource{path: directoryPath(davResource.home, davResource.collection), level: collectionLevel, home: davResource.home, collection: davResource.collection}
}

// memberPath is the URL path of a home's collection or a collection's object of that name.
func (davResource resource) memberPath(name string) string {
	return davResource.path + name
}

func isHidden(name string) bool {
	return strings.HasPrefix(name, ".")
}

func resolve(urlPath string) (resource, bool) {
	segments := strings.FieldsFunc(urlPath, func(character rune) bool { return character == '/' })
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
	case len(segments) > 3 || (segments[0] != calendarsHome && segments[0] != addressBooksHome):
		return resource{}, false
	}
	found.home = segments[0]
	if len(segments) > 1 {
		found.level, found.collection = collectionLevel, segments[1]
	}
	if len(segments) > 2 {
		found.level, found.object = objectLevel, segments[2]
		found.path = strings.TrimSuffix(found.path, "/")
	}
	return found, true
}
