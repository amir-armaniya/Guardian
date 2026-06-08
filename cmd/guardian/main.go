package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"guardian/internal/config"
	"guardian/internal/proxy"
	"guardian/internal/risk"
	"guardian/internal/snapshot"
	"guardian/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		return
	}

	cmd := os.Args[1]
	switch cmd {
	case "status":
		handleStatus()
	case "timeline":
		handleTimeline()
	case "snapshot":
		handleSnapshot()
	case "restore":
		handleRestore()
	case "cleanup":
		handleCleanup()
	case "proxy":
		requireRoot()
		handleProxy()
	default:
		usage()
	}
}

func handleStatus() {
	cfg := config.Default()
	if err := config.EnsurePaths(cfg); err != nil {
		fatal("ensure paths", err)
	}

	st, err := store.NewJSONFile(cfg.DBPath)
	if err != nil {
		fatal("store init", err)
	}

	list := st.ListSnapshots()
	if len(list) == 0 {
		fmt.Println("No snapshots found.")
		return
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})

	s := list[0]
	fmt.Printf("Latest Snapshot:\n")
	fmt.Printf("  ID:        %s\n", s.ID)
	fmt.Printf("  CreatedAt: %s\n", s.CreatedAt.Local().Format(time.RFC3339))
	fmt.Printf("  Reason:    %s\n", s.Reason)
	fmt.Printf("  Path:      %s\n", s.Path)
	fmt.Printf("  ReadOnly:  %v\n", s.ReadOnly)
}

func handleTimeline() {
	cfg := config.Default()
	if err := config.EnsurePaths(cfg); err != nil {
		fatal("ensure paths", err)
	}

	st, err := store.NewJSONFile(cfg.DBPath)
	if err != nil {
		fatal("store init", err)
	}

	list := st.ListSnapshots()
	if len(list) == 0 {
		fmt.Println("No snapshots found.")
		return
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})

	fmt.Println("Snapshot Timeline:")
	for _, s := range list {
		fmt.Printf("- %s | %s | %s\n",
			s.CreatedAt.Local().Format(time.RFC3339),
			s.ID,
			s.Reason,
		)
	}
}

func handleSnapshot() {
	cfg := config.Default()
	if err := config.EnsurePaths(cfg); err != nil {
		fatal("ensure paths", err)
	}

	reason := "manual"
	if len(os.Args) >= 3 {
		reason = strings.TrimSpace(os.Args[2])
	}

	eng, err := snapshot.NewBtrfsEngine(cfg.SnapshotsDir)
	if err != nil {
		fatal("snapshot engine", err)
	}

	st, err := store.NewJSONFile(cfg.DBPath)
	if err != nil {
		fatal("store init", err)
	}

	snap, err := eng.Create(reason)
	if err != nil {
		fatal("create snapshot", err)
	}

	if err := st.SaveSnapshot(store.SnapshotRecord{
		ID:        snap.ID,
		Path:      snap.Path,
		CreatedAt: snap.CreatedAt,
		Reason:    snap.Reason,
		ReadOnly:  snap.ReadOnly,
	}); err != nil {
		fatal("save snapshot", err)
	}

	fmt.Printf("Snapshot created: %s\n", snap.ID)
	fmt.Printf("Path: %s\n", snap.Path)
}

func handleRestore() {
	requireRoot()
	cfg := config.Default()
	if err := config.EnsurePaths(cfg); err != nil {
		fatal("ensure paths", err)
	}

	if len(os.Args) < 3 {
		fatal("usage", fmt.Errorf("guardian restore <snapshot-id>"))
	}
	id := strings.TrimSpace(os.Args[2])
	if id == "" {
		fatal("restore", fmt.Errorf("invalid snapshot id"))
	}

	st, err := store.NewJSONFile(cfg.DBPath)
	if err != nil {
		fatal("store init", err)
	}

	snapRec, ok := st.GetSnapshot(id)
	if !ok {
		fatal("restore", fmt.Errorf("snapshot not found: %s", id))
	}

	fmt.Println("Restore this snapshot?")
	fmt.Println("Changes after this moment will be lost.")
	fmt.Print("[Y/n]: ")

	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		fmt.Println("Cancelled.")
		return
	}
	line = strings.TrimSpace(strings.ToLower(line))
	if line == "n" || line == "no" {
		fmt.Println("Cancelled.")
		return
	}

	eng, err := snapshot.NewBtrfsEngine(cfg.SnapshotsDir)
	if err != nil {
		fatal("snapshot engine", err)
	}

	needsReboot, err := eng.Restore(snapRec.Path)
	if err != nil {
		fatal("restore", err)
	}

	fmt.Println("System restore prepared.")
	if needsReboot {
		fmt.Println("Reboot required to apply snapshot.")
	}
}

func handleCleanup() {
	requireRoot()
	cfg := config.Default()
	if err := config.EnsurePaths(cfg); err != nil {
		fatal("ensure paths", err)
	}

	st, err := store.NewJSONFile(cfg.DBPath)
	if err != nil {
		fatal("store init", err)
	}

	eng, err := snapshot.NewBtrfsEngine(cfg.SnapshotsDir)
	if err != nil {
		fatal("snapshot engine", err)
	}

	list := st.ListSnapshots()
	if len(list) == 0 {
		fmt.Println("No snapshots to clean up.")
		return
	}

	cutoff := time.Now().Add(-time.Duration(cfg.RetentionHours) * time.Hour)
	var cleaned int

	for _, snap := range list {
		if snap.CreatedAt.Before(cutoff) {
			if err := eng.Delete(snap.Path); err != nil {
				fmt.Printf("Failed to delete %s: %v\n", snap.ID, err)
				continue
			}
			_ = st.DeleteSnapshot(snap.ID)
			fmt.Printf("Cleaned: %s (%s)\n", snap.ID, snap.CreatedAt.Format(time.RFC3339))
			cleaned++
		}
	}

	if cleaned == 0 {
		fmt.Println("No old snapshots to clean up.")
	} else {
		fmt.Printf("Cleaned up %d snapshot(s).\n", cleaned)
	}
}

func handleProxy() {
	cfg := config.Default()
	if err := config.EnsurePaths(cfg); err != nil {
		fatal("ensure paths", err)
	}

	fs := flag.NewFlagSet("proxy", flag.ExitOnError)
	listen := fs.String("listen", cfg.ProxyListenAddr, "proxy listen address")
	timeout := fs.Duration("timeout", 30*time.Second, "proxy timeout")
	_ = fs.Parse(os.Args[2:])

	st, err := store.NewJSONFile(cfg.DBPath)
	if err != nil {
		fatal("store init", err)
	}

	eng, err := snapshot.NewBtrfsEngine(cfg.SnapshotsDir)
	if err != nil {
		fatal("snapshot engine", err)
	}

	rules := risk.DefaultRules()
	evaluator := &risk.EvaluatorAdapter{Rules: rules}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	p := proxy.New(proxy.Config{
		ListenAddr: *listen,
		Timeout:    *timeout,
	}, eng, st, evaluator, logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
		<-ch
		cancel()
	}()

	if err := p.ListenAndServe(ctx); err != nil {
		fatal("proxy", err)
	}
}

func requireRoot() {
	if os.Geteuid() != 0 {
		fmt.Println("Guardian requires sudo/root.")
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("guardian [status|timeline|snapshot|restore|cleanup|proxy]")
}

func fatal(op string, err error) {
	fmt.Printf("%s error: %v\n", op, err)
	os.Exit(1)
}
