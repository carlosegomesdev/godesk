package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Record is what the server keeps per Peer ID across restarts.
type Record struct {
	UUID []byte `json:"uuid"`
	PK   []byte `json:"pk"`
}

// Store persists the ID -> (UUID, public key) bindings in a JSON file, so that
// a restart does not let anyone else claim an ID that is already in use.
type Store struct {
	path string
	mu   sync.Mutex
	recs map[string]Record
}

// OpenStore loads path, or starts empty if it does not exist.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, recs: make(map[string]Record)}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.recs); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// All returns a copy of every record.
func (s *Store) All() map[string]Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Record, len(s.recs))
	for k, v := range s.recs {
		out[k] = v
	}
	return out
}

// Put saves one record and rewrites the file atomically.
func (s *Store) Put(id string, rec Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs[id] = rec
	raw, err := json.Marshal(s.recs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
