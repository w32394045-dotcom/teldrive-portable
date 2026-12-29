package desktop

import (
	"errors"

	"rsc.io/qr"
)

// encodeQR turns a URL into a module grid. It is separated from the window so it
// can be tested without a desktop: the window only draws what this returns.
//
// The shell encodes at level M: a QR code on a laptop screen is read from a phone
// a few inches away, which is the easy case, but a little redundancy costs
// nothing at this size.
func encodeQR(value string) ([][]bool, error) {
	if value == "" {
		return nil, errors.New("nothing to encode")
	}
	code, err := qr.Encode(value, qr.M)
	if err != nil {
		return nil, err
	}
	matrix := make([][]bool, code.Size)
	for y := 0; y < code.Size; y++ {
		row := make([]bool, code.Size)
		for x := 0; x < code.Size; x++ {
			row[x] = code.Black(x, y)
		}
		matrix[y] = row
	}
	return matrix, nil
}
