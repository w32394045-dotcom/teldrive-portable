package desktop

import "errors"

var (
	// ErrPickerCancelled means the person closed the native picker without
	// choosing anything. It is not an error to show them.
	ErrPickerCancelled = errors.New("native picker cancelled")
	// ErrPickerUnavailable means this build/platform has no native file picker.
	ErrPickerUnavailable = errors.New("native file picker unavailable")
)
