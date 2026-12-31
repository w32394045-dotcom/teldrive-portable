//go:build windows

package desktop

import (
	"path/filepath"
	"testing"
)

func utf16Buffer(parts ...string) []uint16 {
	buffer := make([]uint16, 0)
	for _, part := range parts {
		for _, value := range part {
			buffer = append(buffer, uint16(value))
		}
		buffer = append(buffer, 0)
	}
	return append(buffer, 0, 0)
}

func TestParseOpenFileNames(t *testing.T) {
	t.Parallel()

	single := parseOpenFileNames(utf16Buffer(`C:\Users\A\movie.mkv`))
	if len(single) != 1 || single[0] != filepath.FromSlash(`C:\Users\A\movie.mkv`) {
		t.Fatalf("single selection = %#v", single)
	}

	multi := parseOpenFileNames(utf16Buffer(`D:\照片 2026`, "one.jpg", "two.jpg"))
	if len(multi) != 2 ||
		multi[0] != filepath.Join(`D:\照片 2026`, "one.jpg") ||
		multi[1] != filepath.Join(`D:\照片 2026`, "two.jpg") {
		t.Fatalf("multi selection = %#v", multi)
	}
}
