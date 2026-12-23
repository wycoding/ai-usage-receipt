package main

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const caption = "AI 消费小票"

var user32 = windows.NewLazySystemDLL("user32.dll")

func init() { hostView = windowsWindow }

func windowsWindow(url string) error {
	// Keep activation and window creation on the WebView2 STA thread.
	class := windows.StringToUTF16Ptr("webview")
	title := windows.StringToUTF16Ptr(caption)
	existing, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	if existing != 0 {
		if small, _, _ := user32.NewProc("IsIconic").Call(existing); small != 0 {
			user32.NewProc("ShowWindow").Call(existing, 9) // SW_RESTORE
		}
		user32.NewProc("SetForegroundWindow").Call(existing)
		return nil
	}
	if ver, err := webviewloader.GetInstalledVersion(); err != nil || ver == "" {
		return startupError("未找到 Microsoft Edge WebView2 运行时。请安装 WebView2 Runtime 后重新打开，或使用 --browser 模式。")
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return startupError("无法访问当前用户的本机缓存目录。")
	}
	// Use a private WebView2 profile, independent of the user's Edge profile.
	width, _, _ := user32.NewProc("GetSystemMetrics").Call(0)
	height, _, _ := user32.NewProc("GetSystemMetrics").Call(1)
	view := webview.NewWithOptions(webview.WebViewOptions{
		AutoFocus: true, DataPath: filepath.Join(dir, "AI-Usage-Receipt", "WebView2"),
		WindowOptions: webview.WindowOptions{Title: caption, Width: min(1040, uint(width)*95/100), Height: min(800, uint(height)*90/100), Center: true},
	})
	if view == nil {
		return startupError("独立窗口启动失败。请检查 WebView2 运行时。")
	}
	defer view.Destroy()
	view.SetSize(640, 540, webview.HintMin)
	view.Navigate(url)
	view.Run()
	return nil
}

func startupError(message string) error {
	_, _ = windows.MessageBox(0, windows.StringToUTF16Ptr(message), windows.StringToUTF16Ptr(caption), 0x10)
	return errors.New(message)
}
