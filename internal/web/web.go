// Package web hosts the pages that draw what the native UI leaves to
// WebKit: DOCX documents, PPTX slides, the TeX preview drawn with no TeX
// installed, and print layouts. A page starts in its own web view when a
// tab needs it and ends with it.
//
// Every page is the blank document at /page.html of the platen-web:
// scheme, whose script, built by Vite from web/ into dist, Go imports
// once it loads. The scheme also serves each document a page shows under
// a random token, and blocks every request to other origins. Pages run
// untrusted: they call no Go method, and tell Platen what happens by
// setting their title to a numbered JSON message.
package web

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed all:dist
var dist embed.FS

// Scheme serves the pages and the documents they show.
const Scheme = "platen-web"

const origin = Scheme + "://localhost"

// source is a document that a page may read: a file on disk, or bytes.
type source struct {
	path string
	data []byte
	kind string
}

var (
	mu     sync.Mutex
	served = map[string]source{}
)

func token() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func add(s source, name string) string {
	t := token()
	mu.Lock()
	served[t] = s
	mu.Unlock()
	return origin + "/doc/" + t + "/" + escapeName(name)
}

func escapeName(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "%", "%25"), "?", "%3F")
}

// ServeFile is the URL that serves the file at path to the pages, until
// Drop.
func ServeFile(path string) string { return add(source{path: path}, filepath.Base(path)) }

// ServeBytes is the URL that serves data as a file named name.
func ServeBytes(data []byte, name string) string {
	return add(source{data: data, kind: kindOf(name)}, name)
}

// Drop stops serving the documents at urls.
func Drop(urls []string) {
	mu.Lock()
	defer mu.Unlock()
	for _, u := range urls {
		if t, ok := tokenOf(u); ok {
			delete(served, t)
		}
	}
}

func tokenOf(u string) (string, bool) {
	rest, ok := strings.CutPrefix(u, origin+"/doc/")
	if !ok {
		return "", false
	}
	t, _, _ := strings.Cut(rest, "/")
	return t, true
}

func kindOf(name string) string {
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		return t
	}
	return "application/octet-stream"
}

// policy is the Content Security Policy of every response.
var policy = strings.Join([]string{
	"default-src 'self'",
	"script-src 'self'",
	"style-src 'self' 'unsafe-inline' blob:",
	"img-src 'self' data: blob:",
	"font-src 'self' data: blob:",
	"media-src 'self' blob:",
	"connect-src 'self'",
	"worker-src 'self' blob:",
	"object-src 'none'",
	"frame-src 'none'",
	"base-uri 'none'",
	"form-action 'none'",
}, "; ")

const blank = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title></title></head><body></body></html>`

// Handler serves the blank page, the scripts from dist and the documents
// under /doc/.
func Handler() http.Handler {
	pages, _ := fs.Sub(dist, "dist")
	files := http.FileServerFS(pages)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		// WebKit loads module scripts and fetches in CORS mode, and gives
		// the pages of a custom scheme an opaque origin. Only Platen's
		// pages know the URLs of the documents.
		h.Set("Access-Control-Allow-Origin", "*")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/page.html" {
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(blank))
			return
		}
		t, ok := tokenOf(origin + r.URL.Path)
		if !ok {
			files.ServeHTTP(w, r)
			return
		}
		mu.Lock()
		s, ok := served[t]
		mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		h.Set("Cache-Control", "no-store")
		if s.path == "" {
			h.Set("Content-Type", s.kind)
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(s.data))
			return
		}
		f, err := os.Open(s.path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		h.Set("Content-Type", kindOf(s.path))
		http.ServeContent(w, r, "", info.ModTime(), f)
	})
}
