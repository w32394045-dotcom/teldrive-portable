package desktop

// shellText is every word the native shell says. The window and the tray are the
// only surfaces that do not come from the web interface, so their labels are
// translated here rather than in the UI catalogs: the shell can outlive a page
// load, and it must be able to speak before the drive answers at all.
type shellText struct {
	// OpenDrive is the window's primary button: the drive opens in the browser.
	OpenDrive string
	// OpenInBrowser is the tray item for the same action.
	OpenInBrowser string
	// CopyAddress copies the local address.
	CopyAddress string
	// Copied is the copy button's confirmation, shown for a moment.
	Copied string
	// LocalAddress labels the address card.
	LocalAddress string
	// RemoteAccess labels the card that puts the drive on the local network.
	RemoteAccess string
	// RemoteHint explains what the code on that card is for.
	RemoteHint string
	// RemoteOff is shown when the drive is not reachable from the network.
	RemoteOff string
	// RemoteOffHint says where the setting lives.
	RemoteOffHint string
	// Settings opens the page that turns network access on.
	Settings string
	// Pending formats the count of devices waiting for approval.
	Pending string
	// PendingAction opens the page where they are approved.
	PendingAction string

	// Status pill.
	Running  string
	Starting string
	Stopped  string

	// Footer and tray.
	FooterHint string
	Quit       string
	TrayOpen   string
	TrayCopy   string
	TrayQuit   string
}

var chineseText = shellText{
	OpenDrive:     "打开 Teldrive",
	OpenInBrowser: "在浏览器中打开",
	CopyAddress:   "复制地址",
	Copied:        "已复制",
	LocalAddress:  "本机地址",
	RemoteAccess:  "手机 / 平板访问",
	RemoteHint:    "同一网络里扫码，或手动输入地址；第一次访问需要在这台电脑上批准。",
	RemoteOff:     "局域网访问未开启",
	RemoteOffHint: "在网页的「设置 → 局域网」里开启。",
	Settings:      "去网页设置",
	Pending:       "%d 台设备等待批准",
	PendingAction: "在网页中处理",
	Running:       "运行中",
	Starting:      "正在启动",
	Stopped:       "已停止",
	FooterHint:    "关闭窗口后仍在后台运行，托盘图标可以再次打开",
	Quit:          "退出",
	TrayOpen:      "打开窗口",
	TrayCopy:      "复制地址",
	TrayQuit:      "退出 Teldrive",
}

var englishText = shellText{
	OpenDrive:     "Open Teldrive",
	OpenInBrowser: "Open in browser",
	CopyAddress:   "Copy address",
	Copied:        "Copied",
	LocalAddress:  "This computer",
	RemoteAccess:  "Phones and tablets",
	RemoteHint:    "Scan on the same network, or type the address; the first visit needs approval on this computer.",
	RemoteOff:     "Network access is off",
	RemoteOffHint: "Turn it on in the web interface under Settings → Network.",
	Settings:      "Open settings",
	Pending:       "%d waiting for approval",
	PendingAction: "Review in the browser",
	Running:       "Running",
	Starting:      "Starting",
	Stopped:       "Stopped",
	FooterHint:    "Closing this window keeps the drive running; the tray icon opens it again",
	Quit:          "Quit",
	TrayOpen:      "Open window",
	TrayCopy:      "Copy address",
	TrayQuit:      "Quit Teldrive",
}

// shellTextFor picks the shell's language from a Windows language identifier.
// The shell does not follow the interface's language setting: it has to speak
// before the interface has loaded anything, and the language of the system is
// the only honest answer at that point. Chinese gets Chinese; everything else
// gets English, which is the fallback every other surface in the drive uses.
func shellTextFor(languageID uint32) shellText {
	const primaryChinese = 0x04
	if languageID&0x3ff == primaryChinese {
		return chineseText
	}
	return englishText
}
