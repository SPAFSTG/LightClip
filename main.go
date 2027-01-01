package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	qr "github.com/skip2/go-qrcode"
	"html"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed index.html
var page string

//go:embed THIRD_PARTY_LICENSE
var license string
var key string
var mu sync.Mutex
var value string
var version int
var expiry *time.Timer
var pictures [][]byte
var options string

func serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	local := strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") && r.Host == r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
	if r.URL.Path == "/" {
		o := ""
		if local {
			o = options
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, strings.Replace(page, "OPTIONS", o, 1))
		return
	}
	if r.URL.Path == "/license" {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, license)
		return
	}
	if r.URL.Path == "/qr" && local && r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		i, e := strconv.Atoi(r.URL.Query().Get("i"))
		if e == nil && i >= 0 && i < len(pictures) {
			w.Header().Set("Content-Type", "image/png")
			w.Write(pictures[i])
			return
		}
	}
	if r.URL.Path == "/file" || strings.HasPrefix(r.URL.Path, "/get/") {
		fileAPI(w, r)
		return
	}
	if r.URL.Path != "/clip" || r.Header.Get("X-Key") != key {
		w.WriteHeader(403)
		return
	}
	var data []byte
	if r.Method == "POST" {
		var err error
		data, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 262144))
		if err != nil || !utf8.Valid(data) {
			w.WriteHeader(413)
			return
		}
	} else if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	mu.Lock()
	if r.Method == "POST" {
		version++
		value = string(data)
		v := version
		if expiry != nil {
			expiry.Stop()
		}
		expiry = time.AfterFunc(10*time.Minute, func() {
			mu.Lock()
			defer mu.Unlock()
			if version == v {
				value = ""
				version++
			}
		})
	}
	m := map[string]any{"v": version, "file": current()}
	if strconv.Itoa(version) != r.Header.Get("X-Version") {
		m["text"] = value
	}
	mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(m)
}
func run() error {
	b := make([]byte, 24)
	rand.Read(b)
	key = base64.RawURLEncoding.EncodeToString(b)
	pc, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	var listeners []net.Listener
	nics, _ := net.Interfaces()
	for _, nic := range nics {
		if nic.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := nic.Addrs()
		for _, a := range addrs {
			ip, _, _ := net.ParseCIDR(a.String())
			if ip.To4() == nil || !ip.IsPrivate() {
				continue
			}
			l, e := net.Listen("tcp4", ip.String()+":0")
			if e != nil {
				continue
			}
			png, e := qr.Encode("http://"+l.Addr().String()+"/#"+key, qr.Medium, 450)
			if e != nil {
				l.Close()
				continue
			}
			selected := ""
			name := strings.ToLower(nic.Name)
			if strings.Contains(name, "wi-fi") || strings.Contains(name, "wlan") || strings.Contains(name, "无线") {
				selected = " selected"
			}
			options += "<option" + selected + ">" + html.EscapeString(nic.Name+" · "+ip.String()) + "</option>"
			pictures = append(pictures, png)
			listeners = append(listeners, l)
		}
	}
	if len(listeners) == 0 {
		return fmt.Errorf("No private IPv4 address. Connect to Wi-Fi and restart.")
	}
	srv := &http.Server{Handler: http.HandlerFunc(serve), ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 5 * time.Minute, WriteTimeout: 6 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	for _, l := range listeners {
		go srv.Serve(l)
	}
	url := "http://" + pc.Addr().String() + "/#" + key + "!pc"
	fmt.Println("LightClip | Keep this window open. Press Ctrl+C to stop.\nOpen on this PC only:", url)
	if runtime.GOOS == "darwin" {
		exec.Command("open", url).Start()
	} else if runtime.GOOS == "windows" {
		exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
	}
	return srv.Serve(pc)
}
func main() {
	if err := run(); err != nil {
		fmt.Println(err, "\nPress Enter to exit.")
		fmt.Scanln()
	}
}
