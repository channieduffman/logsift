package output

import "testing"

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		bytes int64
		want  string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1 KB"},
		{1536, "1.5 KB"},
		{1048576, "1 MB"},
		{1572864, "1.5 MB"},
		{1073741824, "1 GB"},
	}
	for _, c := range cases {
		if got := formatBytes(c.bytes); got != c.want {
			t.Errorf("formatBytes(%d) = %q, want %q", c.bytes, got, c.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("", 50); got != "-" {
		t.Errorf("empty: got %q, want %q", got, "-")
	}
	if got := truncate("short", 50); got != "short" {
		t.Errorf("short: got %q, want %q", got, "short")
	}
	long := "0123456789012345678901234567890123456789012345678901234567890"
	got := truncate(long, 50)
	if len(got) != 50 {
		t.Errorf("truncated len = %d, want 50", len(got))
	}
	if got[47:] != "..." {
		t.Errorf("truncated suffix = %q, want %q", got[47:], "...")
	}
}
