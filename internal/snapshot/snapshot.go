package snapshot

import "time"

// Snapshot represents a single btrfs snapshot metadata.
type Snapshot struct {
	ID        string
	Path      string
	CreatedAt time.Time
	Reason    string
	ReadOnly  bool
}

// Engine is the interface for snapshot lifecycle operations.
type Engine interface {
	Create(reason string) (*Snapshot, error)
	Restore(snapshotPath string) (needsReboot bool, err error)
	Delete(path string) error
	List() ([]Snapshot, error)
}
