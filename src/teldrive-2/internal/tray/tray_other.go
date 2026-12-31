//go:build !windows

package tray

import "errors"

// Options is the set of actions the tray exposes. Only Windows uses it.
type Options struct {
	URL  string
	Open func() error
	Copy func() error
	Quit func()
}

// Tray is a no-op on platforms without the Windows notification area.
type Tray struct{}

// Supported reports whether this build can create a notification-area icon.
func Supported() bool { return false }

// Start reports that there is no tray on this platform.
func Start(Options) (*Tray, error) { return nil, errors.New("tray is only available on Windows") }

// Close is a no-op on this platform.
func (*Tray) Close() {}
