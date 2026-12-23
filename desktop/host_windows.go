package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsHost struct {
	window uintptr
	dir    string
}

func shellOpen(target, params string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var arg *uint16
	if params != "" {
		if arg, err = windows.UTF16PtrFromString(params); err != nil {
			return err
		}
	}
	if err := windows.ShellExecute(0, verb, file, arg, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("Windows could not open %s: %w", filepath.Base(target), err)
	}
	return nil
}

// Open shows a folder, file or web page with its default program.
func (h *windowsHost) Open(target string) error { return shellOpen(target, "") }

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Terminal opens a visible PowerShell so the developer sees install and sign-in.
func (h *windowsHost) Terminal(claudePath, args string) error {
	command := "irm https://claude.ai/install.ps1 | iex"
	if claudePath != "" {
		command = "& " + quote(claudePath) + " " + args
	}
	return shellOpen("powershell.exe", `-NoProfile -NoExit -Command "`+command+`"`)
}

type browseInfo struct {
	owner, root uintptr
	display     *uint16
	title       *uint16
	flags       uint32
	callback    uintptr
	param       uintptr
	image       int32
}

// PickFolder shows the folder chooser on its own thread.
func (h *windowsHost) PickFolder(done func(string)) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		ole := windows.NewLazySystemDLL("ole32.dll")
		shell := windows.NewLazySystemDLL("shell32.dll")
		ole.NewProc("CoInitializeEx").Call(0, 2) // apartment threaded
		defer ole.NewProc("CoUninitialize").Call()
		title, _ := windows.UTF16PtrFromString("Choose your game's project folder")
		display := make([]uint16, windows.MAX_PATH)
		info := browseInfo{owner: h.window, display: &display[0], title: title, flags: 0x1 | 0x40}
		list, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
		if list == 0 {
			done("")
			return
		}
		defer ole.NewProc("CoTaskMemFree").Call(list)
		path := make([]uint16, windows.MAX_PATH)
		if ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(list, uintptr(unsafe.Pointer(&path[0]))); ok == 0 {
			done("")
			return
		}
		done(windows.UTF16ToString(path))
	}()
}

// Shortcut copies the app to a permanent place and puts an icon on the Desktop.
func (h *windowsHost) Shortcut() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	target := filepath.Join(h.dir, "HivePortal.exe")
	if !strings.EqualFold(self, target) {
		from, err := os.Open(self)
		if err != nil {
			return err
		}
		defer from.Close()
		to, err := os.Create(target)
		if err != nil {
			return err
		}
		_, err = io.Copy(to, from)
		if closeErr := to.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	script := "$ErrorActionPreference='Stop';" +
		"$p=Join-Path ([Environment]::GetFolderPath('Desktop')) 'Hive Portal.lnk';" +
		"$s=(New-Object -ComObject WScript.Shell).CreateShortcut($p);" +
		"$s.TargetPath=" + quote(target) + ";$s.WorkingDirectory=" + quote(h.dir) + ";$s.Save()"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New("could not create the shortcut: " + strings.TrimSpace(string(out)))
	}
	return nil
}
