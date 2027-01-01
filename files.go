package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxFile = 100 << 20

type attachment struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Size    int    `json:"size"`
	Preview bool   `json:"preview"`
	data    []byte
}

var fileMu sync.Mutex
var shared *attachment
var uploadSlot = make(chan struct{}, 1)

func current() *attachment { fileMu.Lock(); defer fileMu.Unlock(); return shared }
func removeFile(f *attachment) {
	fileMu.Lock()
	defer fileMu.Unlock()
	if shared == f {
		shared = nil
	}
}
func fileAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/get/") {
		f := current()
		if f == nil || r.URL.Path != "/get/"+f.ID {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		if r.URL.Query().Get("view") == "1" && f.Preview {
			w.Header().Set("Content-Type", http.DetectContentType(f.data))
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
		}
		w.Write(f.data)
		return
	}
	if r.Header.Get("X-Key") != key {
		w.WriteHeader(403)
		return
	}
	switch r.Method {
	case "DELETE":
		f := current()
		if f == nil || f.ID != r.Header.Get("X-ID") {
			w.WriteHeader(409)
			return
		}
		removeFile(f)
		w.WriteHeader(204)
	case "POST":
		if r.ContentLength < 0 || r.ContentLength > maxFile {
			w.WriteHeader(413)
			return
		}
		name, err := url.PathUnescape(r.Header.Get("X-Name"))
		if err != nil || !utf8.ValidString(name) || len(name) > 512 || strings.TrimSpace(name) == "" || strings.ContainsAny(name, "/\\") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			w.WriteHeader(400)
			return
		}
		select {
		case uploadSlot <- struct{}{}:
			defer func() { <-uploadSlot }()
		default:
			w.WriteHeader(409)
			return
		}
		data := make([]byte, int(r.ContentLength))
		if _, err = io.ReadFull(r.Body, data); err != nil {
			w.WriteHeader(400)
			return
		}
		id := make([]byte, 24)
		rand.Read(id)
		f := &attachment{ID: base64.RawURLEncoding.EncodeToString(id), Name: name, Size: len(data), data: data}
		switch http.DetectContentType(data) {
		case "image/png", "image/jpeg", "image/gif", "image/webp":
			f.Preview = true
		}
		fileMu.Lock()
		shared = f
		fileMu.Unlock()
		scheduleCleanup(f.ID, 10*time.Minute)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(f)
	default:
		w.WriteHeader(405)
	}
}
func scheduleCleanup(id string, d time.Duration) {
	time.AfterFunc(d, func() {
		if f := current(); f != nil && f.ID == id {
			removeFile(f)
		}
	})
}
