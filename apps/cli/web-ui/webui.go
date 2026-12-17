// Package webui serves the embedded Angular web UI and its runtime settings.
package webui

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	pathpkg "path"
	"strings"
	"time"
)

//go:embed dist/browser
var embeddedRoot embed.FS

var embeddedFiles fs.FS

func init() {
	var err error
	embeddedFiles, err = fs.Sub(embeddedRoot, "dist/browser")
	if err != nil {
		panic(err)
	}
}

// Settings holds the runtime configuration exposed to the embedded web UI.
type Settings struct {
	APIBaseURL string `json:"apiBaseUrl"`
}

// SettingsJSON marshals settings to JSON, falling back to a safe default
// document if marshaling fails.
func SettingsJSON(settings Settings) []byte {
	content, err := json.Marshal(settings)
	if err != nil {
		return []byte(`{"apiBaseUrl":""}`)
	}
	return content
}

// SettingsHandler returns an http.Handler that serves the web UI settings as
// JSON.
func SettingsHandler(settings Settings) http.Handler {
	content := SettingsJSON(settings)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The settings are baked into the binary; a new session must never
		// reuse a cached copy (browsers share one cache partition across the
		// per-session loopback origins).
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(content)
	})
}

// hashlessAssetCacheControl is the cache policy for SPA files whose URL does
// not contain a content hash (the app shell above all). They must revalidate
// against the binary that serves them, otherwise a new session can boot an
// old bundle: Chromium-based browsers share one HTTP cache partition across
// all per-session origins (scheme + host, ignoring the port), so a cached
// shell from an earlier session can shadow the current binary's UI.
const hashlessAssetCacheControl = "no-store"

// hashedAssetCacheControl applies to content-hashed URLs: they can never go
// stale, so they may be cached aggressively.
const hashedAssetCacheControl = "public, max-age=31536000, immutable"

// hashedAssetName reports whether the file name embeds a content hash, which
// Angular builds append after a dash (e.g. main-SM6FXVN3.js).
func hashedAssetName(name string) bool {
	ext := pathpkg.Ext(name)
	base := strings.TrimSuffix(name, ext)
	_, hash, ok := strings.CutLast(base, "-")
	if !ok || len(hash) < 8 {
		return false
	}
	for _, c := range hash {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// Handler returns an http.Handler that serves the embedded web UI assets,
// falling back to index.html for unknown paths to support client-side routing.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := cleanRequestPath(r.URL.Path)
		content, modTime, err := readFile(embeddedFiles, name)
		if errors.Is(err, fs.ErrNotExist) {
			name = "index.html"
			content, modTime, err = readFile(embeddedFiles, name)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}

		contentType := mime.TypeByExtension(pathpkg.Ext(name))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		if hashedAssetName(name) {
			w.Header().Set("Cache-Control", hashedAssetCacheControl)
		} else {
			w.Header().Set("Cache-Control", hashlessAssetCacheControl)
		}
		http.ServeContent(w, r, name, modTime, bytes.NewReader(content))
	})
}

func cleanRequestPath(rawPath string) string {
	cleanPath := pathpkg.Clean(rawPath)
	if cleanPath == "." || cleanPath == "/" {
		return "index.html"
	}
	return strings.TrimPrefix(cleanPath, "/")
}

func readFile(files fs.FS, name string) ([]byte, time.Time, error) {
	content, err := fs.ReadFile(files, name)
	if err != nil {
		return nil, time.Time{}, err
	}

	info, err := fs.Stat(files, name)
	if err != nil {
		return content, time.Time{}, nil
	}
	return content, info.ModTime(), nil
}

// setEmbeddedFilesForTest swaps the embedded file system so tests can exercise
// asset names the placeholder build does not contain. Intended for tests.
func setEmbeddedFilesForTest(files fs.FS) (restore func()) {
	previous := embeddedFiles
	embeddedFiles = files
	return func() { embeddedFiles = previous }
}
