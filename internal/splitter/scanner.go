package splitter

import (
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

func Scan(root string) ([]FileEntry, int64, error) {
	var entries []FileEntry
	var total int64
	taken := make(map[string]struct{})

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		name := uniqueName(filepath.Base(path), taken)
		entries = append(entries, FileEntry{
			AbsPath: path,
			DstName: name,
			Size:    info.Size(),
		})
		total += info.Size()
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return entries, total, nil
}

func uniqueName(base string, taken map[string]struct{}) string {
	if _, ok := taken[base]; !ok {
		taken[base] = struct{}{}
		return base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		candidate := stem + "_" + strconv.Itoa(i) + ext
		if _, ok := taken[candidate]; !ok {
			taken[candidate] = struct{}{}
			return candidate
		}
	}
}
