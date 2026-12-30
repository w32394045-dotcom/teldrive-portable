//go:build !windows

package desktop

import "errors"

// CopyToClipboard reports that the native clipboard is only implemented on Windows.
func CopyToClipboard(string) error { return errors.New("the clipboard is only available on Windows") }
