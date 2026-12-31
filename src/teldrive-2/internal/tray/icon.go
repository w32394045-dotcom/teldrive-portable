package tray

import _ "embed"

// trayIcon is the application icon embedded into teldrive.exe. A portable
// bundle must keep its tray icon even if the folder around the exe is replaced.
//
//go:embed assets/tray.ico
var trayIcon []byte
