package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// Store keeps data on disk, so that events survive a restart without internet.
// A nil Store keeps nothing.
type Store struct {
	dir   string
	saved map[string][sha256.Size]byte
}

func openStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir, saved: map[string][sha256.Size]byte{}}, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name+".json") }

// save writes value unless it is what the last save wrote, which spares the SD
// card. A power cut leaves either the old or the new file, never half of one.
func (s *Store) save(name string, value any) error {
	if s == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if s.saved[name] == sum {
		return nil
	}
	file, err := os.CreateTemp(s.dir, name+".*.tmp") // readable by the owner only
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	err = errors.Join(err, file.Sync(), file.Close())
	if err == nil {
		err = os.Rename(file.Name(), s.path(name))
	}
	if err != nil {
		os.Remove(file.Name())
		return err
	}
	s.saved[name] = sum
	return nil
}

// load fills value from an earlier save and reports whether there was one. A
// damaged file is set aside instead of stopping the calendar.
func (s *Store) load(name string, value any) bool {
	if s == nil {
		return false
	}
	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err == nil {
		if err = json.Unmarshal(data, value); err == nil {
			s.saved[name] = sha256.Sum256(data)
			return true
		}
		err = fmt.Errorf("%w, kept as %s.broken", err, s.path(name))
		os.Rename(s.path(name), s.path(name)+".broken")
	}
	log.Printf("reading saved data: %v", err)
	return false
}
