package splitter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRunEndToEnd(t *testing.T) {
	parent := t.TempDir()
	source := filepath.Join(parent, "src")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(source, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 12 files of varying sizes — small enough to keep test fast.
	type made struct {
		path string
		size int
	}
	var files []made
	files = append(files, made{filepath.Join(source, "huge.bin"), 250_000})        // skipped at 100KB target
	files = append(files, made{filepath.Join(source, "alpha.txt"), 30_000})
	files = append(files, made{filepath.Join(source, "beta.txt"), 40_000})
	files = append(files, made{filepath.Join(source, "gamma.txt"), 50_000})
	files = append(files, made{filepath.Join(source, "delta.txt"), 25_000})
	files = append(files, made{filepath.Join(source, "epsilon.txt"), 15_000})
	files = append(files, made{filepath.Join(source, "sub", "alpha.txt"), 10_000}) // collision after flatten
	files = append(files, made{filepath.Join(source, "sub", "deep.bin"), 5_000})

	var hashes []string
	for _, f := range files {
		mustWriteRandom(t, f.path, f.size)
		hashes = append(hashes, sha(t, f.path))
	}

	target := int64(100_000) // 100 KB cap

	plan, err := BuildPlan(source, target)
	if err != nil {
		t.Fatal(err)
	}
	if plan.BaseName != "src" {
		t.Errorf("BaseName = %q, want \"src\"", plan.BaseName)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].DstName != "huge.bin" {
		t.Errorf("expected huge.bin in skipped, got %+v", plan.Skipped)
	}
	if len(plan.Bins) == 0 {
		t.Fatal("expected at least one bin")
	}
	for i, b := range plan.Bins {
		if b.TotalSize > target {
			t.Errorf("bin %d size %d exceeds target %d", i, b.TotalSize, target)
		}
	}

	progress := make(chan Progress, 64)
	go Run(context.Background(), plan, progress)

	var bytesCopied int64
	var filesDone int
	for p := range progress {
		if p.Err != nil {
			t.Fatalf("progress error: %v", p.Err)
		}
		bytesCopied += p.BytesCopied
		filesDone += p.FilesDone
	}
	if filesDone != plan.FilesToCopy() {
		t.Errorf("filesDone = %d, want %d", filesDone, plan.FilesToCopy())
	}
	if bytesCopied != plan.TotalToCopy() {
		t.Errorf("bytesCopied = %d, want %d", bytesCopied, plan.TotalToCopy())
	}

	// Verify destination folders exist as siblings of source and sizes match.
	for _, b := range plan.Bins {
		dir := plan.BinPath(b.Index)
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Fatalf("expected directory %s: %v", dir, err)
		}
		var binActual int64
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != len(b.Files) {
			t.Errorf("bin %d has %d files on disk, want %d", b.Index, len(entries), len(b.Files))
		}
		for _, e := range entries {
			fi, err := e.Info()
			if err != nil {
				t.Fatal(err)
			}
			binActual += fi.Size()
			// hash check against original
			dstPath := filepath.Join(dir, e.Name())
			gotHash := sha(t, dstPath)
			// destination name may have been suffixed for collision (alpha.txt → alpha_1.txt);
			// match against any source whose hash equals.
			if !slices.Contains(hashes, gotHash) {
				t.Errorf("hash for %s did not match any source file", dstPath)
			}
		}
		if binActual != b.TotalSize {
			t.Errorf("bin %d on-disk total %d, plan said %d", b.Index, binActual, b.TotalSize)
		}
	}

	// Originals must still exist (copy semantics).
	for _, f := range files {
		if _, err := os.Stat(f.path); err != nil {
			t.Errorf("original missing after copy: %s (%v)", f.path, err)
		}
	}
}

func TestRunRefusesExistingTargets(t *testing.T) {
	parent := t.TempDir()
	source := filepath.Join(parent, "src")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteRandom(t, filepath.Join(source, "x.bin"), 1_000)

	// Pre-create the would-be target folder.
	if err := os.Mkdir(filepath.Join(parent, "src_1"), 0o755); err != nil {
		t.Fatal(err)
	}

	plan, err := BuildPlan(source, 10_000)
	if err != nil {
		t.Fatal(err)
	}
	progress := make(chan Progress, 8)
	go Run(context.Background(), plan, progress)

	var sawErr bool
	for p := range progress {
		if p.Err != nil {
			sawErr = true
		}
	}
	if !sawErr {
		t.Error("expected error when target folder already exists")
	}
}

func mustWriteRandom(t *testing.T, path string, size int) {
	t.Helper()
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i * 31) ^ len(path))
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func sha(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}
