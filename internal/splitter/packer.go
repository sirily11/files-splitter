package splitter

import "sort"

func Pack(files []FileEntry, targetSize int64) ([]Bin, []FileEntry) {
	sorted := make([]FileEntry, len(files))
	copy(sorted, files)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Size > sorted[j].Size
	})
	var bins []Bin
	var skipped []FileEntry
	for _, f := range sorted {
		if f.Size > targetSize {
			skipped = append(skipped, f)
			continue
		}
		placed := false
		for i := range bins {
			if bins[i].TotalSize+f.Size <= targetSize {
				bins[i].Files = append(bins[i].Files, f)
				bins[i].TotalSize += f.Size
				placed = true
				break
			}
		}
		if !placed {
			bins = append(bins, Bin{
				Index:     len(bins) + 1,
				Files:     []FileEntry{f},
				TotalSize: f.Size,
			})
		}
	}
	return bins, skipped
}
