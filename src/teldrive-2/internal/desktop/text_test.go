package desktop

import "testing"

// TestShellTextFor checks the one decision the shell makes about language: the
// system's language, not the interface's, because the window has to speak before
// the interface has loaded anything.
func TestShellTextFor(t *testing.T) {
	cases := []struct {
		name      string
		language  uint32
		wantLocal shellText
	}{
		{"simplified chinese", 0x0804, chineseText},
		{"traditional chinese", 0x0404, chineseText},
		{"chinese with a different sublanguage", 0x1004, chineseText},
		{"english", 0x0409, englishText},
		{"japanese", 0x0411, englishText},
		{"korean", 0x0412, englishText},
		{"german", 0x0407, englishText},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := shellTextFor(testCase.language); got != testCase.wantLocal {
				t.Fatalf("shellTextFor(%#x) = %q, want %q", testCase.language, got.OpenDrive, testCase.wantLocal.OpenDrive)
			}
		})
	}
}

// TestShellTextIsComplete guards the one mistake a hand-written translation table
// invites: adding a field to one language and forgetting the other, which would
// show a blank button on exactly the machines nobody tests on.
func TestShellTextIsComplete(t *testing.T) {
	empty := func(value string) bool { return value == "" }
	for _, testCase := range []struct {
		name string
		text shellText
	}{
		{"chinese", chineseText},
		{"english", englishText},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			values := map[string]string{
				"OpenDrive":     testCase.text.OpenDrive,
				"OpenInBrowser": testCase.text.OpenInBrowser,
				"CopyAddress":   testCase.text.CopyAddress,
				"Copied":        testCase.text.Copied,
				"LocalAddress":  testCase.text.LocalAddress,
				"RemoteAccess":  testCase.text.RemoteAccess,
				"RemoteHint":    testCase.text.RemoteHint,
				"RemoteOff":     testCase.text.RemoteOff,
				"RemoteOffHint": testCase.text.RemoteOffHint,
				"Settings":      testCase.text.Settings,
				"Pending":       testCase.text.Pending,
				"PendingAction": testCase.text.PendingAction,
				"Running":       testCase.text.Running,
				"Starting":      testCase.text.Starting,
				"Stopped":       testCase.text.Stopped,
				"FooterHint":    testCase.text.FooterHint,
				"Quit":          testCase.text.Quit,
				"TrayOpen":      testCase.text.TrayOpen,
				"TrayCopy":      testCase.text.TrayCopy,
				"TrayQuit":      testCase.text.TrayQuit,
			}
			for name, value := range values {
				if empty(value) {
					t.Errorf("%s is empty", name)
				}
			}
		})
	}
}
