//go:build !windows

package main

// enableUTF8Console is a no-op where the console already speaks UTF-8.
func enableUTF8Console() {}

// minimizeConsoleWindow is a no-op where there is no Windows console.
func minimizeConsoleWindow() {}

// attachParentConsole is unnecessary outside Windows.
func attachParentConsole() {}

// consoleOutputAvailable is always true on a regular terminal.
func consoleOutputAvailable() bool { return true }

// reportStartupFailure is unnecessary: the error already reached stderr.
func reportStartupFailure(error) {}
