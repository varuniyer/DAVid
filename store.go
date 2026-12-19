package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// A collectionState is a collection's properties, each of which is nil until a client sets it.
type collectionState struct {
	DisplayName *string
	Description *string
	Color       *string
}

func (s *server) location(target resource) string {
	return filepath.Join(s.data, target.home, target.collection)
}

func (s *server) statePath(collection resource) string {
	return filepath.Join(s.location(collection), ".david.json")
}

func (s *server) loadState(target resource) (collectionState, error) {
	var state collectionState
	content, err := os.ReadFile(s.statePath(target))
	if err != nil {
		return state, err
	}
	return state, json.Unmarshal(content, &state)
}

// saveState replaces the file through a rename, so a reader sees the old state or the new.
func (s *server) saveState(target resource, state collectionState) error {
	content, err := json.Marshal(state)
	if err != nil {
		return err
	}
	temporary := s.statePath(target) + ".new"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, s.statePath(target))
}

// A loadedResource is a resource with what its properties read, which is a collection's state.
type loadedResource struct {
	resource
	state collectionState
}
