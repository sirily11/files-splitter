package splitter

import "testing"

func TestParseSize(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"1024", 1024, true},
		{"1K", 1024, true},
		{"1KB", 1024, true},
		{"1k", 1024, true},
		{"100MB", 100 * 1024 * 1024, true},
		{"1.5GB", int64(1.5 * 1024 * 1024 * 1024), true},
		{"1G", 1 << 30, true},
		{"1T", 1 << 40, true},
		{"512K", 512 * 1024, true},
		{" 100 MB ", 100 * 1024 * 1024, true},
		{"", 0, false},
		{"abc", 0, false},
		{"-1MB", 0, false},
		{"0", 0, false},
		{"MB", 0, false},
	}
	for _, c := range cases {
		got, err := ParseSize(c.in)
		if c.ok {
			if err != nil {
				t.Errorf("ParseSize(%q) returned error %v, want %d", c.in, err, c.want)
				continue
			}
			if got != c.want {
				t.Errorf("ParseSize(%q) = %d, want %d", c.in, got, c.want)
			}
		} else {
			if err == nil {
				t.Errorf("ParseSize(%q) = %d, want error", c.in, got)
			}
		}
	}
}
