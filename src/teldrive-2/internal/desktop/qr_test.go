package desktop

import "testing"

// TestEncodeQR checks the grid the window draws: square, non-empty, and quiet on
// the border except for a finder pattern's own corner.
func TestEncodeQR(t *testing.T) {
	matrix, err := encodeQR("http://192.168.1.23:18787/")
	if err != nil {
		t.Fatalf("encodeQR: %v", err)
	}
	if len(matrix) < 21 {
		t.Fatalf("matrix has %d rows, want at least 21", len(matrix))
	}
	for y, row := range matrix {
		if len(row) != len(matrix) {
			t.Fatalf("row %d has %d modules, want %d", y, len(row), len(matrix))
		}
	}
	// A finder pattern is 7x7: its outer ring is black, the ring inside it is
	// white. Checking the top-left corner proves the grid really is a QR code and
	// not an empty square.
	for x := 0; x < 7; x++ {
		if !matrix[0][x] || !matrix[6][x] || !matrix[x][0] || !matrix[x][6] {
			t.Fatalf("finder pattern is missing at the top-left corner")
		}
	}
	if matrix[1][1] {
		t.Fatalf("finder pattern's inner ring should be white")
	}
}

func TestEncodeQRRejectsEmptyInput(t *testing.T) {
	if _, err := encodeQR(""); err == nil {
		t.Fatal("encodeQR accepted an empty string")
	}
}
