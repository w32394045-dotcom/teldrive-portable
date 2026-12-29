// Package desktop is the native shell around the portable drive on Windows.
//
// The drive is a web application, and this package does not pretend otherwise:
// the web interface stays the interface, and it opens in the browser. What this
// package adds is the part a browser cannot provide for a program started on this
// machine: a window of its own that says where the drive is and opens it, a tray
// icon so the drive can keep serving after that window is closed, and the two or
// three actions that only make sense on this side of the screen.
//
// The window is drawn by this package, directly against user32/gdi32. That is
// deliberate: a portable drive is copied between machines, so the binary stays
// static and CGO_ENABLED=0, with no toolkit and no runtime to install.
package desktop

import "errors"

// Status is what the shell reports about the drive: where it is, and whether
// anybody is waiting to be let in. The window reads it on a timer from the UI
// thread, so it must be cheap; the work that fills it belongs on another
// goroutine.
type Status struct {
	// Address is where this computer opens the drive.
	Address string
	// NetworkAddress is where another device on the same network opens it.
	NetworkAddress string
	// Ready reports that the drive answers at Address.
	Ready bool
	// Pending counts the devices waiting to be approved.
	Pending int
	// Detail is one line about what the drive is doing, shown under the title.
	Detail string
}

// Callbacks is everything the shell does on the user's behalf. Every callback
// runs on the UI thread, so it must return promptly; anything slow belongs on a
// goroutine of the caller's own.
type Callbacks struct {
	// Title is the window and tray title, and the text on the message boxes.
	Title string
	// StartHidden creates the program without showing the window. That is what
	// starting at login needs: nobody asked for a window then.
	StartHidden bool
	// DataDir is where the shell keeps its own state, beside the database,
	// inside the folder a person copies around.
	DataDir string
	// Status returns the current state; it is called on a timer.
	Status func() Status
	// Open opens a URL in the browser people already use. The window is the
	// shell; the drive itself is the web page, and that is where it belongs.
	Open func(url string) error
	// Copy puts text on the clipboard, for the address.
	Copy func(text string) error
	// Quit asks the application to shut down; the shell stops when it returns.
	Quit func()
	// Log receives diagnostics. A windowed program has no console to print them
	// to.
	Log func(msg string, args ...any)
}

func (c Callbacks) title() string {
	if c.Title == "" {
		return "Teldrive"
	}
	return c.Title
}

func (c Callbacks) log(msg string, args ...any) {
	if c.Log != nil {
		c.Log(msg, args...)
	}
}

// ErrUnsupported is returned on platforms without a native shell.
var ErrUnsupported = errors.New("the desktop shell is only implemented for Windows")
