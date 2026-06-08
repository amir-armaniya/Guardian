package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	DefaultRetentionHours  = 72
	DefaultProxyListenAddr = "127.0.0.1:8080"
	DefaultSnapshotsDir    = "/.guardian/snapshots"
	DefaultBaseDir         = "/var/lib/guardian"
	DefaultLogDir          = "/var/log/guardian"
)

type Config struct {
	DBPath          string
	SnapshotsDir    string
	LogDir          string
	LogPath         string
	RetentionHours  int
	ProxyListenAddr string
	LogLevel        string
}

func Default() Config {
	base := DefaultBaseDir
	logDir := DefaultLogDir

	return Config{
		DBPath:          filepath.Join(base, "guardian.db"),
		SnapshotsDir:    DefaultSnapshotsDir,
		LogDir:          logDir,
		LogPath:         filepath.Join(logDir, "guardian.log"),
		RetentionHours:  DefaultRetentionHours,
		ProxyListenAddr: DefaultProxyListenAddr,
		LogLevel:        "info",
	}
}

func EnsurePaths(cfg Config) error {
	dirs := []string{
		filepath.Dir(cfg.DBPath),
		cfg.SnapshotsDir,
		cfg.LogDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("mkdir %s: %w", d, err)
		}
	}
	return nil
}
