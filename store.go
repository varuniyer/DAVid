package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// A collectionState is a collection's properties, each of which is nil until a client sets it, and
// ChangeCount, which counts the writes and deletions of the collection's objects. Changes maps the
// name of each object that was ever written or deleted to the count at its latest change.
type collectionState struct {
	DisplayName *string
	Description *string
	Color       *string
	Components  *[]string
	ChangeCount int
	Changes     map[string]int
}

var calendarComponents = []string{"VEVENT", "VTODO", "VJOURNAL"}

// components lists the component types that a calendar takes, which are the ones its MKCALENDAR
// named, or all three.
func (state collectionState) components() []string {
	if state.Components != nil {
		return *state.Components
	}
	return calendarComponents
}

func (davServer *server) location(target resource) string {
	return filepath.Join(davServer.dataDirectory, target.home, target.collection, target.object)
}

func (davServer *server) statePath(collection resource) string {
	return filepath.Join(davServer.location(collection), ".david.json")
}

func (davServer *server) loadState(target resource) (collectionState, error) {
	var state collectionState
	content, err := os.ReadFile(davServer.statePath(target))
	if err != nil {
		return state, err
	}
	return state, json.Unmarshal(content, &state)
}

func (davServer *server) saveState(target resource, state collectionState) error {
	content, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return writeFile(davServer.statePath(target), content)
}

// writeFile replaces the file through a rename, so a reader sees the old content or the new.
func writeFile(path string, content []byte) error {
	temporary := path + ".new"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// memberPaths lists the URL paths of a home's collections or a collection's objects, in ReadDir's
// sorted order.
func (davServer *server) memberPaths(target resource) ([]string, error) {
	entries, err := os.ReadDir(davServer.location(target))
	if errors.Is(err, fs.ErrNotExist) && target.level == homeLevel {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if !isHidden(entry.Name()) && entry.IsDir() == (target.level == homeLevel) {
			paths = append(paths, target.memberPath(entry.Name()))
		}
	}
	return paths, nil
}

// A loadedResource is a resource with what its properties read: a collection's state or an object's content.
type loadedResource struct {
	resource
	state    collectionState
	content  []byte
	modified time.Time
}

// load reports fs.ErrNotExist for a missing collection or object.
func (davServer *server) load(target resource) (loadedResource, error) {
	loaded := loadedResource{resource: target}
	if target.level < collectionLevel {
		return loaded, nil
	}
	if target.level == collectionLevel {
		state, err := davServer.loadState(target)
		loaded.state = state
		return loaded, err
	}
	information, err := os.Stat(davServer.location(target))
	if err != nil {
		return loaded, err
	}
	loaded.modified = information.ModTime()
	loaded.content, err = os.ReadFile(davServer.location(target))
	return loaded, err
}

func entityTag(content []byte) string {
	digest := sha256.Sum256(content)
	return `"` + hex.EncodeToString(digest[:16]) + `"`
}
