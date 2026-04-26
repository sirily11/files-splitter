package splitter

import "testing"

func TestPackBasic(t *testing.T) {
	files := []FileEntry{
		{AbsPath: "a", DstName: "a", Size: 60},
		{AbsPath: "b", DstName: "b", Size: 50},
		{AbsPath: "c", DstName: "c", Size: 40},
		{AbsPath: "d", DstName: "d", Size: 30},
	}
	bins, skipped := Pack(files, 100)
	if len(skipped) != 0 {
		t.Fatalf("expected no skipped, got %d", len(skipped))
	}
	// FFD: 60→bin1; 50→bin2; 40→bin2 (50+40=90); 30→bin1 (60+30=90).
	if len(bins) != 2 {
		t.Fatalf("expected 2 bins, got %d", len(bins))
	}
	for i, b := range bins {
		if b.TotalSize > 100 {
			t.Errorf("bin %d size %d exceeds target 100", i, b.TotalSize)
		}
		if b.Index != i+1 {
			t.Errorf("bin %d has Index %d, want %d", i, b.Index, i+1)
		}
	}
}

func TestPackSkipsOversize(t *testing.T) {
	files := []FileEntry{
		{AbsPath: "huge", DstName: "huge", Size: 200},
		{AbsPath: "small", DstName: "small", Size: 50},
	}
	bins, skipped := Pack(files, 100)
	if len(skipped) != 1 || skipped[0].DstName != "huge" {
		t.Fatalf("expected huge skipped, got %+v", skipped)
	}
	if len(bins) != 1 || bins[0].Files[0].DstName != "small" {
		t.Fatalf("expected single bin with small, got %+v", bins)
	}
}

func TestPackEmpty(t *testing.T) {
	bins, skipped := Pack(nil, 100)
	if len(bins) != 0 || len(skipped) != 0 {
		t.Fatalf("expected empty results, got %d bins / %d skipped", len(bins), len(skipped))
	}
}

func TestPackEqualToTarget(t *testing.T) {
	// File exactly equal to target should fit, not be skipped.
	files := []FileEntry{{AbsPath: "x", DstName: "x", Size: 100}}
	bins, skipped := Pack(files, 100)
	if len(skipped) != 0 {
		t.Fatalf("file equal to target should not be skipped")
	}
	if len(bins) != 1 || bins[0].TotalSize != 100 {
		t.Fatalf("expected one full bin, got %+v", bins)
	}
}
