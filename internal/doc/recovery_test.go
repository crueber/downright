package doc

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeSwapRecordFile(t *testing.T, recDir, filename string, rec swapRecord) string {
	t.Helper()
	if err := os.MkdirAll(recDir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(recDir, filename)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStartupRestoresDiskBackedAndUntitledSwaps(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(filePath, []byte("# Original\r\nBody\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr1 := NewManager(recDir, nil)
	diskDoc, err := mgr1.OpenFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr1.UpdateContent(diskDoc.ID, "# Edited\r\nNew body\r\n"); err != nil {
		t.Fatal(err)
	}
	if err := mgr1.FlushSwap(diskDoc.ID); err != nil {
		t.Fatal(err)
	}
	unt := mgr1.CreateUntitled()
	if _, err := mgr1.UpdateContent(unt.ID, "recovered untitled draft"); err != nil {
		t.Fatal(err)
	}
	if err := mgr1.FlushSwap(unt.ID); err != nil {
		t.Fatal(err)
	}
	diskSwap := filepath.Join(recDir, diskDoc.ID+".swap.json")
	untSwap := filepath.Join(recDir, unt.ID+".swap.json")
	diskDocPath := diskDoc.Path
	mgr1.CloseAll()

	// Simulate a pre-fix directory mode that should be tightened on startup.
	if err := os.Chmod(recDir, 0o755); err != nil {
		t.Fatal(err)
	}

	mgr2 := NewManager(recDir, nil)
	defer mgr2.CloseAll()
	if got := mgr2.RecoveredCount(); got != 2 {
		t.Fatalf("RecoveredCount = %d, want 2", got)
	}
	if warnings := mgr2.RecoveryWarnings(); len(warnings) != 0 {
		t.Fatalf("unexpected recovery warnings: %v", warnings)
	}
	info, err := os.Stat(recDir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if got := info.Mode().Perm(); got != 0o700 {
			t.Fatalf("recovery dir perm = %o, want 0700", got)
		}
	}

	docs := mgr2.List()
	if len(docs) != 2 || docs[0].ID != diskDoc.ID || docs[1].ID != unt.ID {
		t.Fatalf("restored docs = %+v, want [%s %s]", docs, diskDoc.ID, unt.ID)
	}

	gotDisk := docs[0]
	if !gotDisk.Dirty || gotDisk.IsUntitled || gotDisk.Path != diskDocPath ||
		gotDisk.Title != "notes.md" || gotDisk.Kind != KindMarkdown ||
		gotDisk.LineEnding != "CRLF" || gotDisk.BaseDir != filepath.Dir(diskDocPath) ||
		gotDisk.Content != "# Edited\nNew body\n" {
		t.Fatalf("unexpected restored disk-backed doc: %+v", gotDisk)
	}

	gotUnt := docs[1]
	if !gotUnt.Dirty || !gotUnt.IsUntitled || gotUnt.Path != "" ||
		gotUnt.Title != unt.Title || gotUnt.Kind != KindMarkdown ||
		gotUnt.LineEnding != "LF" || gotUnt.Content != "recovered untitled draft" {
		t.Fatalf("unexpected restored untitled doc: %+v", gotUnt)
	}

	// Recovery files stay in place until the restored buffer is explicitly handled.
	for _, swapPath := range []string{diskSwap, untSwap} {
		if _, err := os.Stat(swapPath); err != nil {
			t.Fatalf("recovery swap %q missing after restore: %v", swapPath, err)
		}
	}

	// Next generated ID must not collide with restored IDs.
	next := mgr2.CreateUntitled()
	if next.ID == gotDisk.ID || next.ID == gotUnt.ID || next.ID != "doc-3" {
		t.Fatalf("next document ID = %q, want doc-3 (existing %q, %q)", next.ID, gotDisk.ID, gotUnt.ID)
	}
}

func TestStartupRestoresSparseSwapIDsAndPreventsCollision(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	writeSwapRecordFile(t, recDir, "doc-5.swap.json", swapRecord{
		ID:         "doc-5",
		Title:      "Sparse.md",
		Kind:       KindMarkdown,
		Content:    "sparse recovered content",
		LineEnding: "LF",
		IsUntitled: false,
	})
	// A corrupt record with a sane filename must still reserve its ID so startup
	// never overwrites potentially recoverable bytes with a new document swap.
	if err := os.WriteFile(filepath.Join(recDir, "doc-3.swap.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()
	if mgr.RecoveredCount() != 1 {
		t.Fatalf("RecoveredCount = %d, want 1", mgr.RecoveredCount())
	}
	if len(mgr.RecoveryWarnings()) == 0 {
		t.Fatal("expected warning for corrupt doc-3 swap")
	}
	next := mgr.CreateUntitled()
	if next.ID != "doc-6" {
		t.Fatalf("next document ID = %q, want doc-6", next.ID)
	}
	docs := mgr.List()
	if len(docs) != 2 || docs[0].ID != "doc-5" || docs[0].Content != "sparse recovered content" || !docs[0].Dirty {
		t.Fatalf("unexpected restored docs: %+v", docs)
	}
}

func TestStartupRecoverySkipsCorruptWithoutDeleting(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	validSwap := writeSwapRecordFile(t, recDir, "doc-1.swap.json", swapRecord{
		ID:         "doc-1",
		Title:      "Good.md",
		Kind:       KindMarkdown,
		Content:    "good content",
		LineEnding: "LF",
	})

	corruptPath := filepath.Join(recDir, "doc-2.swap.json")
	corruptData := []byte("{not valid json")
	if err := os.WriteFile(corruptPath, corruptData, 0o600); err != nil {
		t.Fatal(err)
	}
	unknownFieldPath := filepath.Join(recDir, "doc-3.swap.json")
	if err := os.WriteFile(unknownFieldPath, []byte(`{"id":"doc-3","path":"","title":"Bad.md","content":"x","lineEnding":"LF","updatedAt":"","extra":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	badLineEndingPath := writeSwapRecordFile(t, recDir, "doc-4.swap.json", swapRecord{
		ID:         "doc-4",
		Title:      "BadLE.md",
		Content:    "x",
		LineEnding: "CR",
	})
	mismatchPath := writeSwapRecordFile(t, recDir, "doc-5.swap.json", swapRecord{
		ID:         "doc-6",
		Title:      "Mismatch.md",
		Content:    "x",
		LineEnding: "LF",
	})
	oversizedPath := filepath.Join(recDir, "doc-7.swap.json")
	over, err := os.Create(oversizedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := over.Truncate(MaxSwapRecordBytes + 1); err != nil {
		over.Close()
		t.Fatal(err)
	}
	if err := over.Close(); err != nil {
		t.Fatal(err)
	}
	dirSwapPath := filepath.Join(recDir, "doc-8.swap.json")
	if err := os.MkdirAll(dirSwapPath, 0o700); err != nil {
		t.Fatal(err)
	}
	badNamePath := filepath.Join(recDir, "bad-name.swap.json")
	if err := os.WriteFile(badNamePath, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	unrelatedPath := filepath.Join(recDir, "notes.txt")
	if err := os.WriteFile(unrelatedPath, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()
	if mgr.RecoveredCount() != 1 {
		t.Fatalf("RecoveredCount = %d, want 1", mgr.RecoveredCount())
	}
	docs := mgr.List()
	if len(docs) != 1 || docs[0].ID != "doc-1" || docs[0].Content != "good content" || !docs[0].Dirty {
		t.Fatalf("restored docs = %+v, want only doc-1", docs)
	}
	warnings := strings.Join(mgr.RecoveryWarnings(), "\n")
	for _, name := range []string{"doc-2.swap.json", "doc-3.swap.json", "doc-4.swap.json", "doc-5.swap.json", "doc-7.swap.json", "doc-8.swap.json", "bad-name.swap.json"} {
		if !strings.Contains(warnings, name) {
			t.Errorf("expected warning mentioning %q, got:\n%s", name, warnings)
		}
	}
	if strings.Contains(warnings, "notes.txt") {
		t.Errorf("unexpected warning for unrelated file:\n%s", warnings)
	}

	// Corrupt/invalid files are never silently deleted or rewritten.
	for _, p := range []string{
		validSwap, corruptPath, unknownFieldPath, badLineEndingPath,
		mismatchPath, oversizedPath, dirSwapPath, badNamePath, unrelatedPath,
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("recovery file %q was unexpectedly removed: %v", p, err)
		}
	}
	gotCorrupt, err := os.ReadFile(corruptPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCorrupt) != string(corruptData) {
		t.Fatalf("corrupt recovery file content changed: %q", gotCorrupt)
	}

	// IDs seen in sane filenames (including corrupt ones) are reserved.
	next := mgr.CreateUntitled()
	if next.ID != "doc-9" {
		t.Fatalf("next document ID = %q, want doc-9", next.ID)
	}
}

func TestStartupRemovesStaleSwapMatchingDisk(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "saved.md")
	if err := os.WriteFile(filePath, []byte("# Already Saved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	swapPath := writeSwapRecordFile(t, recDir, "doc-1.swap.json", swapRecord{
		ID:         "doc-1",
		Path:       filePath,
		Title:      "saved.md",
		Kind:       KindMarkdown,
		Content:    "# Already Saved\n",
		LineEnding: "LF",
	})

	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()
	if mgr.RecoveredCount() != 0 {
		t.Fatalf("RecoveredCount = %d, want 0 for stale swap", mgr.RecoveredCount())
	}
	if docs := mgr.List(); len(docs) != 0 {
		t.Fatalf("stale swap restored docs = %+v, want none", docs)
	}
	if _, err := os.Stat(swapPath); !os.IsNotExist(err) {
		t.Fatalf("stale swap was not removed: stat err = %v", err)
	}
	warnings := strings.Join(mgr.RecoveryWarnings(), "\n")
	if !strings.Contains(warnings, "stale") {
		t.Fatalf("expected stale cleanup warning, got %q", warnings)
	}
	disk, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(disk) != "# Already Saved\n" {
		t.Fatalf("disk content changed during stale cleanup: %q", disk)
	}
}

func TestStartupRemovesStaleSwapMatchingCRLFDisk(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "saved-crlf.md")
	if err := os.WriteFile(filePath, []byte("# Saved\r\nBody\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	swapPath := writeSwapRecordFile(t, recDir, "doc-1.swap.json", swapRecord{
		ID:         "doc-1",
		Path:       filePath,
		Title:      "saved-crlf.md",
		Kind:       KindMarkdown,
		Content:    "# Saved\nBody\n",
		LineEnding: "CRLF",
	})

	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()
	if mgr.RecoveredCount() != 0 || len(mgr.List()) != 0 {
		t.Fatalf("expected stale CRLF swap to be cleaned, got count=%d docs=%+v", mgr.RecoveredCount(), mgr.List())
	}
	if _, err := os.Stat(swapPath); !os.IsNotExist(err) {
		t.Fatalf("stale CRLF swap was not removed: stat err = %v", err)
	}
}

func TestRecoveredBufferSurvivesSecondCrashBeforeFlush(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")

	mgr1 := NewManager(recDir, nil)
	unt := mgr1.CreateUntitled()
	if _, err := mgr1.UpdateContent(unt.ID, "draft survives crashes"); err != nil {
		t.Fatal(err)
	}
	if err := mgr1.FlushSwap(unt.ID); err != nil {
		t.Fatal(err)
	}
	swapPath := filepath.Join(recDir, unt.ID+".swap.json")
	originalSwap, err := os.ReadFile(swapPath)
	if err != nil {
		t.Fatal(err)
	}
	mgr1.CloseAll()

	mgr2 := NewManager(recDir, nil)
	if mgr2.RecoveredCount() != 1 {
		t.Fatalf("RecoveredCount = %d, want 1", mgr2.RecoveredCount())
	}
	// Do not edit; simulate another crash by closing without explicit save/discard.
	if err := mgr2.FlushAllSwaps(); err != nil {
		t.Fatalf("FlushAllSwaps on restored doc failed: %v", err)
	}
	mgr2.CloseAll()

	afterCrash, err := os.ReadFile(swapPath)
	if err != nil {
		t.Fatalf("swap missing after second crash before first flush: %v", err)
	}
	if string(afterCrash) != string(originalSwap) {
		t.Fatalf("swap changed after second crash before first flush:\n got %s\nwant %s", afterCrash, originalSwap)
	}

	mgr3 := NewManager(recDir, nil)
	defer mgr3.CloseAll()
	if mgr3.RecoveredCount() != 1 {
		t.Fatalf("RecoveredCount after second crash = %d, want 1", mgr3.RecoveredCount())
	}
	docs := mgr3.List()
	if len(docs) != 1 || docs[0].ID != unt.ID || docs[0].Content != "draft survives crashes" || !docs[0].Dirty {
		t.Fatalf("docs after second crash = %+v, want restored %s", docs, unt.ID)
	}
}

func TestRecoveredSwapCleanupOnSaveSaveAsAndClose(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(filePath, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr1 := NewManager(recDir, nil)
	diskDoc, err := mgr1.OpenFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr1.UpdateContent(diskDoc.ID, "saved from recovery\n"); err != nil {
		t.Fatal(err)
	}
	if err := mgr1.FlushSwap(diskDoc.ID); err != nil {
		t.Fatal(err)
	}
	untSaveAs := mgr1.CreateUntitled()
	if _, err := mgr1.UpdateContent(untSaveAs.ID, "untitled save-as\n"); err != nil {
		t.Fatal(err)
	}
	if err := mgr1.FlushSwap(untSaveAs.ID); err != nil {
		t.Fatal(err)
	}
	untClose := mgr1.CreateUntitled()
	if _, err := mgr1.UpdateContent(untClose.ID, "discard on close\n"); err != nil {
		t.Fatal(err)
	}
	if err := mgr1.FlushSwap(untClose.ID); err != nil {
		t.Fatal(err)
	}
	mgr1.CloseAll()

	mgr2 := NewManager(recDir, nil)
	defer mgr2.CloseAll()
	if mgr2.RecoveredCount() != 3 {
		t.Fatalf("RecoveredCount = %d, want 3", mgr2.RecoveredCount())
	}

	saved, err := mgr2.Save(diskDoc.ID)
	if err != nil {
		t.Fatalf("Save restored doc failed: %v", err)
	}
	if saved.Dirty || saved.Content != "saved from recovery\n" {
		t.Fatalf("unexpected saved doc: %+v", saved)
	}
	if _, err := os.Stat(filepath.Join(recDir, diskDoc.ID+".swap.json")); !os.IsNotExist(err) {
		t.Fatalf("swap survived Save: stat err = %v", err)
	}
	raw, err := os.ReadFile(filePath)
	if err != nil || string(raw) != "saved from recovery\n" {
		t.Fatalf("disk after Save = %q err=%v", raw, err)
	}

	saveAsPath := filepath.Join(dir, "saved-as.md")
	saveAsDoc, err := mgr2.SaveAs(untSaveAs.ID, saveAsPath)
	if err != nil {
		t.Fatalf("SaveAs restored doc failed: %v", err)
	}
	wantSaveAsPath, err := filepath.EvalSymlinks(dir)
	if err == nil {
		wantSaveAsPath = filepath.Join(wantSaveAsPath, "saved-as.md")
	} else {
		wantSaveAsPath = saveAsPath
	}
	if saveAsDoc.Dirty || saveAsDoc.IsUntitled || saveAsDoc.Path != wantSaveAsPath {
		t.Fatalf("unexpected SaveAs doc: %+v", saveAsDoc)
	}
	if _, err := os.Stat(filepath.Join(recDir, untSaveAs.ID+".swap.json")); !os.IsNotExist(err) {
		t.Fatalf("swap survived SaveAs: stat err = %v", err)
	}
	raw, err = os.ReadFile(saveAsPath)
	if err != nil || string(raw) != "untitled save-as\n" {
		t.Fatalf("disk after SaveAs = %q err=%v", raw, err)
	}

	if err := mgr2.Close(untClose.ID); err != nil {
		t.Fatalf("Close restored doc failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(recDir, untClose.ID+".swap.json")); !os.IsNotExist(err) {
		t.Fatalf("swap survived Close: stat err = %v", err)
	}
}

func TestRecoveredDiskBackedDocIsExternalChangeAware(t *testing.T) {
	dir := t.TempDir()
	if canonical, err := filepath.EvalSymlinks(dir); err == nil {
		dir = canonical
	}
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "watched.md")
	if err := os.WriteFile(filePath, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr1 := NewManager(recDir, nil)
	opened, err := mgr1.OpenFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr1.UpdateContent(opened.ID, "unsaved recovered\n"); err != nil {
		t.Fatal(err)
	}
	if err := mgr1.FlushSwap(opened.ID); err != nil {
		t.Fatal(err)
	}
	mgr1.CloseAll()

	events := make(chan string, 4)
	mgr2 := NewManager(recDir, func(docID string) {
		select {
		case events <- docID:
		default:
		}
	})
	defer mgr2.CloseAll()
	if mgr2.RecoveredCount() != 1 {
		t.Fatalf("RecoveredCount = %d, want 1", mgr2.RecoveredCount())
	}
	if err := os.WriteFile(filePath, []byte("external change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case got := <-events:
			if got != opened.ID {
				t.Fatalf("external change doc ID = %q, want %q", got, opened.ID)
			}
			return
		case <-deadline:
			t.Fatal("timed out waiting for external change notification on recovered doc")
		}
	}
}

func TestRecoveredSwapDetectsExternalModificationAfterSwapWrite(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "conflict.md")
	if err := os.WriteFile(filePath, []byte("initial\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	swapTime := time.Now().Add(-10 * time.Second).UTC().Format(time.RFC3339Nano)
	writeSwapRecordFile(t, recDir, "doc-1.swap.json", swapRecord{
		ID:         "doc-1",
		Path:       filePath,
		Title:      "conflict.md",
		Kind:       KindMarkdown,
		Content:    "stale draft\n",
		LineEnding: "LF",
		UpdatedAt:  swapTime,
	})
	if err := os.WriteFile(filePath, []byte("newer external content\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()

	got, ok := mgr.Get("doc-1")
	if !ok {
		t.Fatal("expected doc-1 recovered")
	}
	if !got.ExternalModified {
		t.Fatalf("expected ExternalModified=true when disk mtime exceeds swap UpdatedAt")
	}
	if _, err := mgr.Reload("doc-1"); err != nil {
		t.Fatal(err)
	}
	reloaded, _ := mgr.Get("doc-1")
	if reloaded.ExternalModified || reloaded.Dirty || reloaded.Content != "newer external content\n" {
		t.Fatalf("unexpected doc after Reload: %+v", reloaded)
	}
}

func TestUpdateContentNoopAndMaxDocumentBytesAndUntitledSeqAdvance(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "clean.md")
	if err := os.WriteFile(filePath, []byte("hello\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	writeSwapRecordFile(t, recDir, "doc-2.swap.json", swapRecord{
		ID:         "doc-2",
		Title:      "Untitled-7.md",
		Content:    "draft 7",
		LineEnding: "LF",
		IsUntitled: true,
		BaseDir:    "/tmp/should-be-cleared",
	})
	// Duplicate path pointing at clean.md should be skipped once doc-1 claims it.
	writeSwapRecordFile(t, recDir, "doc-3.swap.json", swapRecord{
		ID:         "doc-3",
		Path:       filePath,
		Title:      "clean.md",
		Content:    "edit 3",
		LineEnding: "LF",
	})
	writeSwapRecordFile(t, recDir, "doc-4.swap.json", swapRecord{
		ID:         "doc-4",
		Path:       filePath,
		Title:      "clean.md",
		Content:    "edit 4",
		LineEnding: "LF",
	})

	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()

	nextUnt := mgr.CreateUntitled()
	if nextUnt.Title != "Untitled-8.md" {
		t.Fatalf("CreateUntitled after Untitled-7 recovery = %q, want Untitled-8.md", nextUnt.Title)
	}
	restoredUnt, ok := mgr.Get("doc-2")
	if !ok || restoredUnt.BaseDir != "" {
		t.Fatalf("restored untitled BaseDir = %q, want empty", restoredUnt.BaseDir)
	}
	if _, exists := mgr.Get("doc-4"); exists {
		t.Fatal("expected duplicate canonical path swap doc-4 to be skipped")
	}

	cleanPath := filepath.Join(dir, "fresh.md")
	if err := os.WriteFile(cleanPath, []byte("same line\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fresh, err := mgr.OpenFile(cleanPath)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := mgr.UpdateContent(fresh.ID, "same line\n")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Dirty {
		t.Fatal("expected UpdateContent with identical normalized text not to mark document dirty")
	}

	oversized := strings.Repeat("a", MaxDocumentBytes+1)
	if _, err := mgr.UpdateContent(fresh.ID, oversized); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("UpdateContent oversized err = %v, want ErrDocumentTooLarge", err)
	}
}

func TestWatchDirLockedFailureDoesNotPolluteRefcount(t *testing.T) {
	mgr := NewManager("", nil)
	defer mgr.CloseAll()

	mgr.mu.Lock()
	watched, err := mgr.watchDirLocked(filepath.Join(t.TempDir(), "does-not-exist"))
	count := len(mgr.watchedDirs)
	mgr.mu.Unlock()
	if err == nil {
		t.Fatal("expected watchDirLocked on missing directory to return error")
	}
	if watched != "" || count != 0 {
		t.Fatalf("failed watchDirLocked left watched=%q count=%d", watched, count)
	}
}
