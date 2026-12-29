package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/banquet-date-hold-manager/internal/holds"
)

// Store keeps the booking ledger in memory and on disk in one plain JSON file.
//
// There is no database and no server beyond this binary. The file sits wherever
// the owner points -data at, so it can live in a folder that is already backed
// up. Writes go to a temporary file in the same directory and are renamed over
// the old one, so a crash, a full disk or a closed laptop leaves the previous
// good file intact rather than half of a new one. The in-memory register is
// only changed after the new file is safely on disk.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *holds.Register
}

// OpenStore loads the data file, or starts an empty ledger if there is not one
// yet. An empty or unreadable file is refused rather than opened as new — a
// cut-off file is a loss, and hiding it would be worse than stopping. A file
// whose hash chain does not hold is refused too: it was changed outside this
// tool, and the register it describes can no longer be trusted.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: holds.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new ledger", absolute)
	}
	loaded := holds.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (it may be truncated): restore your backup copy — %w", absolute, err)
	}
	loaded.Normalise()
	if ok, _, detail := loaded.VerifyChain(); !ok {
		return nil, fmt.Errorf("the data file %s does not verify: %s. It was changed outside this tool; restore your backup copy (do not edit the ledger by hand)", absolute, detail)
	}
	s.register = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the owner always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(r *holds.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against a copy of the register under a write lock, saves the
// copy, and only then makes it the register. If fn or the save fails, memory
// and disk both still hold what they held before.
func (s *Store) Write(fn func(r *holds.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.register)
	if err != nil {
		return fmt.Errorf("could not copy the ledger: %w", err)
	}
	next := holds.New()
	if err := json.Unmarshal(raw, next); err != nil {
		return fmt.Errorf("could not copy the ledger: %w", err)
	}
	next.Normalise()
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.register = next
	return nil
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save(register *holds.Register) error {
	raw, err := json.MarshalIndent(register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the ledger: %w", err)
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

	// The ledger holds a venue's enquirers, their phone numbers and their
	// deposits. It is readable by its owner and nobody else.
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
