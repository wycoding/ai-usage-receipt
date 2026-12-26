package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed web/desktop.html web/aggregate.js web/paper.js web/desktop.js
var web embed.FS

// Native builds register their window host at startup. The browser entry
// remains available for headless use and platforms without a window host.
var showWindow func(bin, home string)

// A platform WebView can host the same origin-restricted preview. The loopback
// listener and the scan context then live only as long as the app window.
var hostView func(url string) error

func page(report *snapshot) string {
	return renderPage(report, nil)
}

func livePage(bin, home string) string {
	return strings.Replace(renderPage(nil, lastBill(bin, home)), "/* liveCache */", fmt.Sprint(cachePath(bin, home) != ""), 1)
}

func renderPage(report, previous *snapshot) string {
	text, _ := web.ReadFile("web/desktop.html")
	html := string(text)
	for _, name := range []string{"aggregate.js", "paper.js", "desktop.js"} {
		code, _ := web.ReadFile("web/" + name)
		html = strings.Replace(html, "/* "+name+" */", string(code), 1)
	}
	cached, _ := json.Marshal(previous)
	html = strings.Replace(html, "/* previous */", string(cached), 1)
	payload, _ := json.Marshal(report)
	return strings.Replace(html, "/* scan */", string(payload), 1)
}

func appHandler(host, path, bin, home string) http.Handler {
	var lock sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != host || r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, livePage(bin, home))
			return
		}
		action := r.Header.Get("X-Receipt")
		if r.Method != "POST" || r.Header.Get("Origin") != "http://"+host || (action != "scan" && action != "check" && action != "poll" && action != "clear") {
			http.Error(w, "拒绝访问", 403)
			return
		}
		if !lock.TryLock() {
			http.Error(w, "正在扫描，请稍后再试。", 409)
			return
		}
		defer lock.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		data, err := refresh(ctx, bin, home, action)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(data)
	})
}

func run() error {
	offline := flag.String("output", "", "生成可离线打开的个人 HTML 快照后退出")
	noOpen := flag.Bool("no-open", false, "仅打印临时本机预览地址")
	browser := flag.Bool("browser", false, "使用默认浏览器打开本机页面")
	bin := flag.String("engine", engine(), "Tokscale 4.26.1 可执行文件")
	home := flag.String("home", "", "只读取指定用户目录中的日志")
	flag.Parse()
	if *offline != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		report, err := scan(ctx, *bin, *home)
		if err != nil {
			return err
		}
		return os.WriteFile(*offline, []byte(page(report)), 0600)
	}
	if showWindow != nil && !*noOpen && !*browser {
		showWindow(*bin, *home)
		return nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	key := make([]byte, 24)
	if _, err = rand.Read(key); err != nil {
		return err
	}
	host := listener.Addr().String()
	path := "/" + hex.EncodeToString(key) + "/"
	url := "http://" + host + path
	server := &http.Server{Handler: appHandler(host, path, *bin, *home), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	if hostView != nil && !*browser && !*noOpen {
		ctx, cancel := context.WithCancel(context.Background())
		server.BaseContext = func(net.Listener) context.Context { return ctx }
		go server.Serve(listener)
		err := hostView(url)
		cancel()
		timeout, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = server.Shutdown(timeout)
		return err
	}
	if !*noOpen {
		// The preview, editing and exports keep working in the tab after automatic shutdown.
		time.AfterFunc(30*time.Minute, func() { server.Shutdown(context.Background()) })
		if err := openBrowser(url); err != nil {
			return err
		}
	} else {
		fmt.Println(url)
	}
	if err := server.Serve(listener); err != http.ErrServerClosed {
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
