// HivePortal: a native window (Microsoft Edge WebView2) over the bee engine.
package main

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"hiveportal/internal/hive"
)

//go:embed portal.html
var page []byte

//go:embed knowledge.json.gz
var packed []byte

var user32 = windows.NewLazySystemDLL("user32.dll")

func fail(message string) {
	text, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString("Hive Portal")
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
	os.Exit(1)
}

// onlyOne keeps a second copy from overwriting the first one's saved state.
func onlyOne() {
	name, _ := windows.UTF16PtrFromString("Local\\HivePortalSingleInstance")
	if _, err := windows.CreateMutex(nil, false, name); errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		class, _ := windows.UTF16PtrFromString("webview")
		title, _ := windows.UTF16PtrFromString("Hive Portal")
		if hwnd, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title))); hwnd != 0 {
			user32.NewProc("ShowWindow").Call(hwnd, 9) // SW_RESTORE
			user32.NewProc("SetForegroundWindow").Call(hwnd)
		}
		os.Exit(0)
	}
}

// windowSize fits the window to the screen. The library centres with unsigned
// maths, so a window larger than the screen would land far off it.
func windowSize() (uint, uint) {
	// Draw sharp on scaled displays (PER_MONITOR_AWARE_V2).
	if aware := user32.NewProc("SetProcessDpiAwarenessContext"); aware.Find() == nil {
		aware.Call(^uintptr(3))
	}
	dpi := uintptr(96)
	if system := user32.NewProc("GetDpiForSystem"); system.Find() == nil {
		dpi, _, _ = system.Call()
	}
	metrics := user32.NewProc("GetSystemMetrics")
	screenW, _, _ := metrics.Call(0)
	screenH, _, _ := metrics.Call(1)
	return min(uint(1440*dpi/96), uint(screenW)), min(uint(900*dpi/96), uint(screenH)*92/100)
}

func main() {
	onlyOne()
	width, height := windowSize()
	local, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		fail("Could not find the local application data folder: " + err.Error())
	}
	documents, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		fail("Could not find your Documents folder: " + err.Error())
	}
	dir := filepath.Join(local, "HivePortal")
	know, err := hive.LoadKnowledge(packed)
	if err != nil {
		fail(err.Error())
	}
	host := &windowsHost{dir: dir}
	engine, err := hive.New(dir, filepath.Join(documents, "HivePortal Projects"), know, host)
	if err != nil {
		fail("Could not start: " + err.Error())
	}

	// The token is only in our own page, so no other document can use the binding.
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		fail(err.Error())
	}
	token := hex.EncodeToString(secret)
	file := filepath.Join(dir, "portal.html")
	html := bytes.Replace(page, []byte("__HIVE_TOKEN__"), []byte(token), 1)
	if err := os.WriteFile(file, html, 0o600); err != nil {
		fail("Could not write " + file + ": " + err.Error())
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(dir, "webview"),
		WindowOptions: webview2.WindowOptions{
			Title:  "Hive Portal",
			Width:  width,
			Height: height,
			IconId: 1,
			Center: true,
		},
	})
	if w == nil {
		fail("Hive Portal needs the Microsoft Edge WebView2 Runtime. Install it from https://developer.microsoft.com/microsoft-edge/webview2/")
	}
	defer w.Destroy()
	host.window = uintptr(w.Window())
	if err := w.Bind("hive", func(given, method, payload string) (json.RawMessage, error) {
		if given != token {
			return nil, errors.New("refused")
		}
		result, err := engine.Call(method, payload)
		if err != nil {
			return nil, err
		}
		return json.Marshal(result)
	}); err != nil {
		fail(err.Error())
	}
	engine.CheckClaude()
	path := filepath.ToSlash(file)
	w.Navigate((&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(path, "/")}).String())
	w.Run()
	engine.Shutdown()
}
