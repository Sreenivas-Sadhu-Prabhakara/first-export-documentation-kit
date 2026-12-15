package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/first-export-documentation-kit/internal/exportkit"
)

// Store keeps the kit in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the exporter
// points -data at, so it can live in a folder that is already backed up.
// Writes go to a temporary file in the same directory and are then renamed
// over the old one, so a crash, a full disk or a closed laptop leaves the
// previous good file intact rather than half of a new one.
//
// The file holds somebody's buyers, their prices and their registration
// numbers. It is written readable by its owner and nobody else.
type Store struct {
	mu   sync.RWMutex
	path string
	kit  *exportkit.Kit
}

// OpenStore loads the data file, or starts an empty kit if there is not one
// yet. It does not create the file until something is saved, so running the
// tool to look at it leaves nothing behind.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, kit: exportkit.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := exportkit.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.kit = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the exporter always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the kit under a read lock. fn must not keep the pointer
// or change anything behind it.
func (s *Store) Read(fn func(k *exportkit.Kit)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.kit)
}

// Write runs fn against the kit under a write lock and saves the file if fn
// succeeds. Nothing is saved if fn fails, and the domain validates every edit
// before it touches a shipment, so a rejected edit leaves memory untouched too.
func (s *Store) Write(fn func(k *exportkit.Kit) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.kit); err != nil {
		return err
	}
	return s.save()
}

// save writes the data file atomically: a temporary file in the same
// directory, flushed to disk, then renamed over the target.
func (s *Store) save() error {
	s.kit.Normalise()
	raw, err := json.MarshalIndent(s.kit, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the kit: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
