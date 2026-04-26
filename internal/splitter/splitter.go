package splitter

import (
	"fmt"
	"os"
	"path/filepath"
)

type FileEntry struct {
	AbsPath string
	DstName string
	Size    int64
}

type Bin struct {
	Index     int
	Files     []FileEntry
	TotalSize int64
}

type Plan struct {
	SourceDir  string
	DestParent string
	BaseName   string
	TargetSize int64
	Bins       []Bin
	Skipped    []FileEntry
	TotalFiles int
	TotalBytes int64
}

type Progress struct {
	BytesCopied int64
	FilesDone   int
	Err         error
}

func BuildPlan(sourceDir string, targetSize int64) (Plan, error) {
	abs, err := filepath.Abs(sourceDir)
	if err != nil {
		return Plan{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Plan{}, err
	}
	if !info.IsDir() {
		return Plan{}, fmt.Errorf("not a directory: %s", abs)
	}
	files, total, err := Scan(abs)
	if err != nil {
		return Plan{}, err
	}
	bins, skipped := Pack(files, targetSize)
	return Plan{
		SourceDir:  abs,
		DestParent: filepath.Dir(abs),
		BaseName:   filepath.Base(abs),
		TargetSize: targetSize,
		Bins:       bins,
		Skipped:    skipped,
		TotalFiles: len(files),
		TotalBytes: total,
	}, nil
}

func (p Plan) BinPath(idx int) string {
	return filepath.Join(p.DestParent, fmt.Sprintf("%s_%d", p.BaseName, idx))
}

func (p Plan) TotalToCopy() int64 {
	var t int64
	for _, b := range p.Bins {
		t += b.TotalSize
	}
	return t
}

func (p Plan) FilesToCopy() int {
	var n int
	for _, b := range p.Bins {
		n += len(b.Files)
	}
	return n
}
