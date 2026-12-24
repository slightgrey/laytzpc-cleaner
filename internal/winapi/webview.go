package winapi

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// HasWebView2 reports whether Microsoft Edge WebView2 is installed. The app's
// window can't show anything without it. It looks in the same places as Wails.
func HasWebView2() bool {
	const base = `Software\Microsoft\EdgeUpdate\ClientState\`
	for _, channel := range []string{
		"{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}", // the normal one, then beta, dev and canary
		"{2CD8A007-E189-409D-A2C8-9AF4EF3C72AA}", "{0D50BFEC-CD6A-4F9A-964C-C7416E3ACB10}", "{65C35B14-6C1D-4122-AC46-7148CC9D6497}",
	} {
		for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			key, err := registry.OpenKey(hive, base+channel, registry.QUERY_VALUE|registry.WOW64_32KEY)
			if err != nil {
				continue
			}
			folder, _, err := key.GetStringValue("EBWebView")
			key.Close()
			if err == nil && folder != "" && Exists(folder) {
				return true
			}
		}
	}
	return false
}

// Ask shows a question in a plain Windows message box. Use it only when the
// app's own window can't be shown.
func Ask(title, text string) bool {
	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	m, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	const okCancel, info, ok = 0x1, 0x40, 1
	answer, _ := windows.MessageBox(0, m, t, okCancel|info)
	return answer == ok
}
