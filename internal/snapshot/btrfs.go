package snapshot

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var (
	slugRe      = regexp.MustCompile(`[^a-z0-9\-]+`)
	subvolIDRe  = regexp.MustCompile(`(?m)^\s*Subvolume ID:\s*([0-9]+)\s*$`)
)

const btrfsMagic = 0x9123683E

// BtrfsEngine handles btrfs snapshot operations.
type BtrfsEngine struct {
	RootSubvol   string // e.g. "/"
	SnapshotsDir string // e.g. "/.guardian/snapshots"
}

// NewBtrfsEngine creates a btrfs snapshot engine.
func NewBtrfsEngine(snapshotsDir string) (*BtrfsEngine, error) {
	if snapshotsDir == "" {
		snapshotsDir = "/.guardian/snapshots"
	}

	if err := ensureBtrfs("/"); err != nil {
		return nil, err
	}

	root, err := DetectRootSubvolume()
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(snapshotsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshots dir: %w", err)
	}

	if err := ensureSameFS("/", snapshotsDir); err != nil {
		return nil, err
	}

	return &BtrfsEngine{
		RootSubvol:   root,
		SnapshotsDir: snapshotsDir,
	}, nil
}

// DetectRootSubvolume returns "/" if it is a btrfs subvolume.
func DetectRootSubvolume() (string, error) {
	ok, err := okSubvol("/")
	if err != nil {
		return "", err
	}
	if ok {
		return "/", nil
	}
	return "", errors.New("root is not a btrfs subvolume")
}

// Create creates a readonly snapshot of the root subvolume.
func (e *BtrfsEngine) Create(reason string) (*Snapshot, error) {
	if e == nil {
		return nil, errors.New("nil engine")
	}
	if reason == "" {
		reason = "snapshot"
	}

	ts := time.Now().UTC()
	name := fmt.Sprintf("%s-%s", ts.Format("20060102-150405"), slugify(reason))
	path := filepath.Join(e.SnapshotsDir, name)

	if err := runBtrfs("subvolume", "snapshot", "-r", e.RootSubvol, path); err != nil {
		return nil, fmt.Errorf("create snapshot: %w", err)
	}

	return &Snapshot{
		ID:        name,
		Path:      path,
		CreatedAt: ts,
		Reason:    reason,
		ReadOnly:  true,
	}, nil
}

// Delete removes a snapshot subvolume.
func (e *BtrfsEngine) Delete(path string) error {
	if e == nil {
		return errors.New("nil engine")
	}
	if path == "" {
		return errors.New("empty snapshot path")
	}
	absPath, err := filepath.Abs(path)
	if err != nil || !strings.HasPrefix(absPath, e.SnapshotsDir) {
		return errors.New("snapshot path outside snapshots directory")
	}
	if err := runBtrfs("subvolume", "delete", path); err != nil {
		return fmt.Errorf("delete snapshot: %w", err)
	}
	return nil
}

// Restore sets the default subvolume to the snapshot.
// NOTE: Requires reboot to take effect.
func (e *BtrfsEngine) Restore(snapshotPath string) (needsReboot bool, err error) {
	if e == nil {
		return false, errors.New("nil engine")
	}
	if snapshotPath == "" {
		return false, errors.New("empty snapshot path")
	}
	absPath, err := filepath.Abs(snapshotPath)
	if err != nil || !strings.HasPrefix(absPath, e.SnapshotsDir) {
		return false, errors.New("snapshot path outside snapshots directory")
	}

	id, err := subvolID(snapshotPath)
	if err != nil {
		return false, fmt.Errorf("get snapshot subvol id: %w", err)
	}

	if err := runBtrfs("subvolume", "set-default", id, "/"); err != nil {
		return false, fmt.Errorf("set-default: %w", err)
	}

	return true, nil
}

// List lists snapshots under SnapshotsDir by reading directory entries.
func (e *BtrfsEngine) List() ([]Snapshot, error) {
	if e == nil {
		return nil, errors.New("nil engine")
	}

	entries, err := os.ReadDir(e.SnapshotsDir)
	if err != nil {
		return nil, fmt.Errorf("read snapshots dir: %w", err)
	}

	var out []Snapshot
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		path := filepath.Join(e.SnapshotsDir, ent.Name())
		out = append(out, Snapshot{
			ID:       ent.Name(),
			Path:     path,
			ReadOnly: true,
		})
	}
	return out, nil
}

// --- helpers ---

func okSubvol(path string) (bool, error) {
	cmd := exec.Command("btrfs", "subvolume", "show", path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		s := strings.ToLower(stderr.String())
		if strings.Contains(s, "not a btrfs subvolume") ||
			strings.Contains(s, "not a btrfs filesystem") {
			return false, nil
		}
		return false, fmt.Errorf("btrfs subvolume show %s: %s", path, strings.TrimSpace(stderr.String()))
	}
	return true, nil
}

func subvolID(path string) (string, error) {
	out, err := exec.Command("btrfs", "subvolume", "show", path).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("btrfs subvolume show: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	re := subvolIDRe
	m := re.FindStringSubmatch(string(out))
	if len(m) != 2 {
		return "", fmt.Errorf("cannot parse subvolume id from output")
	}
	return m[1], nil
}

func runBtrfs(args ...string) error {
	cmd := exec.Command("btrfs", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("btrfs %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return nil
}

func ensureBtrfs(path string) error {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return fmt.Errorf("statfs %s: %w", path, err)
	}
	if st.Type != btrfsMagic {
		return fmt.Errorf("path %s is not on btrfs", path)
	}
	return nil
}

func ensureSameFS(a, b string) error {
	var sta, stb syscall.Statfs_t
	if err := syscall.Statfs(a, &sta); err != nil {
		return err
	}
	if err := syscall.Statfs(b, &stb); err != nil {
		return err
	}
	if sta.Fsid != stb.Fsid {
		return fmt.Errorf("snapshots dir must be on same filesystem as root")
	}
	if sta.Type != btrfsMagic {
		return fmt.Errorf("not on btrfs filesystem")
	}
	return nil
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugRe.ReplaceAllString(s, "")
	if s == "" {
		return "snapshot"
	}
	return s
}
