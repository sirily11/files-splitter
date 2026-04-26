package splitter

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanFlattensAndResolvesCollisions(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "a.txt"), 10)
	mustWrite(t, filepath.Join(root, "b.txt"), 20)
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "sub", "a.txt"), 5)
	mustWrite(t, filepath.Join(root, "sub", "deep.bin"), 7)

	entries, total, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if total != 42 {
		t.Errorf("total = %d, want 42", total)
	}
	if len(entries) != 4 {
		t.Fatalf("expected 4 entries, got %d", len(entries))
	}

	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.DstName)
	}
	slices.Sort(names)
	want := []string{"a.txt", "a_1.txt", "b.txt", "deep.bin"}
	if !slices.Equal(names, want) {
		t.Errorf("dst names = %v, want %v", names, want)
	}
}

func TestScanEmpty(t *testing.T) {
	root := t.TempDir()
	entries, total, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 || total != 0 {
		t.Errorf("expected empty scan, got %d entries / %d bytes", len(entries), total)
	}
}

func TestScanSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "real.txt"), 10)
	if err := os.Symlink(filepath.Join(root, "real.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	entries, _, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].DstName != "real.txt" {
		t.Errorf("expected only real.txt, got %+v", entries)
	}
}

func mustWrite(t *testing.T, path string, size int) {
	t.Helper()
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
