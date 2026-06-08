package ui

import (
	"fmt"
	"time"

	"guardian/internal/store"
)

func PrintStatus(s *store.SnapshotRecord) {
	if s == nil {
		fmt.Println("No snapshots found.")
		return
	}

	fmt.Println("Latest Snapshot:")
	fmt.Printf("  ID:        %s\n", s.ID)
	fmt.Printf("  CreatedAt: %s\n", formatTime(s.CreatedAt))
	fmt.Printf("  Reason:    %s\n", s.Reason)
	fmt.Printf("  Path:      %s\n", s.Path)
	fmt.Printf("  ReadOnly:  %v\n", s.ReadOnly)
}

func PrintTimeline(list []store.SnapshotRecord) {
	if len(list) == 0 {
		fmt.Println("No snapshots found.")
		return
	}

	fmt.Println("Snapshot Timeline:")
	for _, s := range list {
		fmt.Printf("- %s | %s | %s\n",
			formatTime(s.CreatedAt),
			s.ID,
			s.Reason,
		)
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	return t.Local().Format(time.RFC3339)
}
