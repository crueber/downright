package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecentPath(t *testing.T) {
	p, err := RecentPath()
	if err != nil {
		t.Fatalf("RecentPath() error = %v", err)
	}
	if !strings.HasSuffix(p, filepath.Join("downright", "recent.json")) {
		t.Fatalf("RecentPath() = %q, expected suffix downright/recent.json", p)
	}
}

func TestLoadRecentMissingReturnsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "recent.json")
	got, err := LoadRecent(path)
	if err != nil {
		t.Fatalf("LoadRecent(missing) error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("LoadRecent(missing) = %#v, want empty non-nil slice", got)
	}
}

func TestAddNormalizeRemoveAndCapRecentFiles(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	var list []RecentFile

	for i := 1; i <= 12; i++ {
		p := filepath.Join("/docs", fmt.Sprintf("note-%02d.md", i))
		list = AddRecent(list, p, t0.Add(time.Duration(i)*time.Minute))
	}
	if len(list) != MaxRecentFiles {
		t.Fatalf("len(list) = %d, want %d", len(list), MaxRecentFiles)
	}
	if list[0].Path != filepath.Join("/docs", "note-12.md") || list[0].Title != "note-12.md" {
		t.Fatalf("most recent entry = %+v, want note-12.md", list[0])
	}
	if list[MaxRecentFiles-1].Path != filepath.Join("/docs", "note-03.md") {
		t.Fatalf("oldest retained entry = %+v, want note-03.md", list[MaxRecentFiles-1])
	}

	// Re-adding note-05 moves it to index 0 without duplicating.
	list = AddRecent(list, filepath.Join("/docs", "note-05.md"), t0.Add(20*time.Minute))
	if len(list) != MaxRecentFiles {
		t.Fatalf("len(list) after dedup move = %d, want %d", len(list), MaxRecentFiles)
	}
	if list[0].Path != filepath.Join("/docs", "note-05.md") {
		t.Fatalf("moved entry = %+v, want note-05.md at index 0", list[0])
	}

	// Removing note-05 shrinks list cleanly.
	list = RemoveRecent(list, filepath.Join("/docs", "note-05.md"))
	if len(list) != MaxRecentFiles-1 {
		t.Fatalf("len(list) after remove = %d, want %d", len(list), MaxRecentFiles-1)
	}
	for _, item := range list {
		if item.Path == filepath.Join("/docs", "note-05.md") {
			t.Fatalf("removed path still present: %+v", item)
		}
	}
}

func TestSaveAndLoadRecentRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "recent.json")

	raw := []RecentFile{
		{Path: "  "},
		{Path: "/tmp/alpha.md", OpenedAt: "2026-12-16T10:00:00Z"},
		{Path: "/tmp/alpha.md", Title: "duplicate"},
		{Path: "/tmp/beta.md", Title: "Custom Beta"},
	}
	if err := SaveRecent(path, raw); err != nil {
		t.Fatalf("SaveRecent() error = %v", err)
	}

	got, err := LoadRecent(path)
	if err != nil {
		t.Fatalf("LoadRecent() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2: %+v", len(got), got)
	}
	if got[0].Path != "/tmp/alpha.md" || got[0].Title != "alpha.md" {
		t.Fatalf("got[0] = %+v, want alpha.md backfilled title", got[0])
	}
	if got[1].Path != "/tmp/beta.md" || got[1].Title != "Custom Beta" {
		t.Fatalf("got[1] = %+v, want beta.md", got[1])
	}

	// Ensure no stray temp files remain
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "recent.json" {
		t.Fatalf("unexpected files in config dir: %v", entries)
	}
}
