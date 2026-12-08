package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

func openWindow(title, url string) {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  title,
			Width:  1280,
			Height: 820,
			Center: true,
		},
	})
	if w == nil {
		// No WebView2 runtime (rare on Windows 10/11): use the default browser.
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		message("DuoDB", "Microsoft Edge WebView2 is not installed, so DuoDB opened in your browser instead.\n\nKeep this message open while you use DuoDB; click OK to quit.")
		return
	}
	defer w.Destroy()
	w.SetSize(900, 600, webview2.HintMin)
	w.Navigate(url)
	w.Run()
}

func fatal(err error) {
	message("DuoDB error", fmt.Sprint(err))
	os.Exit(1)
}

func message(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40)
}
