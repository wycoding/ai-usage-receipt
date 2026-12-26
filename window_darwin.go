package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework UniformTypeIdentifiers
#include <stdlib.h>
void runReceiptWindow(const char *html);
*/
import "C"

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// AppKit owns the process main thread. WKWebView uses a private message
// channel to call the same scanner as the CLI, without opening a TCP port.
func init() {
	runtime.LockOSThread()
	showWindow = func(bin, home string) {
		windowContext, cancelWindow = context.WithCancel(context.Background())
		scanBin, scanHome = bin, home
		html := C.CString(strings.Replace(livePage(bin, home), "connect-src 'self'", "connect-src 'none'", 1))
		defer C.free(unsafe.Pointer(html))
		C.runReceiptWindow(html)
	}
}

var (
	windowContext     context.Context
	cancelWindow      context.CancelFunc
	scanBin, scanHome string
	scanLock          sync.Mutex
)

//export receiptScan
func receiptScan(action *C.char) *C.char {
	scanLock.Lock()
	defer scanLock.Unlock()
	ctx, cancel := context.WithTimeout(windowContext, 5*time.Minute)
	defer cancel()
	report, err := refresh(ctx, scanBin, scanHome, C.GoString(action))
	if err != nil {
		return C.CString(err.Error())
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return C.CString("无法生成用量明细。")
	}
	return C.CString(string(payload))
}

//export receiptQuit
func receiptQuit() {
	cancelWindow()
	// Let the scanner reap Tokscale and release the cache lock before exit.
	scanLock.Lock()
	scanLock.Unlock()
}
