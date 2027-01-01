package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestTransfer(t *testing.T) {
	key = "test-session"
	defer func() { removeFile(current()); key = "" }()
	body := []byte{0, 1, 255, 2}
	request := func(method, path, token, name, id string, size int64) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("X-Key", token)
		r.Header.Set("X-Name", url.PathEscape(name))
		r.Header.Set("X-ID", id)
		r.ContentLength = size
		w := httptest.NewRecorder()
		serve(w, r)
		return w
	}
	for _, tc := range []struct {
		name, token string
		size        int64
		code        int
	}{
		{"a", "wrong", 4, 403}, {"../x", key, 4, 400}, {"x", key, maxFile + 1, 413}, {"x", key, 5, 400}, {"测试.bin", key, 4, 200},
	} {
		if got := request("POST", "/file", tc.token, tc.name, "", tc.size).Code; got != tc.code {
			t.Fatalf("%s: %d", tc.name, got)
		}
	}
	f := current()
	if f == nil || f.Name != "测试.bin" {
		t.Fatal("missing transfer")
	}
	get := func(id string) *httptest.ResponseRecorder { return request("GET", "/get/"+id, "", "", "", 0) }
	if !bytes.Equal(get(f.ID).Body.Bytes(), body) {
		t.Fatal("bytes changed")
	}
	request("POST", "/file", key, "bad", "", 5)
	if current() != f {
		t.Fatal("partial upload replaced file")
	}
	body = []byte("\x89PNG\r\n\x1a\n")
	request("POST", "/file", key, "photo.png", "", 8)
	g := current()
	if !g.Preview || get(f.ID).Code != http.StatusNotFound {
		t.Fatal("preview or replacement")
	}
	if request("DELETE", "/file", key, "", f.ID, 0).Code != 409 || current() != g {
		t.Fatal("stale delete")
	}
	scheduleCleanup(g.ID, time.Millisecond)
	for i := 0; i < 100 && current() != nil; i++ {
		time.Sleep(time.Millisecond)
	}
	if get(g.ID).Code != 404 {
		t.Fatal("expired file available")
	}
}
