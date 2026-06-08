package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// SnapshotRecord is the persisted snapshot metadata.
// NOTE: actual btrfs snapshot lives on disk; this is only metadata.
type SnapshotRecord struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	CreatedAt time.Time `json:"created_at"`
	Reason    string    `json:"reason"`
	ReadOnly  bool      `json:"read_only"`
}

type dbData struct {
	Snapshots map[string]SnapshotRecord `json:"snapshots"`
}

// Store is the interface for snapshot record persistence.
type Store interface {
	SaveSnapshot(rec SnapshotRecord) error
	GetSnapshot(id string) (SnapshotRecord, bool)
	ListSnapshots() []SnapshotRecord
	DeleteSnapshot(id string) error
}

// JSONStore implements Store using a JSON file on disk.
type JSONStore struct {
	path string
	mu   sync.Mutex
	data dbData
}

// New creates or loads the JSON store at given path.
func New(path string) (Store, error) {
	return NewJSONFile(path)
}

// NewJSONFile creates or loads the JSON store at given path.
func NewJSONFile(path string) (*JSONStore, error) {
	if path == "" {
		return nil, fmt.Errorf("empty store path")
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("mkdir store dir: %w", err)
	}

	s := &JSONStore{path: path}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *JSONStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// default empty db
	s.data = dbData{Snapshots: map[string]SnapshotRecord{}}

	_, err := os.Stat(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			// create empty file
			return s.saveLocked()
		}
		return fmt.Errorf("stat store: %w", err)
	}

	b, err := os.ReadFile(s.path)
	if err != nil {
		return fmt.Errorf("read store: %w", err)
	}
	if len(b) == 0 {
		return nil
	}

	if err := json.Unmarshal(b, &s.data); err != nil {
		return fmt.Errorf("unmarshal store: %w", err)
	}

	// ensure map
	if s.data.Snapshots == nil {
		s.data.Snapshots = map[string]SnapshotRecord{}
	}
	return nil
}

func (s *JSONStore) saveLocked() error {
	tmpFile, err := os.CreateTemp(filepath.Dir(s.path), ".guardian-db-*.tmp")
	if err != nil {
		return fmt.Errorf("create tmp store: %w", err)
	}
	tmpName := tmpFile.Name()
	defer os.Remove(tmpName)

	if err := os.Chmod(tmpName, 0o600); err != nil {
		tmpFile.Close()
		return fmt.Errorf("chmod tmp store: %w", err)
	}

	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		tmpFile.Close()
		return fmt.Errorf("marshal store: %w", err)
	}

	if _, err := tmpFile.Write(b); err != nil {
		tmpFile.Close()
		return fmt.Errorf("write tmp store: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close tmp store: %w", err)
	}

	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("rename store: %w", err)
	}

	return nil
}

// SaveSnapshot inserts or updates a snapshot record.
func (s *JSONStore) SaveSnapshot(rec SnapshotRecord) error {
	if rec.ID == "" {
		return fmt.Errorf("snapshot id required")
	}
	if rec.Path == "" {
		return fmt.Errorf("snapshot path required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Snapshots[rec.ID] = rec
	return s.saveLocked()
}

// GetSnapshot fetches a snapshot by ID.
func (s *JSONStore) GetSnapshot(id string) (SnapshotRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.data.Snapshots[id]
	return rec, ok
}

// ListSnapshots returns all snapshots.
func (s *JSONStore) ListSnapshots() []SnapshotRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]SnapshotRecord, 0, len(s.data.Snapshots))
	for _, v := range s.data.Snapshots {
		out = append(out, v)
	}
	return out
}

// DeleteSnapshot removes a snapshot record.
func (s *JSONStore) DeleteSnapshot(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.data.Snapshots, id)
	return s.saveLocked()
}
