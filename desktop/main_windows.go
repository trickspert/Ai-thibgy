// HivePortal: a native window (Microsoft Edge WebView2) around the embedded portal page.
package main

import (
	_ "embed"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

//go:embed portal.html
var page []byte

func fail(message string) {
	text, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString("Hive Portal")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
	os.Exit(1)
}

func main() {
	base, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		fail("Could not find the local application data folder: " + err.Error())
	}
	dir := filepath.Join(base, "HivePortal")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fail("Could not create " + dir + ": " + err.Error())
	}
	file := filepath.Join(dir, "portal.html")
	if err := os.WriteFile(file, page, 0o600); err != nil {
		fail("Could not write " + file + ": " + err.Error())
	}
	address := (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(file)}).String()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(dir, "webview"),
		WindowOptions: webview2.WindowOptions{
			Title:  "Hive Portal",
			Width:  1360,
			Height: 860,
			IconId: 1,
			Center: true,
		},
	})
	if w == nil {
		// No WebView2 runtime: show the same page in the default browser.
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", file).Start(); err != nil {
			fail("WebView2 is missing and no browser could be opened. Install the Microsoft Edge WebView2 Runtime.")
		}
		return
	}
	defer w.Destroy()
	w.Navigate(address)
	w.Run()
}
